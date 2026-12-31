package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/match"
)

func TestLocalCommands(t *testing.T) {
	for _, args := range []string{"play -unknown", "play -limit 0", "play -seats 1", "play -mode unknown", "play -goal 3", "play -starting-cards Second", "play -island old", "play -first 3", "play -first -1", "simulate -mode expansion -island homes", "simulate extra", "simulate -peer-trades -mode unknown", "simulate -extension missing", "play -extension missing", "serve -humans 5", "serve -listen invalid", "serve -seed 1", "serve -extension packs/farm"} {
		if err := run(strings.Fields(args), io.Discard); err == nil {
			t.Error("accepted", args)
		}
	}
	var out bytes.Buffer
	if err := run([]string{"serve", "-help"}, &out); err != nil || !strings.Contains(out.String(), "-listen") {
		t.Fatal("help", err)
	}
	for _, input := range []string{"", "quit\n"} {
		if err := local(t.Context(), []string{"play"}, strings.NewReader(input), io.Discard); err == nil {
			t.Error("accepted", input)
		}
	}
	for _, tc := range []struct{ args, input, want string }{
		{"simulate -mode expansion -limit 2", "", `"Winner":0`},
		{"simulate -extension ../../packs/farm -goal 4", "", `"cases":16`},
		{"simulate -extension ../../packs/storm-ports -extension ../../packs/farm -goal 6 -seed 7", "", `"cases":76`},
		{"play -extension ../../packs/storm-ports -goal 6 -seed 7", strings.Repeat("scout\n", 400), `"Rules":[{"Rule":"storm-ports","Text":"Turns with closed ports","Turns":[0,`},
		{"play -extension ../../packs/storm-ports -goal 6 -seed 7", strings.Repeat("scout\n", 400), "· Ports closed · Storm Ports\n"},
		{"play -extension ../../packs/storm-ports -goal 6 -seed 7", strings.Repeat("scout\n", 400), "Ports: Closed this turn · Storm Ports. The bank still trades four for one."},
		{"play -first 1 -limit 1", "0\n", "Seat 1 starts."},
		{"play -island homes -limit 1", "scout\nscout\nscout\nscout\n", "starts."},
		{"play -goal 4 -limit 1 -seed 2", "board\n-1\n0\n", "That choice is unavailable."},
		{"play -limit 9 -seed 2", "0\n0\n0\n0\ntrade {}\ntrade " + `{"Op":"offer","Peers":[2],"Give":[1,0,0,0,0,0,0,0,0],"Take":[0,1,0,0,0,0,0,0,0]}` + "\n", "Trade unavailable."},
		{"play -goal 4", strings.Repeat("scout\n", 100), `"Winner":1`},
	} {
		out.Reset()
		if err := local(t.Context(), strings.Fields(tc.args), strings.NewReader(tc.input), &out); err != nil || !strings.Contains(out.String(), tc.want) {
			t.Fatal(tc.args, err, out.String())
		}
	}
}

func TestSimulatePeerTrades(t *testing.T) {
	args := strings.Fields("simulate -peer-trades -seats 4 -seed 1")
	var first, second bytes.Buffer
	for _, out := range []*bytes.Buffer{&first, &second} {
		if err := local(t.Context(), args, strings.NewReader(""), out); err != nil {
			t.Fatal(err)
		}
	}
	if first.String() != second.String() {
		t.Fatal("same-seed simulations returned different results", first.String(), second.String())
	}
	var result struct{ Winner, Decisions, PeerOffers int }
	if err := json.Unmarshal(first.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Winner == 0 || result.Decisions == 0 || result.PeerOffers == 0 {
		t.Fatal("simulation did not finish with peer trades", result)
	}
	// An extension runs through the same simulator and still reports offers.
	args = strings.Fields("simulate -peer-trades -extension ../../packs/storm-ports -seats 4 -seed 1 -goal 6")
	first.Reset()
	if err := local(t.Context(), args, strings.NewReader(""), &first); err != nil {
		t.Fatal(err)
	}
	result = struct{ Winner, Decisions, PeerOffers int }{}
	if err := json.Unmarshal(first.Bytes(), &result); err != nil || result.Winner == 0 || result.PeerOffers == 0 {
		t.Fatal("extension simulation did not finish with peer trades", result, err)
	}
}

func TestSimulateCustomBotWithExtensions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.star")
	const source = `
def choose(menu, level, risk, aggression, pending=False, board=None):
    if board and board["opening"]:
        return len(menu) - 1
    return 0
def trade(view, level, risk, aggression):
    return ["pass", view["market"]["rev"], view["seat"]] if view["seat"] != view["active"] else None
`
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	for _, peer := range []bool{false, true} {
		args := []string{"simulate", "-bot", path, "-extension", "../../packs/farm", "-extension", "../../packs/storm-ports", "-limit", "3"}
		if peer {
			args = append(args, "-peer-trades")
		}
		var out bytes.Buffer
		if err := run(args, &out); err != nil {
			t.Fatal(err)
		}
		var result struct {
			Decisions, Winner int
			PeerOffers        *int
			Validation        struct{ Cases int }
			Rules             []match.RuleStat
		}
		if err := json.Unmarshal(out.Bytes(), &result); err != nil || result.Decisions != 3 || result.Winner != 0 ||
			(result.PeerOffers != nil) != peer || len(result.Rules) != 1 || result.Rules[0].Rule != "storm-ports" || result.Validation.Cases != 76 {
			t.Fatalf("unexpected result %+v (%v)", result, err)
		}
	}
	for _, args := range [][]string{
		{"simulate", "-bot", path + ".missing"},
		{"simulate", "-bot", os.DevNull},
		{"simulate", "-bot", "../../README.md"},
	} {
		if err := run(args, io.Discard); err == nil {
			t.Fatal("accepted unusable bot", args)
		}
	}
	invalidChoice := strings.Replace(source, "return len(menu) - 1", "return len(menu)", 1)
	if err := os.WriteFile(path, []byte(invalidChoice), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"simulate", "-bot", path, "-limit", "1"}, io.Discard); err == nil || !strings.Contains(err.Error(), "decision 1") {
		t.Fatal("simulation did not report the rejected decision", err)
	}
}

