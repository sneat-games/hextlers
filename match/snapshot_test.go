package match

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// These are the decision transcripts of the four profiled games at 6502dd41.
// Hash the ordered operation, argument digest and exact returned action digest.
// A matching winner or a matching number of turns alone is insufficient.
// specscore:verifies feature/bots#ac:shared-runtime
func TestGuildsDecisionTranscripts(t *testing.T) {
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	earlier, err := Earlier(false, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	current, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		rules     *Session
		seed      byte
		decisions int
		digest    string
	}{
		// Recorded by the released engine 2ab0d1f, for its rules and its Scout.
		{earlier, 5, 732, "1745a4a4eb5094e76eae185a1b176a78e5e6714f35af0fe6fc1b42249847bf4e"},
		{earlier, 6, 622, "367899ad8d8c353f13c691c3f7837ed337f4233d2af934ac357ffcf481ede9b4"},
		{earlier, 7, 542, "12a0b58bad7acf1d5ec003760512fe05937bbfe52edcd6d74f667def4d79d9c3"},
		{earlier, 8, 759, "7e234a4fadbc221b5811fd865d6640139ba558f6f85df43b5b995911eba545d8"},
		{current, 5, 673, "82a3911bae5ab18982adc245537333b2ae71eeae4e2e0ede31f38c803c83c8aa"},
		{current, 6, 715, "93e75e7638329a516fb98cab0175c5c3a64483e91114acfe16d3f45732091464"},
		{current, 7, 533, "548c7a82763966b8fe7bee2039ddc36ae765443028450ddd78aff2f41bd3be65"},
		{current, 8, 876, "1f794e11fc0ef98cf1215c5b8ca570f5e213327babb31987ff5ba976e0d64f6d"},
	} {
		t.Run(fmt.Sprintf("seed-%d-%d", tc.seed, tc.decisions), func(t *testing.T) {
			table, err := startTable(sel, "expansion", 4, 13, [32]byte{tc.seed}, *tc.rules, BothStartingCards)
			if err != nil {
				t.Fatal(err)
			}
			trace := sha256.New()
			for i := 1; i <= tc.decisions; i++ {
				opening := table.pos.Opening != 0
				seat, action := scoutTableAction(t, table, i)
				op, arg := "decide", fmt.Sprintf("[2,2,2,%d]", seat)
				if opening {
					op, arg = "bot", "[2,2,2]"
				}
				if _, err := fmt.Fprintf(trace, "%s %x %x\n", op, sha256.Sum256([]byte(arg)), sha256.Sum256([]byte(action))); err != nil {
					t.Fatal(err)
				}
				if (table.pos.Won != 0) != (i == tc.decisions) {
					t.Fatalf("unexpected game length at decision %d", i)
				}
			}
			if got := fmt.Sprintf("%x", trace.Sum(nil)); got != tc.digest {
				t.Fatalf("decision trace %s, expected %s", got, tc.digest)
			}
			t.Logf("%d decisions matched", tc.decisions)
		})
	}
}

func TestSnapshotSharesOnlyUnchangedArrays(t *testing.T) {
	raw := func(s string) *starlark.Dict {
		v, err := decodeValue(starlark.String(s))
		if err != nil {
			t.Fatal(err)
		}
		return v.(*starlark.Dict)
	}
	prior := raw(`{"edges":[[0,1],[1,2]],"sites":[[1,2,[[3,1]]],[0,0,[]]],"stock":[1]}`)
	prior.Freeze()
	input := raw(`{"edges":[[0,1],[1,2]],"sites":[[1,2,[[3,2]]],[0,0,[]]],"stock":[1.0]}`)
	next, err := snapshotAgainst(input, prior)
	if err != nil {
		t.Fatal(err)
	}
	next.Freeze()
	d := next.(*starlark.Dict)
	sites := field(d, "sites").(*starlark.List)
	original := field(prior, "sites").(*starlark.List)
	if field(d, "edges") != field(prior, "edges") || sites == original || sites.Index(0) == original.Index(0) || sites.Index(1) != original.Index(1) {
		t.Fatal("promoting a knight must only replace the affected rows")
	}
	if _, ok := field(d, "stock").(*starlark.List).Index(0).(starlark.Float); !ok {
		t.Fatal("numeric type lost")
	}
	// A new child can form a cycle even when its parent matches an old prefix.
	bad := starlark.NewList(nil)
	_ = bad.Append(bad)
	if _, err = snapshotAgainst(bad, field(prior, "stock")); err == nil {
		t.Fatal("accepted a cycle")
	}
	budget := 1
	if sameArray(starlark.NewList([]starlark.Value{starlark.String("huge")}), field(prior, "stock").(*starlark.List), &budget) {
		t.Fatal("unbudgeted value")
	}
	budget = 6
	if !sameArray(field(d, "edges").(*starlark.List), field(prior, "edges").(*starlark.List), &budget) || budget != 0 {
		t.Fatal("shared subtrees must still count against the budget")
	}
}

