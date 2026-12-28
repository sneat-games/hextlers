package packs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const cloud = `{"id":"cloud","name":"Rain Signal","deck":"weather","copies":3,"timing":"action"}`

func withCards(t *testing.T, files fstest.MapFS, id, list string) {
	t.Helper()
	entry := files[id+"/manifest.json"]
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(entry.Data, &metadata); err != nil {
		t.Fatal(err)
	}
	metadata["progressCards"] = json.RawMessage(list)
	var err error
	entry.Data, err = json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
}

// specscore:verifies feature/progress-cards#ac:progress-cards
func TestCardDeclarations(t *testing.T) {
	files := fixture(t)
	ids := strings.Split(extended, ",")
	withCards(t, files, "conquestor", "["+cloud+"]")
	withCards(t, files, "cities-and-knights", "["+cloud+"]")
	s, err := compose(files, ids[:2])
	if err != nil {
		t.Fatal(err)
	}
	d := s.Describe()
	if len(d.ProgressCards) != 2 || d.ProgressCards[0].ID != "conquestor/cloud" || d.ProgressCards[1].ID != "cities-and-knights/cloud" || d.ProgressCards[1].Action != "develop" || d.ProgressCards[1].Rule != d.Actions["develop"] || d.ProgressCards[0].Status != "declaration-only" {
		t.Fatal(d)
	}
	d.ProgressCards[0].ID = "edited"
	if s.Describe().ProgressCards[0].ID != "conquestor/cloud" {
		t.Fatal("mutable result")
	}
	replacement, err := compose(files, ids)
	if err != nil || len(replacement.Describe().ProgressCards) != 1 || replacement.Describe().ProgressCards[0].ID != "cities-and-knights/cloud" {
		t.Fatal("inherited declaration", err)
	}
	withCards(t, files, "override-example", "["+cloud+"]")
	replacement, err = compose(files, ids)
	if err != nil {
		t.Fatal(err)
	}
	got := replacement.Describe()
	if len(got.ProgressCards) != 2 || got.ProgressCards[0].ID != "override-example/cloud" || got.ProgressCards[0].Rule != "override-example#req:declare" || got.ProgressCards[0].Action != "attack" {
		t.Fatal(got)
	}
	slices.Reverse(ids)
	reversed, err := compose(files, ids)
	if err != nil || !reflect.DeepEqual(reversed.Describe(), got) {
		t.Fatal("order", err)
	}
	file := files["override-example/manifest.json"]
	file.Data = []byte(strings.Replace(string(file.Data), `"copies":3`, `"copies":4`, 1))
	changed, err := compose(files, ids)
	if err != nil || changed.pins[2] == replacement.pins[2] {
		t.Fatal("pin", err)
	}
	files["override-example/Attack.lean"].Data = []byte("-- specscore:formalizes feature/conquestor-attack#req:declare")
	if _, err := compose(files, ids); err == nil {
		t.Fatal("wrong owner")
	}
}

func TestInvalidCardManifest(t *testing.T) {
	var boundary manifest
	if err := decodeManifest([]byte(`{"progressCards":[{"id":"frost","name":"Frost","deck":"weather","copies":99,"timing":"on-draw"}]}`), &boundary); err != nil {
		t.Fatal(err)
	}

	for _, list := range []string{"[]", "null", "[null]", "[" + cloud + "," + cloud + "]"} {
		files := fixture(t)
		withCards(t, files, "conquestor", list)
		if _, err := compose(files, strings.Split(Default, ",")); err == nil {
			t.Fatal(list)
		}
	}
	for _, pair := range [][2]string{
		{`"copies":3`, `"copies":1,"copies":3`}, {`"copies":3`, `"copies":1,"Copies":3`},
		{`"copies":3`, `"copies":1,"cop\u0069es":3`},
		{`"copies":3`, `"copies":3,"rule":"other#req:forge"`},
		{`"copies":3`, `"copies":3,"action":"attack"`},
		{`"copies":3`, `"copies":0`}, {`"copies":3`, `"copies":100`},
		{`"copies":3`, `"copies":1.5`}, {"weather", "a/b"}, {"cloud", "/"},
		{"Rain Signal", " "}, {"Rain Signal", "Rain "}, {"Rain Signal", "Rain\\nSignal"},
		{"Rain Signal", strings.Repeat("x", 81)}, {`"action"`, `"after"`},
	} {
		var m manifest
		raw := `{"progressCards":[` + strings.Replace(cloud, pair[0], pair[1], 1) + "]}"
		if err := decodeManifest([]byte(raw), &m); err == nil {
			t.Fatal(raw)
		}
	}
	for _, n := range []int{64, 65} {
		cards := make([]string, n)
		for i := range cards {
			cards[i] = strings.Replace(cloud, "cloud", fmt.Sprintf("cloud-%d", i), 1)
		}
		var m manifest
		err := decodeManifest([]byte(`{"progressCards":[`+strings.Join(cards, ",")+"]}"), &m)
		if (err == nil) != (n == 64) {
			t.Fatal(n, err)
		}
	}
	for _, raw := range []string{`{"progressCards":[],"progressCards":[]}`, `{"ProgressCards":[]}`, `{"ID":"mask"}`, `{}{}`} {
		var m manifest
		if err := decodeManifest([]byte(raw), &m); err == nil {
			t.Fatal(raw)
		}
	}
	provider := manifest{ID: "pieces", Revision: 1, Provides: []string{"pieces@1"}, ProgressCards: cardList{{}}}
	if provider.valid() {
		t.Fatal("accepted metadata-only provider")
	}
}

