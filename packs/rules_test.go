package packs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// specscore:verifies feature/house-rules#ac:labels
func TestHouseRuleManifest(t *testing.T) {
	raw, err := os.ReadFile("testdata/storm-ports/manifest.json")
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
	const storm = "testdata/storm-ports"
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
	dir := t.TempDir()
	for _, name := range []string{"manifest.json", "storm.star", "Storm.lean"} {
		data, err := os.ReadFile(filepath.Join(storm, name))
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Replace(string(data), `roll == "7"`, `roll == "8"`, 1)
		if err = os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = OpenLocal(dir); err != nil {
		t.Fatal(err)
	}
	if _, _, err = CheckLocal(dir, "farm"); err == nil || !strings.Contains(err.Error(), "storm-ports: 7 port ready: model") {
		t.Fatal(err)
	}
	if _, r, err := CheckLocal(storm, "farm"); err != nil || r != (Report{Cases: 64, Evaluations: 32, Declared: 24}) {
		t.Fatal(r, err)
	}
}
