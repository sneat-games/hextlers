package match

import (
	"encoding/json"
	"fmt"
	"testing"
)

// specscore:verifies feature/local-match#ac:robber
func TestRobberOpening(t *testing.T) {
	const old = `["standard","off",2,"place",10,["center",0,-1]]`
	const current = `["standard","off",2,"place",10,["center",0,-1],"robber"]`
	for _, iron := range []bool{false, true} {
		s, err := WithPacks(false, false, iron)
		if err != nil || !s.SupportsRobber() {
			t.Fatal("missing robber provider", err)
		}
		if _, err = s.StartLive(old); err == nil {
			t.Fatal("live Standard silently reverted to old rules")
		}
		data, err := s.StartLive(current)
		if err != nil {
			t.Fatal(err)
		}
		var state struct {
			Robber       int
			RobberOnline bool
			Terrain      [][2]int
			Progress     json.RawMessage
		}
		if err = json.Unmarshal([]byte(data), &state); err != nil {
			t.Fatal(err)
		}
		if !state.RobberOnline || len(state.Progress) != 0 || len(state.Terrain) != 19 ||
			(!iron && (state.Robber != 9 || state.Terrain[state.Robber][0] != -1)) || (iron && state.Robber != -1) {
			t.Fatalf("unqualified Standard start iron=%v robber=%d", iron, state.Robber)
		}
	}
	if got := fmt.Sprintf("%x", PreRobberStandardBundle().Digest()); got != "8c6240176afdfa7183eabffcac0e6f0145469be9ecda17212c4ba35127071241" {
		t.Fatal("historical Standard artifact changed", got)
	}
	previousBundle := PreRobberStandardBundle()
	if standardBundle(providerCatalogue{previousBundle}) != previousBundle {
		t.Fatal("wrong bridge for previous Standard")
	}
	pin, err := previousBundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	previous := pin.Open()
	if previous.SupportsRobber() {
		t.Fatal("old profile gained a hook")
	}
	run(t, &previous, "start", old)
	stored := previous.CommittedState()
	restored, err := pin.Restore(stored)
	if err != nil || restored.CommittedState() != stored {
		t.Fatal("historical record changed", err)
	}
	bad(t, &previous, "start", current)
}

// specscore:verifies feature/progress-cards#ac:city-decks
func TestRetainedCitiesStandardBundle(t *testing.T) {
	bundle := RetainedCitiesStandardBundle()
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", pin.Digest()); got != "369bee13a36a2a856ec353564b26ce0a1f2ac7114bce3d2d1589ae426424267a" {
		t.Fatal("retained Cities artifact changed", got)
	}
	s := pin.Open()
	if !s.SupportsProgress() || s.SupportsRobber() || pin.Digest() == EmbeddedStandardBundle().Digest() {
		t.Fatal("the retained bundle must keep the Cities decks and its original bridge")
	}
	live, err := EmbeddedStandardBundle().Compile()
	if err != nil || !live.Open().SupportsRobber() {
		t.Fatal("retained bridge displaced the live robber profile", err)
	}
}
