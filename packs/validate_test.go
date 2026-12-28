package packs

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/engine"
)

// specscore:verifies feature/rule-composition#ac:parity
// specscore:verifies feature/conquestor-attack#ac:differential
func TestDifferential(t *testing.T) {
	for _, tc := range []struct {
		ids, name, from, to string
		want                Report
	}{
		{Default, "attack", "3 if target", "2 if target", Report{72, 36, 3}},
		{extended, "attack", "int(level) < 2", "int(level) < 1", Report{72, 36, 3}},
		{Default, "develop", "\"vacant\": \"1\"", "\"vacant\": \"2\"", Report{168, 84, 5}},
	} {
		s := selectPacks(t, tc.ids)
		b := s.active[tc.name]
		t.Run(b.ID, func(t *testing.T) {
			path := b.modelPath
			if tc.ids == extended {
				path = "testdata/" + path
			}
			raw, err := exec.Command("lean", "-DwarningAsError=true", "--run", path).CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, raw)
			}
			rows := string(raw)
			if got, err := s.compare(rows, b); err != nil || got != tc.want {
				t.Fatal(got, err)
			}
			lines := strings.Split(strings.TrimSpace(rows), "\n")
			for _, bad := range []string{
				strings.Replace(rows, "[propext]", "[forced, propext]", 1),
				strings.Replace(rows, lines[len(b.Proofs)-1]+"\n", "", 1),
				rows + lines[len(b.Proofs)] + "\n", rows + "unknown|decision\n",
				rows + "garbage\n", strings.Join(lines[:len(lines)-1], "\n"),
				strings.Replace(rows, b.Rule, "wrong-rule", 1),
				strings.Replace(rows, "|spent|spent", "|spent|ready", 1),
			} {
				if _, err := s.compare(bad, b); err == nil {
					t.Errorf("accepted damaged output: %.150s", bad)
				}
			}
			for _, args := range scenarios(b.Action.Inputs) {
				input := slices.Clone(args)
				a, err := s.Discover(tc.name, args)
				if err != nil || len(a) != 1 {
					t.Fatal(args, a, err)
				}
				out, err := s.Execute(tc.name, args)
				if err != nil || !slices.Equal(args, input) {
					t.Fatal(args, err)
				}
				expected := Availability{Action: tc.name, Rule: b.Rule, Available: out.Decision == b.Action.Accept}
				if !expected.Available {
					expected.Reason = out.Decision
					if len(out.Events) != 0 || string(out.Slot) != args[len(args)-1] {
						t.Fatal(args, out)
					}
				} else {
					want := []engine.Event{{Rule: b.Rule, Kind: b.Action.Event, Facts: args[:len(args)-1]}}
					if out.Slot != engine.Spent || !reflect.DeepEqual(out.Events, want) || s.Count(b.Action.Metric, out.Events) != 1 {
						t.Fatal(args, out)
					}
					next := slices.Clone(args)
					next[len(next)-1] = string(out.Slot)
					repeat, err := s.Execute(tc.name, next)
					if err != nil || repeat.Decision != "spent" || len(repeat.Events) != 0 {
						t.Fatal(next, repeat, err)
					}
				}
				if a[0] != expected {
					t.Errorf("discovery %v: got %+v want %+v", args, a, expected)
				}
			}
			if tc.ids == extended {
				mutant := b
				mutant.source = strings.Replace(b.source, "int(level) < 2", "int(level) < 2 and distance == \"adjacent\"", 1)
				s.active[tc.name] = mutant
				if _, err := s.compare(rows, mutant); err == nil || !strings.HasPrefix(err.Error(), "1 settlement distant enemy ready: model") {
					t.Fatalf("missed precedence mutation: %v", err)
				}
			}
			b.source = strings.Replace(b.source, tc.from, tc.to, 1)
			s.active[tc.name] = b
			if _, err := s.compare(rows, b); err == nil || !strings.Contains(err.Error(), ": model ") || (b.ID == "conquestor" && !strings.HasPrefix(err.Error(), "2 city adjacent enemy ready:")) || (tc.ids == extended && !strings.HasPrefix(err.Error(), "1 settlement adjacent enemy ready:")) {
				t.Errorf("semantic mutation: %v", err)
			}
			b.source = "invalid syntax"
			s.active[tc.name] = b
			if _, err := s.compare(rows, b); err == nil {
				t.Error("accepted broken Starlark")
			}
		})
	}
}

