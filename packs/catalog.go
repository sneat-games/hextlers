package packs

import (
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"

	"github.com/sneat-games/hextlers/engine"
)

//go:embed */manifest.json */*.star */*.lean
var catalog embed.FS

const Default = "cities-and-knights,conquestor"

type Pin struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	SHA256   string `json:"sha256"`
}

type Description struct {
	Packs         []Pin                 `json:"packs"`
	Actions       map[string]string     `json:"actions"`
	Inputs        map[string][][]string `json:"inputs"`
	ProgressCards []CardDeclaration     `json:"progressCards,omitempty"`
}

// Selection has no mutators. Its only sources are embedded in this build.
type Selection struct {
	pins   []Pin
	active map[string]binding
	files  map[string]string
}

type binding struct {
	manifest
	source, modelPath string
}

func (b binding) rule() engine.Rule {
	a := b.Action
	return engine.Rule{ID: b.Rule, Source: b.source, Accept: a.Accept, Reject: a.Reject, Event: a.Event}
}

func (s Selection) Describe() Description {
	out := Description{Packs: slices.Clone(s.pins), Actions: map[string]string{}, Inputs: map[string][][]string{}}
	for _, name := range s.names() {
		b := s.active[name]
		out.ProgressCards = append(out.ProgressCards, b.declarations()...)
		out.Actions[name] = b.Rule
		for _, domain := range b.Action.Inputs {
			out.Inputs[name] = append(out.Inputs[name], slices.Clone(domain))
		}
	}
	return out
}

func (s Selection) names() []string { return slices.Sorted(maps.Keys(s.active)) }

// Compose selects exact embedded IDs, without interpreting files or accessing
// the network. The order of IDs is immaterial.
func Compose(ids string) (Selection, error) {
	return compose(catalog, strings.Split(ids, ","))
}

func compose(src fs.FS, ids []string) (Selection, error) {
	ids = slices.Sorted(slices.Values(ids))
	var metadata []manifest
	raw := map[string]string{}
	for _, id := range ids {
		if !actionName.MatchString(id) {
			return Selection{}, fmt.Errorf("invalid pack ID %q", id)
		}
		path := id + "/manifest.json"
		data, err := fs.ReadFile(src, path)
		if err != nil {
			return Selection{}, fmt.Errorf("unknown pack %q", id)
		}
		var m manifest
		if err := decodeManifest(data, &m); err != nil || m.ID != id {
			return Selection{}, fmt.Errorf("bad manifest %s", path)
		}
		metadata = append(metadata, m)
		raw[path] = string(data)
	}
	order, err := resolve(metadata)
	if err != nil {
		return Selection{}, err
	}
	s := Selection{active: map[string]binding{}, files: raw}
	for _, m := range order {
		path := m.ID + "/manifest.json"
		hash := sha256.New()
		// hash.Hash.Write always accepts the full input without an error.
		_, _ = fmt.Fprintf(hash, "%d:%s", len(raw[path]), raw[path])
		if m.Action != nil {
			name := m.Action.Name
			star, model := ruleFiles(name)
			star, model = m.ID+"/"+star, m.ID+"/"+model
			for _, file := range []string{star, model} {
				data, err := fs.ReadFile(src, file)
				if err != nil || len(data) == 0 {
					return Selection{}, fmt.Errorf("missing rule source %s", file)
				}
				s.files[file] = string(data)
				if len(m.ProgressCards) > 0 && !citesRule(file, s.files[file], m.Rule) {
					return Selection{}, fmt.Errorf("missing rule reference in %s", file)
				}
				_, _ = fmt.Fprintf(hash, "%d:%s", len(data), data)
			}
			s.active[name] = binding{m, s.files[star], model}
		}
		s.pins = append(s.pins, Pin{m.ID, m.Revision, fmt.Sprintf("%x", hash.Sum(nil))})
	}
	return s, nil
}

// CountKnown counts matching events across bundled rules for historical
// callers that have no selection. It cannot verify membership in a match.
func CountKnown(metric string, events []engine.Event) int {
	n := 0
	paths, _ := fs.Glob(catalog, "*/manifest.json")
	for _, path := range paths {
		data, _ := catalog.ReadFile(path)
		var m manifest
		if json.Unmarshal(data, &m) == nil && m.Action != nil && m.Action.Metric == metric {
			for _, e := range events {
				if e.Rule == m.Rule && e.Kind == m.Action.Event {
					n++
				}
			}
		}
	}
	return n
}

// Program returns the resolved policy source for a trusted local interpreter.
// A missing action yields no source. The raw module remains available for
// companion functions even when its single declaration action is overridden.
func (s Selection) Program(action string) (string, string) {
	b := s.active[action]
	if b.Action == nil {
		return "", ""
	}
	return b.source, b.Action.Accept
}
func (s Selection) Module(path string) string { return s.files[path] }
