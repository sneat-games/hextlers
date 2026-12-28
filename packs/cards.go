package packs

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// specscore:implements feature/progress-cards#req:progress-cards
type card struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Deck   string `json:"deck"`
	Timing string `json:"timing"`
	Copies int    `json:"copies"`
}

type cardList []card

// The field may be omitted. An explicit null or empty list is a mistake.
// JSON v2 checks duplicate member names and matches keys case-sensitively.
func (cards *cardList) UnmarshalJSON(data []byte) error {
	var parsed []card
	if err := json.Unmarshal(data, &parsed, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if len(parsed) == 0 || len(parsed) > 64 {
		return fmt.Errorf("expected 1–64 progress cards")
	}
	seen := map[string]bool{}
	for i, c := range parsed {
		if !actionName.MatchString(c.ID) || len(c.ID) > 64 || seen[c.ID] {
			return fmt.Errorf("invalid or duplicate card id at index %d", i)
		}
		seen[c.ID] = true
		if !actionName.MatchString(c.Deck) || len(c.Deck) > 64 || c.Copies < 1 || c.Copies > 99 {
			return fmt.Errorf("card %s needs a deck id and 1–99 copies", c.ID)
		}
		if c.Name == "" || strings.TrimSpace(c.Name) != c.Name || utf8.RuneCountInString(c.Name) > 80 ||
			strings.IndexFunc(c.Name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
			return fmt.Errorf("invalid display name for %s", c.ID)
		}
		switch c.Timing {
		case "before-roll", "action", "on-draw":
		default:
			return fmt.Errorf("unknown timing for %s", c.ID)
		}
	}
	*cards = parsed
	return nil
}

func decodeManifest(data []byte, m *manifest) error {
	return json.Unmarshal(data, m, json.RejectUnknownMembers(true))
}

func ruleFiles(name string) (string, string) {
	return name + ".star", strings.ToUpper(name[:1]) + name[1:] + ".lean"
}

func citesRule(file, src, rule string) bool {
	prefix := "# specscore:implements feature/"
	if strings.HasSuffix(file, ".lean") {
		prefix = "-- specscore:formalizes feature/"
	}
	return strings.Contains("\n"+strings.ReplaceAll(src, "\r\n", "\n")+"\n", "\n"+prefix+rule+"\n")
}

// CardDeclaration describes a proposed card. The source manifest cannot
// supply a namespace, redirect the effect, or claim runtime support.
type CardDeclaration struct {
	card
	Rule   string `json:"rule"`
	Action string `json:"action"`
	Status string `json:"status"`
}

func (m manifest) declarations() []CardDeclaration {
	var out []CardDeclaration
	for _, c := range m.ProgressCards {
		c.ID = m.ID + "/" + c.ID
		out = append(out, CardDeclaration{c, m.Rule, m.Action.Name, "declaration-only"})
	}
	return out
}

type CardReport struct {
	Pack             string            `json:"pack"`
	Revision         int               `json:"revision"`
	ProgressCards    []CardDeclaration `json:"progressCards"`
	Dependencies     string            `json:"dependencies"`
	RuleOwnership    string            `json:"ruleOwnership"`
	UnmatchedCardIDs []string          `json:"unmatchedCardIds"`
	Behavior         string            `json:"behavior"`
	Playable         bool              `json:"playable"`
	ReadRequirements CardRequirements  `json:"readRequirements,omitempty"`
}

const fileLimit = 1 << 20

func readCardFile(src fs.ReadLinkFS, name string) ([]byte, error) {
	// A case-insensitive lookup can succeed locally but fail when embedded.
	entries, err := fs.ReadDir(src, ".")
	if err != nil || !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name }) {
		return nil, fmt.Errorf("expected exact filename %s", name)
	}
	info, err := src.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > fileLimit {
		return nil, fmt.Errorf("expected a regular file up to 1 MiB: %s", name)
	}
	f, err := src.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // Read-only file. ReadAll reports read errors.
	data, err := io.ReadAll(io.LimitReader(f, fileLimit+1))
	if err != nil || len(data) > fileLimit {
		return nil, fmt.Errorf("cannot read %s within 1 MiB", name)
	}
	return data, nil
}

// LintCards inspects a single local author directory, never a runtime
// selection. Root confines all three reads even if a link changes.
func LintCards(dir string) (CardReport, error) {
	pack, err := openAuthorPack(dir, false)
	if err != nil {
		return CardReport{}, err
	}
	m := pack.manifest
	needs, err := inspectCardRequirements(m.Action.Name+".star", pack.source, m)
	if err != nil {
		return CardReport{}, err
	}
	// An ID in an input domain is useful evidence of wiring, never proof
	// that the action interprets that argument as a card.
	unmatched := []string{}
	for _, c := range m.ProgressCards {
		if !slices.ContainsFunc(m.Action.Inputs, func(domain []string) bool {
			return slices.Contains(domain, c.ID)
		}) {
			unmatched = append(unmatched, c.ID)
		}
	}
	return CardReport{
		Pack: m.ID, Revision: m.Revision, ProgressCards: m.declarations(),
		Dependencies: "unchecked", RuleOwnership: "unchecked", UnmatchedCardIDs: unmatched,
		Behavior: "unverified", Playable: false, ReadRequirements: needs,
	}, nil
}

type authorPack struct {
	manifest
	source string
}

func openAuthorPack(dir string, allowBundled bool) (authorPack, error) {
	dir = filepath.Clean(dir)
	// Opening a FIFO can block indefinitely. Check before opening, then
	// verify the directory identity before reading any of its contents.
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return authorPack{}, fmt.Errorf("expected a directory, no symlinks")
	}
	return readAuthorPack(dir, info, allowBundled)
}

func readAuthorPack(dir string, checked os.FileInfo, allowBundled bool) (authorPack, error) {
	var empty authorPack
	root, err := os.OpenRoot(dir)
	if err != nil {
		return empty, err
	}
	defer func() { _ = root.Close() }() // Release the read-only directory handle.
	if opened, err := root.Stat("."); err != nil || !os.SameFile(checked, opened) {
		return empty, fmt.Errorf("pack directory changed during inspection")
	}
	src := root.FS().(fs.ReadLinkFS)
	data, err := readCardFile(src, "manifest.json")
	if err != nil {
		return empty, err
	}
	var m manifest
	if err := decodeManifest(data, &m); err != nil {
		return empty, fmt.Errorf("manifest.json: %w", err)
	}
	if !m.valid() || len(m.ProgressCards) == 0 || m.Override != "" && !requirement.MatchString(m.Override) {
		return empty, fmt.Errorf("expected a gameplay manifest with progressCards")
	}
	if m.Override == m.Rule {
		return empty, fmt.Errorf("rule %q cannot override itself", m.Rule)
	}
	if _, err := fs.Stat(catalog, m.ID+"/manifest.json"); err == nil && !allowBundled {
		return empty, fmt.Errorf("pack id %q is already embedded", m.ID)
	}
	star, model := ruleFiles(m.Action.Name)
	pack := authorPack{manifest: m}
	for _, name := range []string{star, model} {
		data, err := readCardFile(src, name)
		if err != nil {
			return empty, err
		}
		if !citesRule(name, string(data), m.Rule) {
			return empty, fmt.Errorf("%s must cite %s", name, m.Rule)
		}
		if name == star {
			pack.source = string(data)
		}
	}
	return pack, nil
}
