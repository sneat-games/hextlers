package match

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

const guildsStart = `["expansion","off",2,"place",13,["center",0,-1],[[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17],[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17],[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17]]]`

func withCards(start, choice string) string {
	return strings.TrimSuffix(start, "]") + `,{"startingCards":"` + choice + `"}]`
}

// Every digest and decision here was recorded by the released engine before
// the starting cards became a choice. The frozen bundle must reproduce them.
// The current rules still reproduce the Standard game. Their knights and their
// Scout changed Guilds & Knights.
func TestPreStartingStandardBundleExact(t *testing.T) {
	bundle := PreStartingStandardBundle()
	if standardBundle(providerCatalogue{bundle}) != bundle || bundle.Digest() == EmbeddedStandardBundle().Digest() {
		t.Fatal("released sources selected a different adapter or Scout")
	}
	if got := fmt.Sprintf("%x", bundle.Digest()); got != "ba8d609f3078e13f1f38811418663d3c1e20b487d9e31c51407cfa0813c99336" {
		t.Fatal("released bundle changed", got)
	}
	for profile, want := range map[string]string{
		`["standard",3,"off","place","development"]`:         "6baf3184198924cd882c97b6fe2ad2d0bf3abfb50278de5339828414a416f4d4",
		`["cities-and-knights",2,"expansion","off","place"]`: "54c27326e50624047fb18dc4a8717e3b92fbc8babf0eef2978d53ae5cb801fff",
	} {
		if got := fmt.Sprintf("%x", bundle.fingerprint("pre-starting-cards-artifact", profile)); got != want {
			t.Fatal("released fingerprint changed", profile, got)
		}
	}
	for name, source := range map[string]StandardBundle{"released": bundle, "current": EmbeddedStandardBundle()} {
		pin, err := source.Compile()
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ start, dice, opening, decision, trace string }{
			{developmentStart, "[2,3]", "3ff6af51bb8d59270090383b08c7a02aa357622a19c92ba7587470dd0c2af26f",
				`["offer",9,[1,0,0,0,0,0,0,0,0],[0,1,0,0,0,0,0,0,0],[2]]`, "992120b235281faba32b61ff535d52caaad78b8608593a421d9bc79ba69a25f6"},
			{guildsStart, "[2,3,4]", "39473ab15e84ea314419363597c0f30c8e36626a668f716076a3dbf945ea55b1",
				"11", "87d7a07f6048485103780b9ca02ccdec7135540feb3aa6115e72c805f4a8ab36"},
		} {
			if name == "current" && tc.start == guildsStart {
				continue
			}
			game := pin.Open()
			if !game.SupportsDevelopment() || !game.SupportsProgress() || !game.readBoard {
				t.Fatal(name, "lost a profile or its shared board")
			}
			run(t, &game, "start", tc.start)
			trace := sha256.New()
			commit := func(op, arg string) {
				t.Helper()
				if game, err = pin.Restore(game.CommittedState()); err != nil {
					t.Fatal(err)
				}
				run(t, &game, op, arg)
				trace.Write([]byte(op + arg + game.CommittedState()))
			}
			for range 8 {
				commit("step", scoutChoice(t, &game))
			}
			if got := fmt.Sprintf("%x", sha256.Sum256([]byte(game.CommittedState()))); got != tc.opening {
				t.Fatal(name, "opening replay changed", got)
			}
			if tc.start == guildsStart {
				commit("step", scoutChoice(t, &game))
			}
			commit("roll", tc.dice)
			if got, err := game.Run("decide", "[2,2,2,1]"); err != nil || got != tc.decision {
				t.Fatal(name, "Scout decision changed", got, err)
			}
			if got := fmt.Sprintf("%x", trace.Sum(nil)); got != tc.trace {
				t.Fatal(name, "replay changed", got)
			}
		}
	}
	// Earlier rules refuse the choice. They cannot apply it.
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	old := pin.Open()
	bad(t, &old, "start", withCards(developmentStart, "second"))
}

func scoutChoice(t *testing.T, game *Session) string {
	t.Helper()
	choice, err := game.Run("bot", "[2,2,2]")
	if err != nil {
		t.Fatal(err)
	}
	return choice
}