type changedFiles struct {
	fstest.MapFS
	opened fstest.MapFS
}

func (c changedFiles) Open(path string) (fs.File, error) { return c.opened.Open(path) }

func TestCardFileBounds(t *testing.T) {
	metadata := fstest.MapFS{"pack": {}}
	for _, opened := range []fstest.MapFS{{}, {"pack": {Data: make([]byte, fileLimit+1)}}} {
		if _, err := readCardFile(changedFiles{metadata, opened}, "pack"); err == nil {
			t.Fatal("accepted changed file")
		}
	}
	var parsed manifest
	if err := decodeManifest([]byte(`{"progressCards":[`+cloud+"]}"), &parsed); err != nil {
		t.Fatal(err)
	}
	rendered, err := json.Marshal(parsed.ProgressCards)
	if err != nil || !strings.Contains(string(rendered), "Rain Signal") {
		t.Fatal(string(rendered), err)
	}
}

// specscore:verifies feature/progress-cards#ac:rain-signal
func TestRainSignals(t *testing.T) {
	// This is the repository's own isolated test fixture. LintCards must never
	// run this logic or pass an author's path to the model checker.
	const dir = "../cmd/hextler/testdata"
	s, err := compose(os.DirFS(dir), []string{"rain-signals"})
	if err != nil {
		t.Fatal(err)
	}
	b := s.active["rain"]
	rows, err := exec.Command("lean", "-DwarningAsError=true", "--run", dir+"/"+b.modelPath).CombinedOutput()
	if err != nil {
		t.Fatal(err, string(rows))
	}
	if got, err := s.compare(string(rows), b); err != nil || got != (Report{8, 4, 2}) {
		t.Fatal(got, err)
	}
	for _, c := range b.ProgressCards {
		result, err := s.Discover("rain", []string{c.ID, c.Timing, "ready"})
		if err != nil || len(result) != 1 || !result[0].Available {
			t.Fatal("declaration and decision disagree", c, result, err)
		}
	}
	b.source = strings.Replace(b.source, "== phase", "!= phase", 1)
	s.active["rain"] = b
	if _, err := s.compare(string(rows), b); err == nil {
		t.Fatal("accepted reversed timing")
	}
}

// specscore:verifies feature/progress-cards#ac:progress-cards
func TestAuthorDirectory(t *testing.T) {
	const source = "../cmd/hextler/testdata/rain-signals"
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(path string) {
		t.Helper()
		if report, err := LintCards(path); err == nil || len(report.ProgressCards) > 0 {
			t.Fatal("unexpected success", path, report)
		}
	}
	reject(filepath.Join(dir, "missing"))
	reject(dir)
	checked, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(dir, "gone"), source} {
		if _, err := readAuthorPack(path, checked, false); err == nil {
			t.Fatal("accepted a different directory", path)
		}
	}
	manifest, err := os.ReadFile(source + "/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"{", "{}", strings.Replace(string(manifest), "rain-signals", "conquestor", 1),
		strings.Replace(string(manifest), `"rain"`, `"lint-cards"`, 1), strings.Replace(string(manifest), `"rain"`, `"test-cards"`, 1)} {
		write("manifest.json", bad)
		reject(dir)
	}
	write("manifest.json", string(manifest))
	reject(filepath.Join(dir, "manifest.json"))
	reject(dir)
	write("rain.star", "# specscore:implements feature/progress-cards#req:rain-signal\nfail(\"must not execute\")")
	write("Rain.lean", "-- specscore:formalizes feature/progress-cards#req:wrong")
	reject(dir)
	const model = "-- specscore:formalizes feature/progress-cards#req:rain-signal\r\nnot valid Lean"
	write("Rain.lean", model)
	got, err := LintCards(dir)
	if err != nil || len(got.ProgressCards) != 2 || got.Playable || got.Behavior != "unverified" {
		t.Fatal(err, got)
	}
	typo := strings.Replace(string(manifest), `"id": "cloud-call"`, `"id": "cloud-cal"`, 1)
	write("manifest.json", typo)
	got, err = LintCards(dir)
	if err != nil || !slices.Equal(got.UnmatchedCardIDs, []string{"cloud-cal"}) || got.RuleOwnership != "unchecked" {
		t.Fatal("missing card input warning", got, err)
	}
	write("manifest.json", strings.Replace(string(manifest), `"rule":`, `"override": "progress-cards#req:rain-signal", "rule":`, 1))
	reject(dir)
	write("manifest.json", string(manifest))
	write("Rain.lean", strings.Repeat("x", fileLimit+1))
	reject(dir)
	if err := os.Remove(filepath.Join(dir, "Rain.lean")); err != nil {
		t.Fatal(err)
	}
	write("rain.lean", model)
	if _, err := LintCards(dir); err == nil || !strings.Contains(err.Error(), "expected exact filename Rain.lean") {
		t.Fatal("expected a case mismatch", err)
	}
	if err := os.Rename(filepath.Join(dir, "rain.lean"), filepath.Join(dir, "Rain.lean")); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "linked")
	if err := os.Symlink(dir, sub); err != nil {
		t.Fatal(err)
	}
	if _, err := LintCards(dir); err != nil {
		t.Fatal("valid symlink target", err)
	}
	reject(sub + string(os.PathSeparator))
	if err := os.Rename(filepath.Join(dir, "Rain.lean"), filepath.Join(dir, "other")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", filepath.Join(dir, "Rain.lean")); err != nil {
		t.Fatal(err)
	}
	reject(dir)
}
