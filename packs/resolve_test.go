package packs

import (
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/sneat-games/hextlers/engine"
)

const extended = Default + ",override-example"

func selectPacks(t *testing.T, ids string) Selection {
	t.Helper()
	// Assemble a test build with exactly the same data layout as the CLI journey.
	files := fstest.MapFS{}
	for _, root := range []fs.FS{catalog, os.DirFS("testdata")} {
		paths, err := fs.Glob(root, "*/*")
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			data, err := fs.ReadFile(root, path)
			if err != nil {
				t.Fatal(err)
			}
			files[path] = &fstest.MapFile{Data: data}
		}
	}
	s, err := compose(files, strings.Split(ids, ","))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// specscore:verifies feature/rule-composition#ac:compatibility
func TestComposition(t *testing.T) {
	if _, err := Compose(Default); err != nil {
		t.Fatal(err)
	}
	base := selectPacks(t, Default)
	pinned := base.Describe()
	changed := selectPacks(t, extended)
	want := changed.Describe()
	for _, order := range []string{"override-example,cities-and-knights,conquestor", "conquestor,override-example,cities-and-knights", "conquestor,cities-and-knights,override-example", "cities-and-knights,override-example,conquestor", "override-example,conquestor,cities-and-knights"} {
		if got := selectPacks(t, order).Describe(); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", order, got)
		}
	}
	if want.Actions["attack"] != "override-example#req:declare" || want.Actions["develop"] != "cities-and-knights#req:develop" {
		t.Fatal(want)
	}
	for i, id := range strings.Split(extended, ",") {
		p := want.Packs[i]
		if p.ID != id || p.Revision != map[string]int{"conquestor": 3, "cities-and-knights": 7, "override-example": 1}[id] || len(p.SHA256) != 64 {
			t.Fatal(p)
		}
	}
	want.Actions["attack"] = "mutated"
	want.Packs[0].ID = "mutated"
	if changed.Describe().Actions["attack"] == "mutated" || changed.Describe().Packs[0].ID == "mutated" || !reflect.DeepEqual(base.Describe(), pinned) {
		t.Fatal("mutable selection")
	}
	alt := selectPacks(t, "training,conquestor")
	if !reflect.DeepEqual(alt.Describe().Actions, map[string]string{"attack": "conquestor-attack#req:declare"}) {
		t.Fatal(alt.Describe())
	}
	for _, args := range scenarios(base.active["attack"].Action.Inputs) {
		a, e := base.Execute("attack", args)
		b, f := alt.Execute("attack", args)
		if e != nil || f != nil || !reflect.DeepEqual(a, b) {
			t.Fatal(args, a, b, e, f)
		}
	}
	empty := selectPacks(t, "training")
	if r, err := empty.ValidateAll(); err == nil || r != nil {
		t.Fatal(r, err)
	}
	if r, err := empty.Execute("attack", nil); err == nil || len(r.Events) > 0 {
		t.Fatal(r, err)
	}
	if _, err := empty.Validate("attack"); err == nil {
		t.Fatal("absent rule validated")
	}
	if got, err := empty.Discover("attack", nil); err != nil || len(got) > 0 {
		t.Fatal(got, err)
	}
	if got, err := base.Discover("attack", nil); err == nil || got != nil {
		t.Fatal(got, err)
	}
}

