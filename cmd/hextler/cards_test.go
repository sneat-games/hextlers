package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// specscore:verifies feature/progress-cards#ac:progress-cards
func TestLintCards(t *testing.T) {
	var out bytes.Buffer
	for _, args := range [][]string{{"lint-cards"}, {"lint-cards", "missing"}, {"--packs=rain-signals", "compose"}} {
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Fatal(args, err, out.String())
		}
	}
	if err := run([]string{"lint-cards", "testdata/rain-signals"}, &out); err != nil {
		t.Fatal(err)
	}
	var report packs.CardReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Pack != "rain-signals" || report.Dependencies != "unchecked" || report.Behavior != "unverified" || report.Playable || len(report.ProgressCards) != 2 {
		t.Fatal(report)
	}
	if report.RuleOwnership != "unchecked" || report.UnmatchedCardIDs == nil || len(report.UnmatchedCardIDs) != 0 {
		t.Fatal("expected explicit ownership and input diagnostics", report)
	}
	one, two := report.ProgressCards[0], report.ProgressCards[1]
	if one.ID != "rain-signals/cloud-call" || one.Copies != 3 || one.Timing != "action" || one.Deck != "weather" || one.Action != "rain" ||
		one.Rule != "progress-cards#req:rain-signal" || two.ID != "rain-signals/clear-skies" || two.Copies != 1 || two.Timing != "before-roll" {
		t.Fatal(report)
	}
	out.Reset()
	if err := run([]string{"--packs=rain-signals", "compose"}, &out); err == nil || out.Len() != 0 {
		t.Fatal("lint activated author code")
	}
}

func TestCardConformanceCommand(t *testing.T) {
	const dir = "testdata/rain-signals"
	var out bytes.Buffer
	for _, args := range [][]string{{"test-cards"}, {"test-cards", dir, "missing.json"}} {
		if err := run(args, &out); err == nil || out.Len() != 0 {
			t.Fatal(args, out.String(), err)
		}
	}
	if err := run([]string{"test-cards", dir, dir + "/card-cases.json"}, &out); err != nil {
		t.Fatal(err)
	}
	var report packs.CardConformance
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || report.Pack != "rain-signals" || report.Cases != 3 || report.CardPhases != 2 {
		t.Fatal(out.String(), err)
	}
}
