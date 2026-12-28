package conquestor

import (
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/engine"
)

// specscore:verifies feature/conquestor-attack#ac:boundaries
// specscore:verifies feature/conquestor-attack#ac:transaction
func TestAllFixtures(t *testing.T) {
	counts := map[string]int{}
	for _, args := range scenarios() {
		out, err := Attack(args)
		if err != nil {
			t.Fatal(args, err)
		}
		again, err := Attack(args)
		if err != nil || !reflect.DeepEqual(out, again) {
			t.Fatal("nondeterministic", args, out, again, err)
		}
		counts[out.Decision]++
		if out.Decision != "declared" {
			if len(out.Events) != 0 || string(out.Slot) != args[4] || Declarations(out.Events) != 0 {
				t.Fatal(args, out)
			}
			continue
		}
		if out.Slot != engine.Spent || len(out.Events) != 1 || !reflect.DeepEqual(out.Events[0].Facts, args[:4]) || Declarations(out.Events) != 1 {
			t.Fatal(args, out)
		}
		args[4] = string(out.Slot)
		repeat, err := Attack(args)
		if err != nil || repeat.Decision != "spent" || len(repeat.Events) != 0 {
			t.Fatal("repeat", args, repeat, err)
		}
	}
	want := map[string]int{"spent": 36, "own": 18, "distant": 9, "protected": 3, "level": 3, "declared": 3}
	if !maps.Equal(counts, want) {
		t.Fatal(counts)
	}
	if Declarations([]engine.Event{{Rule: "other", Kind: "attack.declared"}, {Rule: "conquestor-attack#req:declare", Kind: "other"}}) != 0 {
		t.Fatal("unrelated event counted")
	}
}

// specscore:verifies feature/conquestor-attack#ac:boundaries
func TestExamples(t *testing.T) {
	for input, want := range map[string]string{
		"1 settlement adjacent enemy ready": "level",
		"2 settlement adjacent enemy ready": "declared",
		"3 settlement adjacent enemy ready": "declared",
		"1 city adjacent enemy ready":       "level",
		"2 city adjacent enemy ready":       "level",
		"3 city adjacent enemy ready":       "declared",
		"1 metropolis adjacent enemy ready": "protected",
		"2 metropolis adjacent enemy ready": "protected",
		"3 metropolis adjacent enemy ready": "protected",
		"1 metropolis distant own spent":    "spent",
		"1 metropolis distant own ready":    "own",
		"1 metropolis distant enemy ready":  "distant",
	} {
		got, err := Attack(strings.Fields(input))
		if err != nil || got.Decision != want {
			t.Errorf("%s: %v %v", input, got, err)
		}
	}
	for _, args := range [][]string{{"3", "city", "adjacent", "enemy", "ready"}, {"short"}} {
		for i := range args {
			bad := append([]string{}, args...)
			bad[i] = "?"
			if _, err := Attack(bad); err == nil {
				t.Fatal(bad)
			}
		}
	}
}

// Independently enumerate the original M1 domain.
func scenarios() [][]string {
	rows := [][]string{{}}
	for _, domain := range [][]string{{"1", "2", "3"}, {"settlement", "city", "metropolis"}, {"adjacent", "distant"}, {"enemy", "own"}, {"ready", "spent"}} {
		var next [][]string
		for _, row := range rows {
			for _, v := range domain {
				next = append(next, append(row[:len(row):len(row)], v))
			}
		}
		rows = next
	}
	return rows
}

// specscore:verifies feature/conquestor-attack#ac:differential
func TestLegacyAPI(t *testing.T) {
	t.Chdir("../..")
	if _, err := os.Stat("lean-toolchain"); err != nil {
		t.Fatal(err)
	}
	if r, err := Validate(); err != nil || r != (Report{Cases: 72, Evaluations: 36, Declared: 3}) {
		t.Fatal(r, err)
	}
	if Declarations([]engine.Event{{Rule: "override-example#req:declare", Kind: "attack.declared"}}) != 0 {
		t.Fatal("test-only rule leaked into production")
	}
	defer func() {
		if recover() == nil {
			t.Error("invalid build configuration accepted")
		}
	}()
	mustCompose("unavailable")
}
