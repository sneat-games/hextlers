package packs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Use local packs in place of their embedded counterparts. Everything else,
// including prerequisites of an override, stays pinned to this build.
type localSource map[string]fs.FS

func (src localSource) Open(name string) (fs.File, error) {
	id, path, _ := strings.Cut(name, "/")
	if dir, ok := src[id]; ok {
		return dir.Open(path)
	}
	return catalog.Open(name)
}

func readLocal(dir string) (manifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	var m manifest
	if err != nil {
		return m, err
	}
	if err = decodeManifest(raw, &m); err != nil || m.Action == nil || !m.valid() {
		return m, fmt.Errorf("invalid gameplay manifest in %s", dir)
	}
	return m, nil
}

// OpenLocal selects the packs in these folders without running Lean. Their
// policies run in Starlark, which has no files, network or clock.
// specscore:implements feature/house-rules#req:folders
func OpenLocal(dirs ...string) (Selection, error) {
	s, _, err := openLocal(dirs)
	return s, err
}

func openLocal(dirs []string) (Selection, []manifest, error) {
	src := localSource{}
	var local []manifest
	ids := []string{"standard", "cities-and-knights"}
	add := func(id string) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, dir := range dirs {
		m, err := readLocal(dir)
		if err != nil {
			return Selection{}, nil, err
		}
		if _, ok := src[m.ID]; ok {
			return Selection{}, nil, fmt.Errorf("two folders contain %s", m.ID)
		}
		provider := map[string]string{"develop": "cities-and-knights", "standard": "standard", "attack": "conquestor", "farm": "farm", "iron": "iron-world"}[m.Action.Name]
		if m.house() {
			provider = m.ID
		}
		if provider == "" || (m.ID != provider && m.Override == "") {
			return Selection{}, nil, fmt.Errorf("no match hook for %s/%s", m.ID, m.Action.Name)
		}
		add(provider)
		add(m.ID)
		src[m.ID] = os.DirFS(dir)
		local = append(local, m)
	}
	// Every optional bundled provider currently depends only on the two
	// required packs. Match capability versions exactly and leave missing or
	// conflicting requirements to the normal resolver.
	for _, id := range []string{"conquestor", "farm", "iron-world"} {
		metadata, _ := catalog.ReadFile(id + "/manifest.json")
		var optional manifest
		_ = decodeManifest(metadata, &optional)
		for _, m := range local {
			for _, capability := range optional.Provides {
				if slices.Contains(m.Requires, capability) {
					add(id)
				}
			}
		}
	}
	s, err := compose(src, ids)
	return s, local, err
}

// CheckLocal validates trusted authors' packs against their Lean models and
// returns the exact selection to simulate. Lean executes with the caller's
// privileges. Never pass a path from a network request.
func CheckLocal(dirs ...string) (Selection, Report, error) {
	s, local, err := openLocal(dirs)
	if err != nil {
		return Selection{}, Report{}, err
	}
	var total Report
	for _, m := range local {
		_, report, err := checkSelected(s, m)
		if err != nil {
			return s, Report{}, fmt.Errorf("%s: %w", m.ID, err)
		}
		total.Cases += report.Cases
		total.Evaluations += report.Evaluations
		total.Declared += report.Declared
	}
	return s, total, nil
}

func checkSelected(s Selection, m manifest) (Selection, Report, error) {
	b := s.active[m.Action.Name]
	if b.ID != m.ID {
		return Selection{}, Report{}, fmt.Errorf("local rule is not selected")
	}
	report, err := s.validateModel(b, true)
	return s, report, err
}