// specscore:verifies feature/local-match#ac:starting-cards
func TestStartingCardsWithEveryPack(t *testing.T) {
	const robberStart = `["standard","off",2,"place",10,["center",0,-1],"robber"]`
	for _, start := range []string{developmentStart, robberStart, guildsStart} {
		for _, farm := range []bool{false, true} {
			for _, iron := range []bool{false, true} {
				hands := map[string][]int{}
				for _, choice := range []string{"", "second", "each", "none"} {
					session, err := WithPacks(false, farm, iron)
					if err != nil {
						t.Fatal(err)
					}
					input := start
					if choice != "" {
						input = withCards(start, choice)
					}
					if _, err := session.StartLive(input); err != nil {
						t.Fatal(input, err)
					}
					want := make([]int, 6)
					if choice == "" || choice == "each" {
						want = []int{1, 1, 1, 0, 1, 1}
						if iron {
							want[3] = 1
						}
					}
					hand, named := firstHand(t, session)
					if fmt.Sprint(hand) != fmt.Sprint(want) || named != choice {
						t.Fatal("wrong first hand", choice, farm, iron, hand)
					}
					for range 8 {
						run(t, session, "step", "0")
					}
					hands[choice], _ = firstHand(t, session)
				}
				for i := range 6 {
					if hands[""][i] != hands["second"][i]+hands["each"][i] || hands["none"][i] != 0 {
						t.Fatal("choices do not add up", hands)
					}
				}
			}
		}
	}
}

func firstHand(t *testing.T, session *Session) ([]int, string) {
	t.Helper()
	var state struct {
		StartingCards string
		Bank          [][]int
	}
	if err := json.Unmarshal([]byte(session.CommittedState()), &state); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(session.CommittedState(), "startingCards") != (state.StartingCards != "") {
		t.Fatal("a start without a choice left a trace")
	}
	return state.Bank[1], state.StartingCards
}

func TestStartingCardsRefusals(t *testing.T) {
	session, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, option := range []string{`"second"`, `null`, `{}`, `{"startingCards":"both"}`, `{"startingCards":true}`, `{"startingCards":"second","x":1}`} {
		if _, err := session.StartLive(strings.TrimSuffix(developmentStart, "]") + "," + option + "]"); err == nil {
			t.Fatal("accepted", option)
		}
	}
	for _, start := range []string{
		`["standard","off",2,"place",10,["center",0,-1],{"startingCards":"second"}]`,
		strings.Replace(withCards(developmentStart, "second"), "0,1,2", "1,1,2", 1),
		strings.Replace(withCards(guildsStart, "second"), "0,1,2", "1,1,2", 1),
		strings.TrimSuffix(withCards(developmentStart, "second"), "]") + ",1]",
	} {
		if _, err := session.StartLive(start); err == nil {
			t.Fatal("accepted", start)
		}
	}
	// The committed state must repeat the choice and still match the deck.
	start := withCards(developmentStart, "second")
	state, err := session.StartLive(start)
	if err != nil {
		t.Fatal(err)
	}
	for _, changed := range []string{
		strings.Replace(state, `"startingCards":"second"`, `"startingCards":"each"`, 1),
		strings.Replace(state, `"startingCards":"second"`, `"startingCards":""`, 1),
		strings.Replace(state, `"patrol"`, `"charter"`, 1),
	} {
		if changed == state || session.matchesProgressOpening(start, changed) {
			t.Fatal("accepted a changed opening")
		}
	}
}

func TestTableStartingCards(t *testing.T) {
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"standard", "expansion"} {
		for cards, want := range map[StartingCards]string{BothStartingCards: "[1 1 1 0 1 1]", EachResource: "[1 1 1 0 1 1]",
			SecondBuilding: "[0 0 0 0 0 0]", NoStartingCards: "[0 0 0 0 0 0]"} {
			table, err := OpenTableWith(selection, mode, 4, 13, [32]byte{3}, TableOptions{StartingCards: cards})
			if err != nil {
				t.Fatal(err)
			}
			if view := table.View(1); view.StartingCards != cards || fmt.Sprint(view.Hand) != want {
				t.Fatal("wrong table hand", mode, cards, view.Hand)
			}
		}
	}
	if _, err := OpenTableWith(selection, "standard", 4, 13, [32]byte{3}, TableOptions{StartingCards: "both"}); err == nil {
		t.Fatal("accepted an unknown choice")
	}
	if _, err := OpenTableWithBot(selection, "standard", 4, 13, [32]byte{3}, ""); err == nil {
		t.Fatal("an empty strategy played as Scout")
	}
}