func TestFailedArrayScansHaveSeparateLimit(t *testing.T) {
	one := starlark.NewList([]starlark.Value{starlark.MakeInt(1)})
	two := starlark.NewList([]starlark.Value{starlark.MakeInt(2)})
	prior := starlark.NewList([]starlark.Value{one, one})
	prior.Freeze()
	input := starlark.NewList([]starlark.Value{two, one})
	// The first two comparisons reveal a mismatch. Copy the rest normally
	// without reducing the independent allowance for the five JSON nodes.
	budget := snapshotBudget{remaining: 5, comparisons: 2}
	got, err := copyValue(input, prior, make([]starlark.Value, 0, 8), 0, &budget)
	if err != nil || budget != (snapshotBudget{}) || got.String() != "[[2], [1]]" || got.(*starlark.List).Index(1) == one {
		t.Fatalf("comparison fallback: %v, %v, %+v", got, err, budget)
	}
}

func TestScratchIsolationAndCapacity(t *testing.T) {
	w := new(snapshotScratch)
	a, items := w.list(1)
	items[0] = starlark.MakeInt(1)
	b, other := w.list(1)
	other[0] = starlark.MakeInt(2)
	if err := a.Append(starlark.MakeInt(3)); err != nil || b.Index(0) != starlark.MakeInt(2) {
		t.Fatal("neighbor overwritten", err)
	}
	large, values := w.list(len(w.cells) + 1)
	values[0] = a
	if large.Index(0) != a {
		t.Fatal("bad overflow list")
	}
	// Include both resized and frozen lists in the workspace reset.
	a.Freeze()
	if err := b.Clear(); err != nil {
		t.Fatal(err)
	}
	w.release()
}

