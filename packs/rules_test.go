package packs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// specscore:verifies feature/house-rules#ac:labels
// specscore:verifies feature/house-rules#ac:isolation
func TestHouseRuleManifest(t *testing.T) {
	raw, err := os.ReadFile("storm-ports/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	const label = `"event": "Ports closed"`
	for _, tc := range []struct {
		from, to string
		ok       bool
	}{
		{"", "", true},
		{label, `"event": "Häfen zu"`, true},
		{label, `"event": "` + strings.Repeat("é", 40) + `"`, true},
		{label, `"event": "` + strings.Repeat("é", 41) + `"`, false},
		{label, `"event": ""`, false},
		{label, `"event": " padded"`, false},
		{label, `"event": "two\nlines"`, false},
		{label, `"event": "hidden\u202eorder"`, false},
		{`"stat": "Turns with closed ports"`, `"stat": ""`, false},
		{`"ports": {`, `"dice": {`, false},
		{`"match.local@2", "match.house-rules@1"`, `"match.local@2"`, false},
		{`"records": {`, `"recorded": {`, false},
		// These would receive the match itself.
		{`"name": "storm"`, `"name": "farm"`, false},
		{`"name": "storm"`, `"name": "standard"`, false},
		{`"id": "storm-ports"`, `"id": "conquestor"`, false},
		{`"rule": "storm-ports#req:closed-ports"`, `"rule": "storm-ports#req:closed-ports", "override": "farm#req:farm"`, false},
	} {
		text := strings.Replace(string(raw), tc.from, tc.to, 1)
		if tc.from != "" && text == string(raw) {
			t.Fatal("no change", tc.from)
		}
		var m manifest
		err := decodeManifest([]byte(text), &m)
		if got := err == nil && m.valid(); got != tc.ok {
			t.Errorf("%s: %v %v", tc.to, got, err)
		}
	}
}

// specscore:verifies feature/house-rules#ac:folders
func TestOpenLocal(t *testing.T) {
	const storm = "storm-ports"
	// What passed the check is what plays, even if the folder changes meanwhile.
	src := localSource{catalog, map[string][]byte{}}
	if _, err := src.read(storm); err != nil {
		t.Fatal(err)
	}
	src.files["storm-ports/storm.star"] = []byte("snapshot")
	if data, err := src.ReadFile("storm-ports/storm.star"); err != nil || string(data) != "snapshot" {
		t.Fatal(string(data), err)
	}
	s, err := OpenLocal(storm, "farm")
	if err != nil {
		t.Fatal(err)
	}
	rules := s.HouseRules()
	if len(rules) != 1 || rules[0].ID != "storm-ports" || rules[0].Records["ports"].Event != "Ports closed" || !strings.Contains(rules[0].Source, "def ports(") || s.Module("farm/farm.star") == "" {
		t.Fatal(rules)
	}
	if _, err = OpenLocal(storm, storm); err == nil || !strings.Contains(err.Error(), "two folders contain storm-ports") {
		t.Fatal(err)
	}
	if _, err = OpenLocal("missing"); err == nil {
		t.Fatal("opened a missing folder")
	}
	// A changed policy still opens for play. Only the check compares it.
	for _, tc := range []struct{ from, to, want string }{
		{`roll == "7"`, `roll == "8"`, "storm-ports: 7 port ready: model"},
		// The proven part stays right here. Only the answer to the game breaks.
		{`return "Closed this turn"`, "return None", `storm-ports: ask ports 7: model "closed Closed this turn", rule "open"`},
		{`return "Closed this turn"`, "return 7", "invalid ports answer for a roll of 7"},
		{`return "Closed this turn"`, `return facts["hands"]`, "hands"},
		// The first difference counts, not the invalid answer after it.
		{"def ports(facts):", "def ports(facts):\n    if facts['roll'] in (2, 12):\n        return {2: 'Closed', 12: 7}[facts['roll']]", "ask ports 2: model"},
		{"def ports(", "def harbours(", "so define ports(facts)"},
		// The game would refuse these too.
		{"def ports(facts)", "def ports(facts, more=1)", "so define ports(facts)"},
		{`return "Closed this turn"`, `print("probe")`, "no console"},
		{`return "Closed this turn"`, `return "a\u00adb"`, "invalid ports answer"},
		{"def propose(", "load('x.star', 'y')\ndef propose(", "storm-ports:"},
	} {
		checkChanged(t, storm, tc.from, tc.to, tc.want)
	}
	if _, r, err := CheckLocal(storm, "farm"); err != nil || r != (Report{Cases: 76, Evaluations: 44, Declared: 24}) {
		t.Fatal(r, err)
	}
}

func checkChanged(t *testing.T, storm, from, to, want string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"manifest.json", "storm.star", "Storm.lean"} {
		data, err := os.ReadFile(filepath.Join(storm, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Replace(string(data), from, to, 1)
		if err = os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := OpenLocal(dir); err != nil {
		t.Fatal(err)
	}
	if _, _, err := CheckLocal(dir); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatal(to, err)
	}
}
