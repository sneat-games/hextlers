package packs

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Use one trusted local pack in place of its embedded counterpart. Everything
// else, including prerequisites of an override, stays pinned to this build.
type localSource struct {
	id  string
	dir fs.FS
}

func (src localSource) Open(name string) (fs.File, error) {
	if path, ok := strings.CutPrefix(name, src.id+"/"); ok {
		return src.dir.Open(path)
	}
	return catalog.Open(name)
}

// CheckLocal validates a trusted author's pack against its Lean model and
// returns the exact selection to simulate. Lean executes with the caller's
// privileges. Never pass a path from a network request.
func CheckLocal(dir string) (Selection, Report, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	var m manifest
	if err != nil {
		return Selection{}, Report{}, err
	}
	if err = decodeManifest(raw, &m); err != nil || m.Action == nil || !m.valid() {
		return Selection{}, Report{}, fmt.Errorf("invalid gameplay manifest in %s", dir)
	}
	ids := []string{"standard", "cities-and-knights"}
	provider := map[string]string{"develop": "cities-and-knights", "standard": "standard", "attack": "conquestor", "farm": "farm", "iron": "iron-world"}[m.Action.Name]
	if provider == "" || (m.ID != provider && m.Override == "") {
		return Selection{}, Report{}, fmt.Errorf("no match hook for %s/%s", m.ID, m.Action.Name)
	}
	if !slices.Contains(ids, provider) {
		ids = append(ids, provider)
	}
	// Every optional bundled provider currently depends only on the two
	// required packs. Match capability versions exactly and leave missing or
	// conflicting requirements to the normal resolver.
	for _, id := range []string{"conquestor", "farm", "iron-world"} {
		if slices.Contains(ids, id) {
			continue
		}
		metadata, _ := catalog.ReadFile(id + "/manifest.json")
		var optional manifest
		_ = decodeManifest(metadata, &optional)
		for _, capability := range optional.Provides {
			if slices.Contains(m.Requires, capability) {
				ids = append(ids, id)
				break
			}
		}
	}
	if m.ID != provider {
		ids = append(ids, m.ID)
	}
	s, err := compose(localSource{m.ID, os.DirFS(dir)}, ids)
	if err != nil {
		return Selection{}, Report{}, err
	}
	return checkSelected(s, m)
}

func checkSelected(s Selection, m manifest) (Selection, Report, error) {
	b := s.active[m.Action.Name]
	if b.ID != m.ID {
		return Selection{}, Report{}, fmt.Errorf("local rule is not selected")
	}
	report, err := s.validateModel(b, true)
	return s, report, err
}
