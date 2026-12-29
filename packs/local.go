package packs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// localSource uses local packs in place of their embedded counterparts.
// Everything else, including prerequisites of an override, stays pinned to this
// build. Each file is read once, so what was checked is what plays.
type localSource struct {
	fs.FS
	files map[string][]byte
}

func (src localSource) ReadFile(name string) ([]byte, error) {
	if data, ok := src.files[name]; ok {
		return data, nil
	}
	return fs.ReadFile(src.FS, name)
}

func (src localSource) read(dir string) (manifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	var m manifest
	if err != nil {
		return m, err
	}
	if err = decodeManifest(raw, &m); err != nil || m.Action == nil || !m.valid() {
		return m, fmt.Errorf("invalid gameplay manifest in %s", dir)
	}
	if _, ok := src.files[m.ID+"/manifest.json"]; ok {
		return m, fmt.Errorf("two folders contain %s", m.ID)
	}
	src.files[m.ID+"/manifest.json"] = raw
	star, model := ruleFiles(m.Action.Name)
	for _, name := range []string{star, model} {
		// A missing file stays empty here, so that no bundled one replaces it.
		data, _ := os.ReadFile(filepath.Join(dir, name))
		src.files[m.ID+"/"+name] = data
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
	src := localSource{catalog, map[string][]byte{}}
	var local []manifest
	ids := []string{"standard", "cities-and-knights"}
	add := func(id string) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, dir := range dirs {
		m, err := src.read(dir)
		if err != nil {
			return Selection{}, nil, err
		}
		provider := matchHooks[m.Action.Name]
		if m.house() {
			provider = m.ID
		}
		if provider == "" || (m.ID != provider && m.Override == "") {
			return Selection{}, nil, fmt.Errorf("no match hook for %s/%s", m.ID, m.Action.Name)
		}
		add(provider)
		add(m.ID)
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