func TestReusedRowScans(t *testing.T) {
	w := new(snapshotScratch)
	defer w.release()
	th := thread(decisionSteps)
	th.SetLocal(workspaceKey, w)
	rows := starlark.NewList(nil)
	for i := range 54 {
		_ = rows.Append(starlark.NewList([]starlark.Value{starlark.MakeInt(i)}))
	}
	scan := func() *starlark.List {
		value, err := starlark.Call(th, moduleGlobals["enumerate"], starlark.Tuple{rows}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return value.(*starlark.List)
	}
	first := scan()
	old := w.scans[rows.Len()%len(w.scans)]
	row := rows.Index(0).(*starlark.List)
	_ = row.Append(starlark.MakeInt(5))
	_ = first.Clear()
	second := scan()
	if second.Len() != 54 || second.Index(0).(starlark.Tuple)[1] != row || w.scans[rows.Len()%len(w.scans)] != old {
		t.Fatal("a fresh enumeration must see the same updated row")
	}
	_ = rows.SetIndex(0, rows.Index(1))
	if old.matches(rows) || scan().Index(0).(starlark.Tuple)[1] != rows.Index(1) {
		t.Fatal("stale enumeration after replacement")
	}
	_ = rows.Append(starlark.None)
	if old.matches(rows) || scan().Len() != 55 {
		t.Fatal("stale enumeration after resize")
	}
	_ = rows.SetIndex(0, starlark.Tuple{starlark.MakeInt(7)})
	count := w.count
	if scan().Len() != 55 || w.count != count {
		t.Fatal("tuple rows must use ordinary enumeration")
	}
	if _, err := starlark.Call(th, moduleGlobals["enumerate"], nil, nil); err == nil {
		t.Fatal("missing argument accepted")
	}
}

func TestReadOnlyBoardAndPrivateTradeScratch(t *testing.T) {
	selection, err := packs.Compose("standard,cities-and-knights,farm,storm-ports")
	if err != nil {
		t.Fatal(err)
	}
	custom := strings.Replace(bot, "def trade(", "def base_trade(", 1) + `
def trade(view, level, risk, aggression):
    view["market"]["used"].append(0)
    view["market"]["used"].pop()
    action = base_trade(view, level, risk, aggression)
    view["board"]["edges"][0].append(99)
    view["board"]["roads"][0].append(99)
    view["board"]["edges"].append([42, 43])
    view["board"]["roads"].append([42, 43, 1])
    return action
`
	table, err := OpenTableWithBot(selection, "expansion", 4, 13, [32]byte{5}, custom)
	if err != nil {
		t.Fatal(err)
	}
	oracle, err := openOracleTable(selection, custom, "expansion", 4, 13, [32]byte{5})
	if err != nil {
		t.Fatal(err)
	}
	s := &table.session
	if !s.readBoard {
		t.Fatal("custom bot did not receive the shared board path")
	}
	for i := 0; table.pos.Opening != 0 || table.pos.Die == 0 || table.pos.ProgressPhase != "" || table.pos.Before; i++ {
		if i >= 100 {
			t.Fatal("never reached trading")
		}
		if err := oracle.ScoutTrade(oracle.pos.P); err != nil {
			t.Fatal(err)
		}
		if err := table.ScoutTrade(table.pos.P); err != nil {
			t.Fatal(err)
		}
	}
	prior := s.native.(*starlark.Dict)
	before := s.CommittedState()
	seat := table.pos.P
	first, err := table.scoutDecision("decide", seat)
	if err != nil {
		t.Fatal(err)
	}
	if want, err := oracle.scoutDecision("decide", seat); err != nil || first != want || before != oracle.session.CommittedState() {
		t.Fatalf("native choice %q, JSON choice %q, error %v", first, want, err)
	}
	slot := s.income[seat-1]
	if slot.source.terrain == nil || slot.source.terrain != field(prior, "terrain") {
		t.Fatal("no frozen tile cache")
	}
	again, err := table.scoutDecision("decide", seat)
	if err != nil || first != again || s.income[seat-1] != slot || s.native != prior || s.CommittedState() != before {
		t.Fatal("decision leaked scratch values", err)
	}
	w := &snapshotScratch{board: prior}
	inputs := starlark.Tuple{nil, nil, slot.source.terrain, starlark.NewList(nil), starlark.None}
	if w.tileSource(inputs, 54, -1) != (frozenTiles{}) {
		t.Fatal("untrusted corners cached")
	}
	if err := table.ScoutTrade(seat); err != nil {
		t.Fatal(err)
	}
	if err := oracle.ScoutTrade(seat); err != nil || s.CommittedState() != oracle.session.CommittedState() || table.random != oracle.random {
		t.Fatal("mutating custom bot changed the replay", err)
	}
	if field(table.session.native.(*starlark.Dict), "edges") != field(prior, "edges") {
		t.Fatal("replaced unchanged geometry")
	}
}

// Running one fork must not overwrite live lists or the cache of a sibling.
func TestParallelDecisionForks(t *testing.T) {
	sel, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		t.Fatal(err)
	}
	game, err := OpenTable(sel, "expansion", 4, 13, [32]byte{5})
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 30; i++ {
		scoutTableAction(t, game, i)
	}
	snapshot := nativeSnapshot(t, game)
	before := game.session.income
	reference := *game
	for i := 1; i <= 24; i++ {
		scoutTableAction(t, &reference, i)
	}
	want := nativeSnapshot(t, &reference)
	for i := range 4 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			fork := *game
			for j := 1; j <= 24; j++ {
				scoutTableAction(t, &fork, j)
			}
			if nativeSnapshot(t, &fork) != want || fork.random != reference.random || nativeSnapshot(t, game) != snapshot || game.session.income != before {
				t.Fatal("a fork changed a sibling's state or random stream")
			}
		})
	}
}

