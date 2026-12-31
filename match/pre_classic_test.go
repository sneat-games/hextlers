package match

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// Every row was recorded by the released engine 8cd0d11: the commands and the complete
// state after each of them, for a whole game played by its Scout.
// specscore:verifies feature/free-play#ac:earlier-rules
func TestPreClassicReplaysReleasedGames(t *testing.T) {
	for _, tc := range []struct {
		mode, packs string
		seats       int
		seed        byte
		digest      string
	}{
		{"expansion", "", 2, 1, "180 8fdd491ec689be750f608fbd0da7e5ac811a7c90ba19aa9a576b0a9eef919a41"},
		{"expansion", "", 3, 2, "349 92a7467d69ccb9435bce374311ce8e0526bbb01741ac9f2954c30ad5e1b75d44"},
		{"expansion", "farm,iron-world", 4, 3, "662 6f38aa53589fa5a35563bcae5b3e1c19118adc014e098ac0530a6a1f7c748c72"},
		{"expansion", "conquestor", 2, 4, "328 9731a60f84cda41d4f5e77cafdae8bff9d0b15bd2bcc9ded34279e4f16eb3919"},
		{"expansion", "conquestor", 4, 5, "739 f71107214d98287bb83405c4616d0b1be443e3700e245c6dcb1ccb5521ea3235"},
		{"expansion", "conquestor,farm,iron-world,storm-ports", 3, 6, "607 c8d33bdb5b5abe8819b838a1569703e6ade40901b4047d21f55e5a2e7ff643ed"},
		{"standard", "conquestor", 3, 7, "319 bf75cafad8b7f16fd66ed5643bda449658fe196a0f8ca1e71a6510ab543f2ed2"},
		{"standard", "farm,storm-ports", 4, 8, "532 b041c59e44e5720981b338c57e8a816f1a1824dae0fa6a10f6f5221d1f87d00e"},
	} {
		t.Run(strings.Trim(tc.mode+","+tc.packs, ","), func(t *testing.T) {
			if got := releasedGame(t, PreClassic, tc.mode, tc.packs, tc.seats, tc.seed); got != tc.digest {
				t.Fatalf("%q, want %q", got, tc.digest)
			}
		})
	}
}

func TestPreClassicBundle(t *testing.T) {
	bundle := PreClassicStandardBundle()
	if standardBundle(providerCatalogue{bundle}) != bundle || bundle.Digest() == EmbeddedStandardBundle().Digest() {
		t.Fatal("frozen sources selected a different adapter or Scout")
	}
	if got := fmt.Sprintf("%x", bundle.Digest()); got != "5700458645ed653403aeb6cf722fda841e04c50ff2c24bd2d638658a3bb9a595" {
		t.Fatal("frozen bundle changed", got)
	}
	for profile, want := range map[string]string{
		`["standard",3,"off","place","development"]`:         "a0d564fd181f3c771b3b261f490b0610d6cc88c1a17747922fc74936fc05ee8e",
		`["cities-and-knights",2,"expansion","off","place"]`: "92bd4a2c2e455d523ba7c0e470efc87fe208c25ee31a661cb2c423551bfabd7f",
	} {
		if got := fmt.Sprintf("%x", bundle.fingerprint("pre-classic-artifact", profile)); got != want {
			t.Fatal("frozen fingerprint changed", profile, got)
		}
	}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	game := pin.Open()
	if !game.SupportsDevelopment() || !game.SupportsProgress() || !game.readBoard {
		t.Fatal("lost a profile or its shared board")
	}
	// The earlier rules refuse the classic marker. They cannot apply it.
	bad(t, &game, "start", withClassic(developmentStart, "second"))
	run(t, &game, "start", withCards(developmentStart, "second"))
}

func withClassic(start, choice string) string {
	return strings.TrimSuffix(withCards(start, choice), "}]") + `,"classic":true}]`
}

// specscore:verifies feature/local-match#ac:classic
func TestClassicStart(t *testing.T) {
	for _, start := range []string{developmentStart, guildsStart} {
		session, err := New(false)
		if err != nil {
			t.Fatal(err)
		}
		command := withClassic(start, "second")
		state, err := session.StartLive(command)
		if err != nil || !strings.Contains(state, `"classic":true`) {
			t.Fatal(err, state)
		}
		if session.matchesProgressOpening(command, strings.Replace(state, `"classic":true`, `"classic":false`, 1)) {
			t.Fatal("accepted a changed opening")
		}
	}
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	both, err := OpenTableWith(selection, "standard", 3, 13, [32]byte{3}, TableOptions{Classic: true, StartingCards: BothNamed})
	if err != nil {
		t.Fatal(err)
	}
	if view := both.View(1); view.StartingCards != BothNamed || fmt.Sprint(view.Hand) != "[1 1 1 0 1 1]" {
		t.Fatal("wrong first hand with both starting cards", view.StartingCards, view.Hand)
	}
	for _, classic := range []bool{false, true} {
		table, err := OpenTableWith(selection, "expansion", 3, 13, [32]byte{3}, TableOptions{Classic: classic})
		if err != nil {
			t.Fatal(err)
		}
		want := BothStartingCards
		if classic {
			want = SecondBuilding
		}
		if view := table.View(0); view.Classic != classic || view.StartingCards != want {
			t.Fatal("wrong rules in the view", classic, view.StartingCards)
		}
	}
}
