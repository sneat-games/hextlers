package packs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalModel(t *testing.T) {
	for _, path := range []string{"missing", "testdata/training", "../cmd/hextler/testdata/rain-signals"} {
		if _, _, err := CheckLocal(path); err == nil {
			t.Error("accepted", path)
		}
	}
	dir := t.TempDir()
	write := func(name, from, to string) {
		data, err := os.ReadFile(filepath.Join("farm", name))
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, name), []byte(strings.Replace(string(data), from, to, 1)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("manifest.json", "", "")
	if _, _, err := CheckLocal(dir); err == nil {
		t.Fatal("missing policy")
	}
	write("farm.star", "if funds == \"funded\"", "if funds == \"short\"")
	write("Farm.lean", "", "")
	if _, _, err := CheckLocal(dir); err == nil || !strings.Contains(err.Error(), "model") {
		t.Fatal("policy change did not fail parity", err)
	}
	for _, file := range []string{"manifest.json", "Attack.lean", "attack.star"} {
		data, err := os.ReadFile(filepath.Join("testdata", "override-example", file))
		if err != nil {
			t.Fatal(err)
		}
		if file == "manifest.json" {
			data = []byte(strings.Replace(string(data), `"combat.structure-attacks@1"`, `"combat.structure-attacks@1","economy.farms@1"`, 1))
		}
		if err = os.WriteFile(filepath.Join(dir, file), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, r, err := CheckLocal(dir)
	if s.Module("farm/farm.star") == "" {
		t.Fatal("missing bundled prerequisite", err)
	}
	if err != nil || r.Cases != 72 || s.Describe().Actions["attack"] != "override-example#req:declare" {
		t.Fatal("override", r, err)
	}
	if _, _, err = checkSelected(s, manifest{ID: "replaced", Action: &contract{Name: "attack"}}); err == nil {
		t.Fatal("wrong pack")
	}
}
