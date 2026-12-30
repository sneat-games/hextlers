package match

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

const developmentStart = `["standard","off",2,"place",10,["center",0,-1],{"development":[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24]}]`

// specscore:verifies feature/local-match#ac:development
func TestDevelopmentOpening(t *testing.T) {
	previous := PreDevelopmentStandardBundle()
	if got := fmt.Sprintf("%x", previous.Digest()); got != "12a425422eb5328e88b3272e1c2687a1fb24274aa57cc391983f9a4be4366dd6" {
		t.Fatal("released scoring bundle changed", got)
	}
	pin, err := previous.Compile()
	if err != nil || pin.Open().SupportsDevelopment() {
		t.Fatal("invalid historical profile", err)
	}
	old := pin.Open()
	bad(t, &old, "start", developmentStart)
	const prior = `["standard","off",2,"place",10,["center",0,-1],"robber"]`
	x := run(t, &old, "start", prior)
	if x.Route == nil || strings.Contains(old.CommittedState(), `"development":`) {
		t.Fatal("route-scoring profile changed")
	}
	restored, err := pin.Restore(old.CommittedState())
	if err != nil {
		t.Fatal(err)
	}
	run(t, &old, "step", "0")
	run(t, &restored, "step", "0")
	if restored.CommittedState() != old.CommittedState() {
		t.Fatal("historical replay diverged")
	}
	live, err := EmbeddedStandardBundle().Compile()
	if err != nil || !live.Open().SupportsDevelopment() {
		t.Fatal("no development profile", err)
	}
	s := live.Open()
	state, err := s.StartLive(developmentStart)
	if err != nil || !s.matchesProgressOpening(developmentStart, state) {
		t.Fatal("missing development opening", err)
	}
	for _, invalid := range []string{
		strings.Replace(developmentStart, "0,1,2", "1,1,2", 1),
		strings.Replace(developmentStart, "0,1,2", "null,1,2", 1),
		strings.Replace(developmentStart, "0,1,2", "25,1,2", 1),
		strings.Replace(developmentStart, "standard", "expansion", 1),
		strings.Replace(developmentStart, "23,24", "23", 1),
	} {
		if s.matchesProgressOpening(invalid, state) {
			t.Fatal("accepted invalid permutation", invalid)
		}
		bad(t, &s, "start", invalid)
	}
	if s.matchesProgressOpening(developmentStart, strings.Replace(state, `"patrol"`, `"charter"`, 1)) {
		t.Fatal("did not verify actual draws")
	}
}

// specscore:verifies feature/local-match#ac:development
func TestDevelopmentScout(t *testing.T) {
	for _, first := range []int{0, 19, 20, 21} {
		t.Run(strconv.Itoa(first), func(t *testing.T) {
			s, err := New(false)
			if err != nil {
				t.Fatal(err)
			}
			order := developmentStart
			if first > 0 {
				order = strings.Replace(order, fmt.Sprintf(",%d,", first), ",0,", 1)
				order = strings.Replace(order, "[0,1,2", fmt.Sprintf("[%d,1,2", first), 1)
			}
			x := run(t, s, "start", order)
			for x.Opening > 0 {
				x = run(t, s, "step", "0")
			}
			x.Bank[1] = []int{0, 1, 0, 0, 1, 1}
			marketFixture(t, s, map[string]any{"bank": x.Bank})
			x = run(t, s, "roll", "[1,2]")
			// Managed games permit bank trades only. A local Scout could also negotiate with a peer.
			pick, err := s.Run("bankbot", "[2,2,2,1]")
			if i := find(x, "development-buy"); err != nil || i < 0 || pick != strconv.Itoa(i) {
				t.Fatal("expected Scout to buy", x.Menu, pick, err)
			}
			x = move(t, s, x, "development-buy")
			if x.Cards[1] != 1 || find(x, "development-play") >= 0 {
				t.Fatal("new card was playable")
			}
			move(t, s, x, "wait")
			x = run(t, s, "roll", "[1,2]")
			x = move(t, s, x, "wait")
			if !x.Before || decide(t, s, 1) != strconv.Itoa(find(x, "development-play")) {
				t.Fatal("expected an older card before the roll", x.Menu)
			}
			x = move(t, s, x, "development-play")
			for choices := 0; len(x.Menu) > 0; choices++ {
				if choices > 3 {
					t.Fatal("did not finish development effect")
				}
				selected := decide(t, s, x.P)
				if x.Menu[0][0] == "progress-draw" {
					selected = "[0,[0]]"
				}
				x = run(t, s, "step", selected)
			}
			if x.Cards[1] != 0 || x.Die != 0 {
				t.Fatal("play did not return to roll")
			}
			run(t, s, "roll", "[2,3]")
		})
	}
}