type terminalReader func() string

func (input terminalReader) Read(p []byte) (int, error) { return copy(p, input()), nil }

func TestTerminalWaitsForInvitedHuman(t *testing.T) {
	var out bytes.Buffer
	stage, offerAt := 0, 0
	input := terminalReader(func() string {
		text := out.String()
		switch stage {
		case 0:
			// Use Scout for seat one's own decisions until an opponent invites it.
			for _, line := range strings.Split(text[strings.LastIndex(text, "\nTurn ")+1:], "\n") {
				if data, ok := strings.CutPrefix(line, "Market (trade JSON) "); ok {
					var market match.MarketView
					if err := json.Unmarshal([]byte(data), &market); err != nil {
						t.Fatal(err)
					}
					if !market.Open && market.Offer != nil && len(market.Offer.Replies) == 0 {
						if len(market.Offer.Peers) != 1 || market.Offer.Peers[0] != 1 {
							t.Fatal("terminal displayed an offer for another seat", market.Offer.Peers)
						}
						stage, offerAt = 1, len(text)
						return "board\n"
					}
				}
			}
			return "scout\n"
		case 1:
			next := text[offerAt:]
			if !strings.Contains(next, "Robber ") || strings.Contains(next, "Turn ") {
				t.Fatal("viewing the board advanced the negotiation instead of waiting for the reply", next)
			}
			stage, offerAt = 2, len(text)
			return "trade {\"Op\":\"pass\"}\n"
		default:
			if strings.Contains(text[offerAt:], "Trade unavailable") {
				t.Fatal("terminal did not accept the delayed human reply")
			}
			return "quit\n"
		}
	})
	err := local(t.Context(), strings.Fields("play -seats 4 -seed 1"), input, &out)
	if stage != 2 || err == nil || !strings.Contains(err.Error(), "game abandoned") {
		t.Fatal("terminal did not wait for a human reply to a Scout offer", stage, err)
	}
}

// specscore:verifies feature/house-rules#ac:terminal
func TestVisible(t *testing.T) {
	if got := visible("Häfen\tzu\nTurn 1\x1b[2J\u202e\u00ad\U000e0041"); got != "Häfen\\u0009zu\n    Turn 1\\u001b[2J\\u202e\\u00ad\\U000e0041" {
		t.Fatal(got)
	}
}

// Each event is printed once, also when the last decision caused it.
// specscore:verifies feature/house-rules#ac:terminal
func TestEventsPrintedOnce(t *testing.T) {
	seen := 0
	for _, limit := range []string{"20", "30", "40", "2000"} {
		var out strings.Builder
		args := strings.Fields("play -extension ../../packs/storm-ports -goal 8 -seed 7 -limit " + limit)
		if err := local(t.Context(), args, strings.NewReader(strings.Repeat("scout\n", 2000)), &out); err != nil {
			t.Fatal(err)
		}
		text := out.String()
		var result struct{ Rules []match.RuleStat }
		if err := json.Unmarshal([]byte(text[strings.LastIndex(text, `{"Seed"`):]), &result); err != nil {
			t.Fatal(err)
		}
		counted := 0
		for _, n := range result.Rules[0].Turns {
			counted += n
		}
		if printed := strings.Count(text, "· Ports closed · Storm Ports"); printed != counted {
			t.Fatal(limit, printed, counted)
		}
		seen += counted
	}
	if seen == 0 {
		t.Fatal("no storm in any game")
	}
}
