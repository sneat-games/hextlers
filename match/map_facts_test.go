package match

import (
	"encoding/json"
	"strings"
	"testing"

	"go.starlark.net/starlark"
)

const incomeProbe = `
def choose(menu, level, risk, aggression, pending=False, board=None):
    if board == None:
        return 0
    if level == 3:
        board["income"][0].append((42, 42, False))
    return board["income"]

def trade(view, *args):
    return None
`

// specscore:verifies feature/bots#ac:map-projection
func TestPublicIncomeCacheReusesUnchangedSectors(t *testing.T) {
	bundle := EmbeddedStandardBundle()
	bundle.Scout = incomeProbe
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	baselineBundle := bundle
	baselineBundle.Bridge = strings.Replace(bridge, "    income = map_income(", "    income = None # map_income(", 1)
	baseline, err := baselineBundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	game := pin.Open()
	x := run(t, &game, "start", progressStart(scoutGuilds, progressOrders))
	for x.Opening > 0 {
		x = run(t, &game, "step", "0")
	}
	corners, roads := rivalAwardBoard()
	corners[12] = scenarioSite{owner: 1, army: [][2]int{{1, 2}}}
	stageScoutBoard(t, &game, x, corners, roads, RouteAward{Holder: 2, Lengths: []int{0, 3, 5, 1}, Minimum: 5, Points: 2})
	stageScoutCards(t, &game, 1, map[string]bool{"1": true})
	marketFixture(t, &game, map[string]any{"bank": [][]int{{}, {2, 0, 2, 0, 0, 0}, make([]int, 6), make([]int, 6)}})
	x = scoutGuildsRoll(t, &game)

	project := func(sess *Session) *publicIncome {
		t.Helper()
		original := sess.CommittedState()
		control, err := baseline.Restore(original)
		if err != nil {
			t.Fatal(err)
		}
		want, err := control.Run("bot", "[2,2,2]")
		if err != nil {
			t.Fatal(err)
		}
		got, err := sess.Run("bot", "[2,2,2]")
		if err != nil || got != want || sess.CommittedState() != original {
			t.Fatalf("cached and full map projections disagree: %v", err)
		}
		var state struct{ P int }
		if err := json.Unmarshal([]byte(original), &state); err != nil {
			t.Fatal(err)
		}
		entry := sess.income[(state.P-1)%len(sess.income)]
		if entry.seat != state.P || entry.mapFacts == nil {
			t.Fatal("expected cached facts for the deciding seat")
		}
		return entry.mapFacts
	}
	checkSectors := func(before, after *publicIncome, changed ...[]int) {
		t.Helper()
		want := map[int]bool{}
		for _, sector := range changed {
			for _, v := range sector {
				want[v] = true
			}
		}
		for v := range before.vertices {
			if (before.vertices[v] != after.vertices[v]) != want[v] {
				t.Fatalf("rebuilt vertex %d = %t, expected affected vertices %v", v, before.vertices[v] != after.vertices[v], want)
			}
		}
		t.Logf("rebuilt %d of %d vertices", len(want), len(after.vertices))
	}

	before := project(&game)
	control, err := baseline.Restore(game.CommittedState())
	if err != nil {
		t.Fatal(err)
	}
	cache := game.income
	cachedThread, controlThread := thread(decisionSteps), thread(decisionSteps)
	cachedThread.SetLocal(incomeCacheKey, &cache)
	for _, call := range []struct {
		session *Session
		worker  *starlark.Thread
	}{{&game, cachedThread}, {&control, controlThread}} {
		args := starlark.Tuple{starlark.String(call.session.CommittedState()), starlark.String("bot"), starlark.String("[2,2,2]")}
		if _, err := starlark.Call(call.worker, call.session.runner, args, nil); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("public projection used %d Starlark steps with cache, %d on full recomputation", cachedThread.ExecutionSteps(), controlThread.ExecutionSteps())
	if cachedThread.ExecutionSteps() >= controlThread.ExecutionSteps() {
		t.Fatal("cached projection should leave more of the decision budget for the strategy")
	}
	x = move(t, &game, x, "road")
	afterBuild := project(&game)
	checkSectors(before, afterBuild)
	x = move(t, &game, x, "move")
	afterMove := project(&game)
	checkSectors(afterBuild, afterMove)

	marketFixture(t, &game, map[string]any{"robber": 0})
	afterBlock := project(&game)
	checkSectors(afterMove, afterBlock, x.Tiles[0])

	fork := game
	marketFixture(t, &fork, map[string]any{"robber": 1})
	afterRetarget := project(&fork)
	checkSectors(afterBlock, afterRetarget, x.Tiles[0], x.Tiles[1])
	if project(&game) != afterBlock {
		t.Fatal("fork replaced the original cache entry")
	}

	// A changed number, terrain kind, commodity, or tile corner affects
	// only the previous and current vertices of the changed tiles.
	x.Terrain[2][1], x.Terrain[3][1] = x.Terrain[3][1], x.Terrain[2][1]
	x.Terrain[4][0] = 5
	x.Guilds[5] = 2
	oldCorners := append([]int(nil), x.Tiles[6]...)
	x.Tiles[6][0] = x.Tiles[13][0]
	marketFixture(t, &fork, map[string]any{"terrain": x.Terrain, "guilds": x.Guilds, "tiles": x.Tiles})
	afterTerrain := project(&fork)
	checkSectors(afterRetarget, afterTerrain, x.Tiles[2], x.Tiles[3], x.Tiles[4], x.Tiles[5], oldCorners, x.Tiles[6])

	marketFixture(t, &fork, map[string]any{"p": 2})
	otherSeat := project(&fork)
	checkSectors(afterTerrain, otherSeat, allVertices(len(x.Sites)))
	if project(&game) != afterBlock || fork.income[0].mapFacts != afterTerrain {
		t.Fatal("a different player's decision replaced the previous player's map")
	}

	mutated, err := game.Run("bot", "[3,2,2]")
	if err != nil || !strings.Contains(mutated, "42") || project(&game) != afterBlock {
		t.Fatal("custom bot cannot edit without sharing changes", err)
	}

	restored, err := pin.Restore(game.CommittedState())
	if err != nil || restored.income != (incomeCache{}) {
		t.Fatal("restore inherited a prior decision's cache", err)
	}
	checkSectors(afterBlock, project(&restored), allVertices(len(x.Sites)))
	if pin.Open().income != (incomeCache{}) {
		t.Fatal("new game inherited another game's cache")
	}

	// No extra layout constraint is imposed on extension providers. A larger
	// public map uses the same full projection as before.
	manySites := append(x.Sites, make([][]any, 129-len(x.Sites))...)
	for i := len(x.Sites); i < len(manySites); i++ {
		manySites[i] = []any{0, 0, []any{}}
	}
	marketFixture(t, &fork, map[string]any{"sites": manySites})
	control, err = baseline.Restore(fork.CommittedState())
	if err != nil {
		t.Fatal(err)
	}
	want, err := control.Run("bot", "[2,2,2]")
	if err != nil {
		t.Fatal(err)
	}
	got, err := fork.Run("bot", "[2,2,2]")
	if err != nil || got != want || fork.income[1].mapFacts != otherSeat {
		t.Fatal("fallback projection differed or displaced the bounded cache", err)
	}
}

func allVertices(n int) []int {
	vertices := make([]int, n)
	for i := range vertices {
		vertices[i] = i
	}
	return vertices
}

func TestMapIncomeMalformedCacheInputsFallBack(t *testing.T) {
	for _, input := range []string{
		`{"terrain":[],"tiles":[[]],"guilds":null}`,
		`{"terrain":[[0]],"tiles":[[0]],"guilds":null}`,
		`{"terrain":[[0,2]],"tiles":[[0]],"guilds":["disabled"]}`,
		`{"terrain":[[0,2]],"tiles":[[-1]],"guilds":null}`,
	} {
		state := parseTestCardState(t, input)
		args := starlark.Tuple{starlark.MakeInt(1), starlark.MakeInt(1), stateField(state, "terrain"), stateField(state, "tiles"), stateField(state, "guilds"), starlark.MakeInt(-1)}
		got, err := starlark.Call(thread(decisionSteps), mapIncome, args, nil)
		if err != nil || got != starlark.None {
			t.Fatal("unrecognized map should use the rule's original projection", input, got, err)
		}
	}
}

func TestPublicIncomePreservesNullGuilds(t *testing.T) {
	bundle := EmbeddedStandardBundle()
	bundle.Scout = incomeProbe
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	game := pin.Open()
	const start = `["standard","off",2,"place",10,["center",0,-1],"robber"]`
	run(t, &game, "start", start)
	if _, err := game.Run("bot", "[2,2,2]"); err != nil || game.income[0].mapFacts == nil {
		t.Fatal("omitted guilds should allow a cached Standard projection", err)
	}
	marketFixture(t, &game, map[string]any{"guilds": nil})
	raw := game.CommittedState()
	restored, err := pin.Restore(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, session := range []*Session{&game, &restored} {
		got, err := session.Run("bot", "[2,2,2]")
		if got != "" || err == nil || !strings.Contains(err.Error(), "NoneType[int]") || session.CommittedState() != raw {
			t.Fatalf("explicit null guilds must keep the original projection error: %d bytes, %v", len(got), err)
		}
	}
}

func TestMapIncomeRejectsMalformedCalls(t *testing.T) {
	for _, tc := range []struct {
		name   string
		args   starlark.Tuple
		kwargs []starlark.Tuple
	}{
		{name: "missing arguments"},
		{name: "extra argument", args: starlark.Tuple{
			starlark.None, starlark.None, starlark.None, starlark.None, starlark.None, starlark.None, starlark.None,
		}},
		{name: "unexpected keyword", args: starlark.Tuple{
			starlark.MakeInt(1), starlark.MakeInt(1), starlark.Tuple{}, starlark.Tuple{}, starlark.None, starlark.MakeInt(-1),
		}, kwargs: []starlark.Tuple{{starlark.String("extra"), starlark.None}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := starlark.Call(thread(decisionSteps), mapIncome, tc.args, tc.kwargs)
			if err != nil || got != starlark.None {
				t.Fatal("malformed call should decline the cached projection", got, err)
			}
		})
	}
}
