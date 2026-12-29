package packs

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func storm(t *testing.T) (string, string) {
	t.Helper()
	metadata, err := os.ReadFile("storm-ports/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := os.ReadFile("storm-ports/storm.star")
	if err != nil {
		t.Fatal(err)
	}
	return string(metadata), string(policy)
}

// specscore:verifies feature/house-rules#ac:shared
func TestReadRule(t *testing.T) {
	metadata, policy := storm(t)
	got, err := ReadRule([]byte(metadata), []byte(policy))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"", "", "", "", "", "", "Closed this turn", "", "", "", "", ""}
	if got.ID != "storm-ports" || got.Revision != 1 || got.Records["ports"].Event != "Ports closed" || !slices.Equal(got.Said["ports"], want) {
		t.Fatal(got)
	}
	const needs = `"match.house-rules@1"]`
	for _, tc := range []struct{ name, metadata, policy, want string }{
		{"huge manifest", metadata + strings.Repeat(" ", maxSharedManifest), policy, "too large"},
		{"huge policy", metadata, policy + strings.Repeat("#", maxSharedPolicy), "too large"},
		{"not JSON", "{", policy, "manifest.json"},
		{"unknown field", strings.Replace(metadata, `"revision"`, `"script": "x", "revision"`, 1), policy, "manifest.json"},
		{"receives the match", strings.Replace(metadata, `"name": "storm"`, `"name": "farm"`, 1), policy, "does not describe a house rule"},
		{"another pack", strings.Replace(metadata, needs, `"match.house-rules@1", "conquest.siege@1"]`, 1), policy, "needs conquest.siege@1"},
		{"no function", metadata, "x = 1", "define ports(facts)"},
		{"host value", metadata, policy + "\nx = attack", "undefined: attack"},
		{"loader", metadata, `load("a", "b")` + "\n" + policy, "load"},
		{"endless", metadata, "def ports(facts):\n    for i in range(1000000000):\n        pass", "too many steps"},
		{"number", metadata, "def ports(facts):\n    return 7", "storm-ports: invalid ports answer for a roll of 0"},
		{"empty", metadata, "def ports(facts):\n    return ''", "invalid ports answer"},
		{"long dash", metadata, "def ports(facts):\n    return 'Ports closed \u2014 storm'", "without long dashes"},
		{"nothing to read", metadata, "def ports(facts):\n    return '\u034f'", "invalid ports answer"},
		{"invisible label", strings.Replace(metadata, "Ports closed", "\u034f", 1), policy, "does not describe a house rule"},
		{"long ID", strings.Replace(metadata, `"id": "storm-ports"`, `"id": "`+strings.Repeat("a", 41)+`"`, 1), policy, "invalid answers"},
		{"rounded revision", strings.Replace(metadata, `"revision": 1`, `"revision": 9007199254740993`, 1), policy, "invalid answers"},
		{"markup on two lines", metadata, "def ports(facts):\n    return '<b>\\n'", "invalid ports answer"},
	} {
		if _, err := ReadRule([]byte(tc.metadata), []byte(tc.policy)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

// The repeated answers are the same as those of the author's code, also for
// text that would end a string or a dictionary.
// specscore:verifies feature/house-rules#ac:shared
func TestAnswersRule(t *testing.T) {
	metadata, _ := storm(t)
	read, err := ReadRule([]byte(metadata), []byte(`def ports(facts):
    return {0: None, 7: "\"}) or fail('x') #", 8: "\\ ' ü {roll} %s </script>"}.get(facts["roll"], "Roll " + str(facts["roll"]))`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(read)
	if err != nil {
		t.Fatal(err)
	}
	var stored Answers
	if err := json.Unmarshal(raw, &stored); err != nil || !reflect.DeepEqual(stored, read) {
		t.Fatal(stored, err)
	}
	rule, err := stored.Rule()
	if err != nil {
		t.Fatal(err)
	}
	thread, hooks, err := rule.Hooks(100000)
	if err != nil {
		t.Fatal(err)
	}
	if said, err := ask(thread, "ports", hooks["ports"]); err != nil || !slices.Equal(said, read.Said["ports"]) || said[6] != `"}) or fail('x') #` {
		t.Fatal(said, err)
	}
	if rule.ID != "shared/storm-ports" || rule.Records["ports"].Stat != "Turns with closed ports" {
		t.Fatal(rule)
	}
	for name, change := range map[string]func(*Answers){
		"ID of a pack":     func(a *Answers) { a.ID = "farm" },
		"markup in ID":     func(a *Answers) { a.ID = "<b>" },
		"long ID":          func(a *Answers) { a.ID = strings.Repeat("a", 41) },
		"no revision":      func(a *Answers) { a.Revision = 0 },
		"no records":       func(a *Answers) { a.Records = nil; a.Said = nil },
		"unknown moment":   func(a *Answers) { a.Records = map[string]Label{"dice": a.Records["ports"]} },
		"bad label":        func(a *Answers) { a.Records = map[string]Label{"ports": {Event: "a\nb", Stat: "c"}} },
		"no answers":       func(a *Answers) { a.Said = nil },
		"another moment":   func(a *Answers) { a.Said = map[string][]string{"x": a.Said["ports"]} },
		"missing answer":   func(a *Answers) { a.Said = map[string][]string{"ports": a.Said["ports"][1:]} },
		"answer too long":  func(a *Answers) { a.Said["ports"][3] = strings.Repeat("a", 61) },
		"huge revision":    func(a *Answers) { a.Revision = maxSharedRevision + 1 },
		"answer with dash": func(a *Answers) { a.Said["ports"][3] = "a \u2014 b" },
		"answer on 2 rows": func(a *Answers) { a.Said["ports"][3] = "a\nb" },
	} {
		var bad Answers
		if err := json.Unmarshal(raw, &bad); err != nil {
			t.Fatal(err)
		}
		change(&bad)
		if _, err := bad.Rule(); err == nil {
			t.Error("accepted", name)
		}
	}
}

func TestAskReportsFailure(t *testing.T) {
	thread, hooks, err := HouseRule{"x", "def ports(facts):\n    return 1 // facts['roll']", map[string]Label{"ports": {}}}.Hooks(1000)
	if err != nil {
		t.Fatal(err)
	}
	if said, err := ask(thread, "ports", hooks["ports"]); len(said) != 0 || err == nil || !strings.Contains(err.Error(), "division by zero") {
		t.Fatal(err)
	}
}
