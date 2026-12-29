package packs

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// askedRolls are the only facts a house rule can be given: no roll yet, or the
// total of two dice.
var askedRolls = []int{0, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}

const (
	maxSharedManifest = 16 << 10
	maxSharedPolicy   = 32 << 10
	maxSharedID       = 40
	// Answers travel through JavaScript, which rounds large numbers.
	maxSharedRevision = 1_000_000_000
	// sharedID marks a stranger's rule in a match, so that it can never carry
	// the ID of a bundled one.
	sharedID = "shared/"
)

// reasonLine is what Standard accepts as an answer. Standard also refuses the
// whole range from U+200B to U+206F, which has long dashes and curly quotes
// beside the marks that reorder text.
func reasonLine(s string) bool {
	return plainLine(s, 60) && !strings.ContainsFunc(s, func(r rune) bool { return r >= 0x200B && r < 0x2070 })
}

// Answers is a house rule reduced to what it tells the game. Said holds for
// each moment the reason to close at each of askedRolls, or nothing.
type Answers struct {
	ID       string              `json:"id"`
	Revision int                 `json:"revision"`
	Records  map[string]Label    `json:"records"`
	Said     map[string][]string `json:"said"`
}

// ReadRule runs a stranger's rule once for every fact it can be given. The
// step limit does not bound memory or a single huge calculation, so call this
// only where the caller can end it. It never runs Lean.
// specscore:implements feature/house-rules#req:shared
func ReadRule(metadata, policy []byte) (Answers, error) {
	if len(metadata) > maxSharedManifest || len(policy) > maxSharedPolicy {
		return Answers{}, fmt.Errorf("the extension's files are too large")
	}
	var m manifest
	if err := decodeManifest(metadata, &m); err != nil {
		return Answers{}, fmt.Errorf("manifest.json: %w", err)
	}
	if !m.valid() || !m.house() {
		return Answers{}, fmt.Errorf("manifest.json does not describe a house rule")
	}
	for _, capability := range m.Requires {
		if capability != houseRules && capability != "match.local@2" {
			return Answers{}, fmt.Errorf("the extension needs %s, which a shared rule cannot use", capability)
		}
	}
	thread, hooks, err := HouseRule{m.ID, string(policy), m.Records}.Hooks(100000)
	if err != nil {
		return Answers{}, err
	}
	out := Answers{m.ID, m.Revision, m.Records, map[string][]string{}}
	for _, moment := range slices.Sorted(maps.Keys(hooks)) {
		if out.Said[moment], err = ask(thread, moment, hooks[moment]); err != nil {
			return Answers{}, fmt.Errorf("%s: %w", m.ID, err)
		}
	}
	// What cannot start a match later must not be read either.
	_, err = out.Rule()
	return out, err
}

// ask returns the answer to each of askedRolls, up to the first failure. Empty
// means that the rule changes nothing.
func ask(thread *starlark.Thread, moment string, hook *starlark.Function) ([]string, error) {
	var said []string
	for _, roll := range askedRolls {
		facts := starlark.NewDict(1)
		_ = facts.SetKey(starlark.String("roll"), starlark.MakeInt(roll))
		answer, err := starlark.Call(thread, hook, starlark.Tuple{facts}, nil)
		if err != nil {
			return said, err
		}
		reason := ""
		if answer != starlark.None {
			reason, _ = starlark.AsString(answer)
			if !reasonLine(reason) {
				return said, fmt.Errorf("invalid %s answer for a roll of %d: use one line of 1 to 60 characters, without long dashes or curly quotes", moment, roll)
			}
		}
		said = append(said, reason)
	}
	return said, nil
}

// Rule checks the answers again and writes a policy that repeats them. The
// result contains no code of the author. Its ID in a match starts with
// "shared/".
// specscore:implements feature/house-rules#req:shared
func (a Answers) Rule() (HouseRule, error) {
	m := manifest{ID: a.ID, Requires: []string{houseRules}, Records: a.Records, Action: &contract{Name: "answers"}}
	bad := !actionName.MatchString(a.ID) || len(a.ID) > maxSharedID || a.Revision < 1 || a.Revision > maxSharedRevision || !m.validRecords() || len(a.Said) != len(a.Records)
	var source strings.Builder
	for _, moment := range slices.Sorted(maps.Keys(a.Records)) {
		said := a.Said[moment]
		if bad || len(said) != len(askedRolls) {
			return HouseRule{}, fmt.Errorf("invalid answers of a shared rule")
		}
		fmt.Fprintf(&source, "def %s(facts):\n    return {", moment)
		for i, reason := range said {
			if reason != "" && !reasonLine(reason) {
				return HouseRule{}, fmt.Errorf("invalid answers of a shared rule")
			}
			fmt.Fprintf(&source, "%d: %s, ", askedRolls[i], syntax.Quote(reason, false))
		}
		source.WriteString("}[facts[\"roll\"]] or None\n")
	}
	if bad {
		return HouseRule{}, fmt.Errorf("invalid answers of a shared rule")
	}
	return HouseRule{sharedID + a.ID, source.String(), maps.Clone(a.Records)}, nil
}
