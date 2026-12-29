package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/match"
)

func TestLocalCommands(t *testing.T) {
	for _, args := range []string{"play -unknown", "play -limit 0", "play -seats 1", "play -mode unknown", "play -goal 3", "simulate extra", "simulate -extension missing", "play -extension missing", "serve -humans 5", "serve -listen invalid", "serve -seed 1", "serve -extension packs/farm"} {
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
		{"simulate -extension ../../packs/testdata/storm-ports -extension ../../packs/farm -goal 6 -seed 7", "", `"cases":76`},
		{"play -extension ../../packs/testdata/storm-ports -goal 6 -seed 7", strings.Repeat("scout\n", 400), `"Rules":[{"Rule":"storm-ports","Text":"Turns with closed ports","Turns":[0,`},
		{"play -extension ../../packs/testdata/storm-ports -goal 6 -seed 7", strings.Repeat("scout\n", 400), "· Ports closed · Storm Ports\n"},
		{"play -extension ../../packs/testdata/storm-ports -goal 6 -seed 7", strings.Repeat("scout\n", 400), "Ports: Closed this turn · Storm Ports. The bank still trades four for one."},
		{"play -goal 4 -limit 1", "board\n-1\n0\n", "That choice is unavailable."},
		{"play -limit 9", "0\n0\n0\n0\ntrade {}\ntrade " + `{"Op":"offer","Peers":[2],"Give":[1,0,0,0,0,0,0,0,0],"Take":[0,1,0,0,0,0,0,0,0]}` + "\n", "Trade unavailable."},
		{"play -goal 4", strings.Repeat("scout\n", 100), `"Winner":1`},
	} {
		out.Reset()
		if err := local(t.Context(), strings.Fields(tc.args), strings.NewReader(tc.input), &out); err != nil || !strings.Contains(out.String(), tc.want) {
			t.Fatal(tc.args, err, out.String())
		}
	}
}

// specscore:verifies feature/house-rules#ac:terminal
func TestVisible(t *testing.T) {
	if got := visible("Häfen\tzu\n\x1b[2J\u202e\u009b"); got != "Häfen\tzu\n\\u001b[2J\\u202e\\u009b" {
		t.Fatal(got)
	}
}

// Each event is printed once, also when the last decision caused it.
// specscore:verifies feature/house-rules#ac:terminal
func TestEventsPrintedOnce(t *testing.T) {
	seen := 0
	for _, limit := range []string{"20", "30", "40", "2000"} {
		var out strings.Builder
		args := strings.Fields("play -extension ../../packs/testdata/storm-ports -goal 8 -seed 7 -limit " + limit)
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
