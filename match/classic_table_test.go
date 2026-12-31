package match

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

// specscore:verifies feature/local-match#ac:classic-island
// specscore:verifies feature/local-match#ac:first-player
func TestClassicTable(t *testing.T) {
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode   string
		island Island
	}{
		{"standard", ShuffledIsland}, {"standard", IntroductoryIsland}, {"standard", IntroductoryHomes},
		{"expansion", ShuffledIsland}, {"expansion", IntroductoryIsland},
	} {
		opened := map[int]bool{}
		for seed := range byte(12) {
			options := TableOptions{Classic: true, Island: tc.island}
			game, err := OpenTableWith(sel, tc.mode, 3, 10, [32]byte{seed}, options)
			if err != nil {
				t.Fatal(tc, err)
			}
			v := game.View(0)
			if len(v.Market.Ports) != 9 || v.First < 1 || v.First > 3 || v.P != v.First && v.Phase == "" {
				t.Fatal(tc, len(v.Market.Ports), v.First, v.P)
			}
			if (tc.island == IntroductoryHomes) != (v.Opening == 0 && len(v.Dice) == 2) || len(v.Army) != map[string]int{"standard": 4}[tc.mode] {
				t.Fatal(tc, v.Opening, v.Dice, v.Army)
			}
			opened[v.First] = true
			again, err := OpenTableWith(sel, tc.mode, 3, 10, [32]byte{seed}, options)
			if err != nil || again.session.CommittedState() != game.session.CommittedState() {
				t.Fatal("one seed opened two games", err)
			}
		}
		if len(opened) != 3 {
			t.Fatal("some seat never starts", opened)
		}
	}
	for seat := -1; seat <= 4; seat++ {
		game, err := OpenTableWith(sel, "expansion", 3, 10, [32]byte{}, TableOptions{Classic: true, First: seat})
		if seat < 0 || seat > 3 {
			if err == nil {
				t.Fatal("no such seat", seat)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if v := game.View(0); seat != 0 && (v.First != seat || v.P != seat) {
			t.Fatal("wrong first seat", seat, v.First, v.P)
		}
	}
	for _, tc := range []struct {
		state string
		want  bool
	}{
		{`{"startingCards":"second","first":2,"p":2}`, true}, {`{"startingCards":"second","first":1,"p":1}`, false},
		{`{"startingCards":"second","first":2,"p":1}`, false}, {`{"startingCards":"second","first":2}`, false},
	} {
		if matchesOptions([]byte(`{"startingCards":"second","first":2}`), tc.state) != tc.want {
			t.Fatal("wrong match", tc.state)
		}
	}
	for _, options := range []TableOptions{{Island: IntroductoryIsland}, {First: 1}, {Classic: true, Island: "center"}, {Classic: true, Strategy: menuOnlyStrategy, First: 1}, {Classic: true, Strategy: menuOnlyStrategy, BonusCards: true}} {
		if _, err := OpenTableWith(sel, "standard", 3, 10, [32]byte{}, options); err == nil {
			t.Fatal("accepted", options.Island, options.First)
		}
	}
	// A bot that only reads menus keeps the earlier short start. One that answers
	// the cards gets them, as Scout does.
	for strategy, cards := range map[string]bool{menuOnlyStrategy: false, farmStrategy(): true, bot + "\n": true} {
		game, err := OpenTableWith(sel, "standard", 3, 10, [32]byte{}, TableOptions{Classic: true, Strategy: strategy})
		if err != nil || game.View(0).Classic != cards || (len(game.View(0).Army) > 0) != cards {
			t.Fatal("wrong profile for a custom bot", cards, err)
		}
	}
	if _, err := OpenTableWith(sel, "expansion", 3, 10, [32]byte{}, TableOptions{Classic: true, Island: IntroductoryHomes}); err == nil {
		t.Fatal("introductory homes in the expansion")
	}
	if deck := classicDeck(rand.New(rand.NewPCG(1, 1)), "standard", Session{}); deck != "robber" {
		t.Fatal(deck)
	}
}

// specscore:verifies feature/local-match#ac:turn-winner
func TestClassicWinInCitiesAndKnights(t *testing.T) {
	sel, _ := packs.Compose("standard,cities-and-knights")
	ready := func(t *testing.T, change func(map[string]any)) *Table {
		t.Helper()
		game, err := OpenTableWith(sel, "expansion", 3, 13, [32]byte{1}, TableOptions{Classic: true, First: 1})
		if err != nil {
			t.Fatal(err)
		}
		for game.View(0).Opening != 0 {
			if err := game.Step(0); err != nil {
				t.Fatal(err)
			}
		}
		var state map[string]any
		if err := json.Unmarshal([]byte(game.session.CommittedState()), &state); err != nil {
			t.Fatal(err)
		}
		change(state)
		raw, _ := json.Marshal(state)
		game.session.state, game.session.native = starlark.String(raw), nil
		return game
	}
	run := func(t *testing.T, game *Table, op, data string) map[string]any {
		t.Helper()
		text, err := game.session.Run(op, data)
		if err != nil {
			t.Fatal(op, err)
		}
		var state map[string]any
		if err := json.Unmarshal([]byte(text), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	points := func(state map[string]any, seat, n int) {
		state["progress"].(map[string]any)["defence"].([]any)[seat] = n
	}
	t.Run("start of the turn", func(t *testing.T) {
		game := ready(t, func(state map[string]any) { points(state, 2, 10); state["progressPlayed"] = "crane" })
		run(t, game, "step", "0")
		state := run(t, game, "roll", "[1,1,1]")
		for state["won"].(float64) == 0 && state["turn"].(float64) == 1 {
			state = run(t, game, "step", "0")
		}
		owner := state["progress"].(map[string]any)["owner"]
		if state["won"].(float64) != 2 || state["p"].(float64) != 2 || state["progressActor"].(float64) != 2 || owner.(float64) != 2 ||
			state["progressPlayed"] != "" || state["before"] != false || len(state["menu"].([]any)) != 0 {
			t.Fatal(state["won"], state["p"], state["progressActor"], owner, state["progressPlayed"], state["menu"])
		}
	})
	// Equal knights of all seats beat the ship. Each leader may pick a card. The
	// first card of the science deck is the point that wins.
	for _, enough := range []bool{true, false} {
		t.Run(fmt.Sprintf("on a roll/%v", enough), func(t *testing.T) {
			game := ready(t, func(state map[string]any) {
				if enough {
					points(state, 1, 9)
				}
				state["barbarians"] = 6
				progress := state["progress"].(map[string]any)
				active, serial := map[string]any{}, 100
				for _, site := range state["sites"].([]any) {
					site := site.([]any)
					if seat := site[0].(float64); seat != 0 && site[1].(float64) == 2 {
						site[2] = []any{[]any{serial, 3}}
						active[fmt.Sprint(serial)] = true
						serial++
					}
				}
				progress["active"] = active
				science := progress["decks"].([]any)[0].([]any)
				point := slices.IndexFunc(science, func(card any) bool { return card.(float64) == 9 })
				science[0], science[point] = science[point], science[0]
			})
			run(t, game, "step", "0")
			state := run(t, game, "roll", "[1,1,6]")
			if state["progressPhase"] != "reward" || state["p"].(float64) != 1 {
				t.Fatal("no choice of a reward", state["progressPhase"], state["p"])
			}
			state = run(t, game, "step", "0")
			if enough != (state["won"].(float64) == 1) || enough != (state["progressPhase"] == "") {
				t.Fatal(state["won"], state["progressPhase"], state["score"])
			}
			if queue := state["progress"].(map[string]any)["queue"].([]any); enough && (len(queue) != 0 || state["p"].(float64) != 1) {
				t.Fatal("answers are still open", queue)
			}
		})
	}
}

// specscore:verifies feature/local-match#ac:turn-winner
func TestClassicGamesFinish(t *testing.T) {
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"standard", "expansion"} {
		for seats := 2; seats <= 4; seats++ {
			island := []Island{IntroductoryIsland, ShuffledIsland, IntroductoryHomes}[seats-2]
			if mode == "expansion" {
				island = ShuffledIsland
			}
			game, err := OpenTableWith(sel, mode, seats, 8, [32]byte{byte(seats)}, TableOptions{Classic: true, Island: island})
			if err != nil {
				t.Fatal(err)
			}
			result, err := game.Simulate(20000, false)
			if err != nil || result.Winner == 0 || result.Winner > seats || result.Winner != game.View(0).P || result.Score[result.Winner] < 8 {
				t.Fatal(mode, seats, result, err)
			}
		}
	}
}

// specscore:verifies feature/local-match#ac:iron-port
func TestIronPortIsDrawn(t *testing.T) {
	general, seen := 0, map[string]bool{}
	for _, ids := range []string{"standard,cities-and-knights", "standard,cities-and-knights,iron-world"} {
		sel, err := packs.Compose(ids)
		if err != nil {
			t.Fatal(err)
		}
		for seed := range byte(24) {
			game, err := OpenTableWith(sel, "standard", 2, 10, [32]byte{seed}, TableOptions{Classic: true, Island: IntroductoryIsland})
			if err != nil {
				t.Fatal(err)
			}
			general = 0
			for _, port := range game.View(0).Market.Ports {
				switch port[2] {
				case -1:
					general++
				case 3:
					seen[fmt.Sprint(port)] = true
				}
			}
			if iron := len(ids) > len("standard,cities-and-knights"); general != map[bool]int{false: 4, true: 3}[iron] || iron != (len(seen) > 0) {
				t.Fatal("wrong ports", ids, game.View(0).Market.Ports)
			}
		}
	}
	if len(seen) != 4 {
		t.Fatal("the seed does not reach every general port", seen)
	}
	if matchesOptions([]byte(`{"startingCards":"second","ironPort":1}`), `{"startingCards":"second","ironPort":2,"p":1}`) ||
		matchesOptions([]byte(`{"startingCards":"second"}`), `{"startingCards":"second","ironPort":0,"p":1}`) {
		t.Fatal("another iron port")
	}
}