// specscore:verifies feature/override-example#ac:settlement
func TestOnlyOneDecisionChanges(t *testing.T) {
	base, variant := selectPacks(t, Default), selectPacks(t, extended)
	var changed []string
	counts := map[string]int{}
	const metric = "conquestor.declarations"
	for _, args := range scenarios(base.active["attack"].Action.Inputs) {
		a, err := base.Execute("attack", args)
		if err != nil {
			t.Fatal(err)
		}
		b, err := variant.Execute("attack", args)
		if err != nil {
			t.Fatal(err)
		}
		counts[b.Decision]++
		if args[0] == "1" && (len(a.Events) > 0 || len(b.Events) > 0) {
			t.Fatal("level-one declaration", args)
		}
		if a.Decision != b.Decision {
			if a.Decision != "distant" || b.Decision != "level" {
				t.Fatal(args, a, b)
			}
			changed = append(changed, strings.Join(args, " "))
		}
		if base.Count(metric, b.Events) != 0 || variant.Count(metric, a.Events) != 0 || variant.Count(metric, b.Events) != len(b.Events) {
			t.Fatal(args, a, b)
		}
	}
	if !maps.Equal(counts, map[string]int{"spent": 36, "own": 18, "distant": 8, "protected": 3, "level": 4, "declared": 3}) {
		t.Fatal(counts)
	}
	if !slices.Equal(changed, []string{"1 settlement distant enemy ready"}) {
		t.Fatal(changed)
	}
}

// specscore:verifies feature/cities-and-knights#ac:development
func TestDevelopment(t *testing.T) {
	s := selectPacks(t, "cities-and-knights")
	want := map[string]string{"vacant": "1", "1": "2", "2": "3", "settlement": "city", "city": "metropolis"}
	for _, args := range scenarios(s.active["develop"].Action.Inputs) {
		got, err := s.Execute("develop", args)
		expected := "invalid-step"
		switch {
		case args[3] == "spent":
			expected = "spent"
		case args[2] == "enemy":
			expected = "own-site-required"
		case want[args[0]] == args[1]:
			expected = "developed"
		}
		if err != nil || got.Decision != expected {
			t.Fatal(args, got, expected, err)
		}
	}
}

// specscore:verifies feature/override-example#ac:settlement
func TestDeclarationCounts(t *testing.T) {
	const metric = "conquestor.declarations"
	events := []engine.Event{
		{Rule: "conquestor-attack#req:declare", Kind: "attack.declared"},
		{Rule: "override-example#req:declare", Kind: "attack.declared"},
		{Rule: "override-example#req:declare", Kind: "piece.developed"},
		{Rule: "cities-and-knights#req:develop", Kind: "piece.developed"},
		{Rule: "other", Kind: "attack.declared"},
	}
	if CountKnown(metric, events) != 1 || selectPacks(t, Default).Count(metric, events) != 1 || selectPacks(t, extended).Count(metric, events) != 1 || CountKnown("other", events) != 0 {
		t.Fatal("wrong declaration provenance")
	}
}

func TestValidateFailures(t *testing.T) {
	t.Chdir("..")
	s := selectPacks(t, Default)
	for _, tc := range []struct{ name, script, want string }{
		{"missing executable", "", "lean --version:"},
		{"wrong version", "echo 'Lean (version 4.0.0, fixture)'", "expected Lean 4.36.0"},
		{"model fails", `if [ "$1" = "--version" ]; then
 echo 'Lean (version 4.36.0, fixture)'
 else
 echo 'fixture model error' >&2
 exit 7
 fi`, "fixture model error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			if tc.script != "" {
				if err := os.WriteFile(filepath.Join(bin, "lean"), []byte("#!/bin/sh\n"+tc.script+"\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if report, err := s.Validate("attack"); report != (Report{}) || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("report %+v, error %v; want %q", report, err, tc.want)
			}
		})
	}
	t.Run("missing sources", func(t *testing.T) {
		t.Chdir(t.TempDir())
		if report, err := s.Validate("attack"); report != (Report{}) || !os.IsNotExist(err) {
			t.Fatalf("report %+v, error %v; want missing source", report, err)
		}
		if reports, err := s.ValidateAll(); reports != nil || err == nil || !strings.Contains(err.Error(), "attack:") {
			t.Fatalf("reports %+v, error %v; want action context", reports, err)
		}
	})
	if reports, err := (Selection{}).ValidateAll(); reports != nil || err == nil || err.Error() != "no active rules" {
		t.Fatalf("reports %+v, error %v; want empty selection error", reports, err)
	}
}