// specscore:verifies feature/rule-composition#ac:compatibility
func TestMetadataRejection(t *testing.T) {
	provider := manifest{ID: "pieces", Revision: 1, Provides: []string{"pieces@1"}}
	original := selectPacks(t, Default).active["attack"].manifest
	original.Requires = []string{"pieces@1"}
	other := original
	other.ID = "other"
	other.Rule = "other#req:attack"
	other.Provides = nil
	replacement := other
	replacement.Override = original.Rule
	second := replacement
	second.ID = "second"
	second.Rule = "second#req:attack"
	chained := second
	chained.Override = replacement.Rule
	incompatible := replacement
	mismatch := *replacement.Action
	mismatch.Reject = append(slices.Clone(mismatch.Reject), "fortified")
	incompatible.Action = &mismatch
	wrong := provider
	wrong.Provides = []string{"pieces@2"}
	ambiguous := provider
	ambiguous.ID = "additional"
	duplicate := other
	duplicate.Rule = original.Rule
	cycle := provider
	cycle.Requires = original.Provides
	for label, ms := range map[string][]manifest{
		"missing capability":      {original},
		"incompatible capability": {wrong, original},
		"ambiguous capability":    {provider, ambiguous, original},
		"duplicate pack":          {provider, provider},
		"duplicate rule":          {provider, original, duplicate},
		"dependency cycle":        {cycle, original},
		"implicit collision":      {provider, original, other},
		"missing or chained":      {provider, replacement},
		"chained override":        {provider, original, replacement, chained},
		"competing overrides":     {provider, original, replacement, second},
		"incompatible override":   {provider, original, incompatible},
	} {
		got, err := resolve(ms)
		slices.Reverse(ms)
		reversed, again := resolve(ms)
		if got != nil || reversed != nil || err == nil || again == nil || err.Error() != again.Error() || !strings.Contains(err.Error(), label) {
			t.Errorf("%s: %v vs %v", label, err, again)
		}
	}
	for _, bad := range []string{"", "?", "../x", "unknown", "conquestor", "conquestor,conquestor", "training", extended, "cities-and-knights,override-example"} {
		s, err := Compose(bad)
		if err == nil || len(s.Describe().Packs) > 0 {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

// specscore:verifies feature/rule-composition#ac:compatibility
func TestMalformedContracts(t *testing.T) {
	for _, mutate := range []func(*manifest){
		func(m *manifest) { m.Revision = 0 },
		func(m *manifest) { m.Action.Reject = append(m.Action.Reject, m.Action.Accept) },
		func(m *manifest) { m.Action.Inputs[0] = []string{"same", "same"} },
		func(m *manifest) { m.Action.Name = "validate" },
		func(m *manifest) { m.Proofs = nil },
		func(m *manifest) { m.Action = nil },
		func(m *manifest) { m.Requires = []string{"bad"} },
	} {
		m := selectPacks(t, Default).active["attack"].manifest
		mutate(&m)
		if _, err := resolve([]manifest{m}); err == nil || !strings.Contains(err.Error(), "invalid manifest") {
			t.Error(m, err)
		}
	}
	// Exercise the underlying guard independently of manifest screening.
	r := engine.Rule{ID: "probe", Source: "def propose(): return 'ok'", Accept: "ok", Reject: []string{"ok"}, Event: "done"}
	if out, err := engine.Apply(r, engine.Ready, nil); err == nil || len(out.Events) != 0 {
		t.Fatal(out, err)
	}
}

func fixture(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	for path, contents := range selectPacks(t, extended).files {
		files[path] = &fstest.MapFile{Data: []byte(contents)}
	}
	return files
}

// specscore:verifies feature/rule-composition#ac:compatibility
func TestContentPins(t *testing.T) {
	ids := strings.Split(extended, ",")
	baseline := selectPacks(t, extended)
	for _, file := range []string{"manifest.json", "attack.star", "Attack.lean"} {
		files := fixture(t)
		path := "override-example/" + file
		files[path].Data = append(files[path].Data, '\n')
		changed, err := compose(files, ids)
		if err != nil || changed.pins[2] == baseline.pins[2] || baseline.checkSources(files) == nil {
			t.Fatal(file, err)
		}
	}
	files := fixture(t)
	delete(files, "override-example/Attack.lean")
	if _, err := compose(files, ids); err == nil {
		t.Fatal("missing model")
	}
	if err := baseline.checkSources(files); err == nil {
		t.Fatal("missing source")
	}
	files["override-example/manifest.json"].Data = []byte(`{"id":"override-example","typo":1}`)
	if _, err := compose(files, ids); err == nil || !strings.Contains(err.Error(), "bad manifest") {
		t.Fatal(err)
	}
	// Invalid metadata must win over any missing or broken policy source.
	files = fixture(t)
	delete(files, "conquestor/attack.star")
	if _, err := compose(files, []string{"conquestor"}); err == nil || !strings.Contains(err.Error(), "missing capability") {
		t.Fatal(err)
	}
}

// The validation matrix must account for every bundled gameplay pack.
func TestCatalogue(t *testing.T) {
	paths, err := fs.Glob(catalog, "*/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(paths, []string{"cities-and-knights/manifest.json", "conquestor/manifest.json", "farm/manifest.json", "iron-world/manifest.json", "standard/manifest.json", "storm-ports/manifest.json"}) {
		t.Fatal("unexpected game pack", paths)
	}
	for _, id := range []string{"training", "override-example"} {
		if _, err := Compose(id); err == nil || !strings.Contains(err.Error(), "unknown pack") {
			t.Fatal(id, err)
		}
	}
	seen := map[string]bool{}
	for _, ids := range []string{Default, extended, "training", Default + ",standard,farm,iron-world,storm-ports"} {
		s := selectPacks(t, ids)
		for _, b := range s.active {
			seen[b.ID] = true
		}
	}
	for _, path := range paths {
		data, _ := catalog.ReadFile(path)
		var m manifest
		if json.Unmarshal(data, &m) != nil || !m.valid() || (m.Action != nil && !seen[m.ID]) {
			t.Errorf("unverified pack %s", path)
		}
	}
}

func TestEmbeddedCatalogueSourceParity(t *testing.T) {
	s, err := Compose(Default + ",standard,farm,iron-world,storm-ports")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.checkSources(os.DirFS(".")); err != nil {
		t.Fatal("embedded catalogue differs from the checked-out sources", err)
	}
}

func TestResolvedModules(t *testing.T) {
	s := selectPacks(t, extended)
	source, accepted := s.Program("attack")
	if !strings.Contains(source, "override-example") || accepted != "declared" || !strings.Contains(s.Module("conquestor/attack.star"), "def resolve(") {
		t.Fatal("missing override or companion")
	}
	if v, a := s.Program("standard"); v != "" || a != "" {
		t.Fatal("unexpected standard")
	}
}