// Exercise the first open trade window after the opening placements.
// Timing excludes compilation, setup and applying the selected action.
func BenchmarkGuildsDecision(b *testing.B) {
	selection, err := packs.Compose("standard,cities-and-knights")
	if err != nil {
		b.Fatal(err)
	}
	table, err := OpenTable(selection, "expansion", 4, 13, [32]byte{5})
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		if table.pos.Opening == 0 && table.pos.Die != 0 && table.pos.ProgressPhase == "" && !table.pos.Before && table.pos.Discard == 0 {
			break
		}
		if err := table.ScoutTrade(table.pos.P); err != nil {
			b.Fatal(err)
		}
	}
	policy, seat := "decide", table.pos.P
	want, err := table.scoutDecision(policy, seat)
	if err != nil || table.pos.Opening != 0 || table.pos.Die == 0 {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		got, err := table.scoutDecision(policy, seat)
		if err != nil || got != want {
			b.Fatal(got, err)
		}
	}
}

// Compare the policy helpers with the pinned release as well as an explicit
// expected result. The order of the action list determines the recorded move.
// specscore:verifies feature/bots#ac:shared-runtime
func TestBuildSitesAndMenuAcrossRevisions(t *testing.T) {
	recruitAtHome := map[string]string{"previous": `[["recruit",0]]`, "current": `[]`}
	for name, b := range map[string]StandardBundle{"previous": PreAllocationStandardBundle(), "current": EmbeddedStandardBundle()} {
		t.Run(name, func(t *testing.T) {
			const sites = `
def check():
    # Visit 1-2 first. An in-place union would leak seat 2 through 1 to 0.
    board = {"player":1,"sites":[[0,0]]*4,"edges":[[1,2],[0,1],[2,3]],
             "roads":[[0,1,1],[2,3,2]],"routeCache":{}}
    first = _build_sites(board)
    if first[0] != [0,1] or first[2] != {0:{},1:{2:True}}:
        fail("rival propagated beyond one edge",first)
    cached = _build_sites(board)
    board["routeCache"] = {}
    if cached != _build_sites(board):
        fail("cached and fresh build sites differ")
check()
`
			const menu = `
def allow(*args):
    return True
def check():
    s = {"p":1, "sites":[[1,1,[]],[1,0,[[9,2],[3,1]]],[0,0,[]],[0,0,[]],[0,0,[]]],
         "edges":[[0,1],[1,2],[1,3],[2,4]],"roads":[[1,2,1]],"stock":[0,1],"combat":"off"}
    expected = [["wait"],["city",0]]+RECRUIT_AT_HOME+[["promote",1,9],["promote",1,3],
                ["settle",2],["recruit",2],["road",0,1],["road",1,3],["road",2,4]]
    got = candidates(s,allow,None)
    if got != expected:
        fail("changed move order", got)
    # Only our unit at 1 connects these roads. It is the second endpoint
    # of one edge and the first endpoint of the other.
    s.update(sites=[[0,0,[]],[1,0,[[9,1]]],[0,0,[]]], edges=[[0,1],[1,2]], roads=[])
    if candidates(s,allow,None) != [["wait"],["promote",1,9],["road",0,1],["road",1,2]]:
        fail("missing connection through an owned site")
check()
`
			for _, test := range []struct{ name, source, fixture string }{
				{"bot", b.Scout, sites}, {"standard", b.Standard, strings.Replace(menu, "RECRUIT_AT_HOME", recruitAtHome[name], 1)},
			} {
				program, err := loadMatchModule(test.name, test.source, false)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread(decisionSteps), "probe.star", test.fixture, program); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
