package match

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
)

// Every row was recorded by the released engine 2ab0d1f: the commands and the
// complete state after each of them, for a whole game played by its Scout.
// specscore:verifies feature/free-play#ac:earlier-rules
func TestEarlierRulesReplayReleasedGames(t *testing.T) {
	for _, tc := range []struct {
		mode, packs string
		seats       int
		seed        byte
		digest      string
	}{
		{"expansion", "", 2, 1, "180 92b86b3bf2271e98d748929f4b8dfe690b6fdca3486a502565dd0caf8f36eb97"},
		{"expansion", "", 3, 2, "388 2bf07c1be869a6f94bc6d217069e1aadc137a71a2a9046c3aea14aa04bbf5be4"},
		{"expansion", "farm,iron-world", 4, 3, "630 0d48a8f1132c80d617a5b4368caa8acaaa3177dea4782a98f1c4de7423518e8f"},
		{"expansion", "conquestor", 2, 4, "347 63851b39c9bd03cb1d97eb3c8fae215bd66a130517c54270e67741dc7732f0ac"},
		{"expansion", "conquestor", 4, 5, "774 c617f6730756f941f009c71c1c80b9c8f16054a6c2a0812b5ec69e80c3b80491"},
		{"expansion", "conquestor,farm,iron-world,storm-ports", 3, 6, "465 343884f3a42f4b46dd7f00164ddfb42fa2bc91cbbfd4db2cba1bb4b9077049db"},
		{"standard", "conquestor", 3, 7, "281 b6d0cfdb956cfe9cdbcd2580ecff4e52b1dafda16e9ca3c05292553eebe0a376"},
		{"standard", "farm,storm-ports", 4, 8, "532 b041c59e44e5720981b338c57e8a816f1a1824dae0fa6a10f6f5221d1f87d00e"},
	} {
		t.Run(strings.Trim(tc.mode+","+tc.packs, ","), func(t *testing.T) {
			if got := releasedGame(t, Earlier, tc.mode, tc.packs, tc.seats, tc.seed); got != tc.digest {
				t.Fatalf("%q, want %q", got, tc.digest)
			}
		})
	}
}

type openRules func(combat, farm, iron bool, rules []string, shared ...packs.Answers) (*Session, error)

func releasedGame(t *testing.T, open openRules, mode, extra string, seats int, seed byte) string {
	t.Helper()
	has := func(id string) bool { return strings.Contains(extra, id) }
	sel, err := packs.Compose(strings.Trim("standard,cities-and-knights,"+extra, ","))
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	if has("storm-ports") {
		rules = []string{"storm-ports"}
	}
	session, err := open(has("conquestor"), has("farm"), has("iron-world"), rules)
	if err != nil {
		t.Fatal(err)
	}
	goal := 10
	if mode == "expansion" {
		goal = 13
	}
	table, err := startTable(sel, mode, seats, goal, [32]byte{seed}, *session, TableOptions{})
	if err != nil {
		t.Fatal(err)
	}
	trace := sha256.New()
	for i := 1; i < 5000; i++ {
		seat, action := scoutTableAction(t, table, i)
		_, _ = fmt.Fprintf(trace, "%d %s %s\n", seat, action, table.session.CommittedState())
		if table.pos.Won != 0 {
			return fmt.Sprintf("%d %x", i, trace.Sum(nil))
		}
	}
	t.Fatal("game did not finish")
	return ""
}

// The shared rule of a saved game plays under the earlier rules as well.
func TestEarlierRulesSelection(t *testing.T) {
	metadata, err := os.ReadFile("../packs/storm-ports/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	policy, err := os.ReadFile("../packs/storm-ports/storm.star")
	if err != nil {
		t.Fatal(err)
	}
	read, err := packs.ReadRule(metadata, policy)
	if err != nil {
		t.Fatal(err)
	}
	session, err := Earlier(true, false, false, []string{"storm-ports"}, read)
	if err != nil {
		t.Fatal(err)
	}
	if !session.SupportsProgress() || !session.SupportsDevelopment() || !session.readBoard {
		t.Fatal("earlier rules lost a profile or the shared board")
	}
	if _, err := Earlier(false, false, false, []string{"missing"}); err == nil {
		t.Fatal("accepted an unknown rule")
	}
	if _, err := Earlier(false, false, false, nil, packs.Answers{}); err == nil {
		t.Fatal("accepted invalid answers")
	}
}
