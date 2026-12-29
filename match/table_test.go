package match

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

func TestTable(t *testing.T) {
	for _, profile := range []struct {
		mode, extras string
		n, goal      int
	}{
		{"standard", "", 2, 10}, {"standard", ",farm,iron-world", 3, 6}, {"expansion", "", 4, 6}, {"expansion", ",conquestor", 2, 6},
	} {
		s, err := packs.Compose("standard,cities-and-knights" + profile.extras)
		if err != nil {
			t.Fatal(err)
		}
		game, err := OpenTable(s, profile.mode, profile.n, profile.goal, [32]byte{7})
		if err != nil {
			t.Fatal(err)
		}
		for i := range 2000 {
			v := game.View(0)
			if v.Won != 0 {
				t.Log(profile, i, v.Won)
				break
			}
			if i == 1999 {
				t.Fatal("did not finish", profile, v.Turn, v.Score)
			}
			for n := 1; n <= profile.n; n++ {
				own := game.View(n)
				if own.Seat != n || len(own.Hand) != 6 || (len(own.Menu) > 0) != (v.P == n) {
					t.Fatal("wrong seat projection", n, v.Turn)
				}
				raw, _ := json.Marshal(own)
				if strings.Contains(string(raw), "Decks") || strings.Contains(string(raw), "Bank") {
					t.Fatal("private state escaped")
				}
			}
			if err := game.Scout(); err != nil {
				t.Fatal(profile, i, v.Turn, game.pos.Phase, err)
			}
		}
	}
}

func TestTableRejectsFaultyProviders(t *testing.T) {
	sel, _ := packs.Compose("standard,cities-and-knights")
	if _, err := OpenTable(packs.Selection{}, "standard", 2, 4, [32]byte{}); err == nil {
		t.Fatal("no rules")
	}
	if _, err := OpenTable(sel, "standard", 1, 4, [32]byte{}); err == nil {
		t.Fatal("bad count")
	}
	game, err := OpenTable(sel, "standard", 2, 4, [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	if game.Step(-1) == nil || game.apply("roll", "7") == nil || game.read("null") == nil || game.read("{") == nil {
		t.Fatal("invalid transition accepted")
	}
	if game.View(0).Opening != 1 {
		t.Fatal("corrupt state")
	}
	for _, tc := range []struct{ body, want string }{
		{"fail('bad bot')", "bad bot"},
		{"return 'null'", "invalid syntax"},
		{"return '0' if op == 'bot' else '{}'", "invalid match position"},
		{"return '0' if op == 'bot' else '{\"p\":1,\"bank\":[[],[]],\"progressRandom\":[0]}'", "invalid draw bound"},
		{"return '0' if op == 'bot' else '{\"p\":1,\"bank\":[[],[]]}'", "too many automatic transitions"},
	} {
		s, err := bind(sel, bot, "def invoke(raw, op, data):\n    "+tc.body+"\n")
		if err != nil {
			t.Fatal(err)
		}
		game.session = *s
		if err = game.Scout(); err == nil || !strings.Contains(err.Error(), tc.want) || game.session.CommittedState() != "null" {
			t.Fatal(tc.want, err)
		}
	}
}
