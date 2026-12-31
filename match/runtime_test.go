package match

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

func farmStrategy() string {
	return strings.Replace(bot, "def choose(", "def base_choose(", 1) + `
def choose(menu, level, risk, aggression, pending=False, board=None):
    if not pending:
        for i, move in enumerate(menu):
            if move[0] == "farm":
                return i
    return base_choose(menu, level, risk, aggression, pending, board)
`
}

const menuOnlyStrategy = `
def choose(menu, level, risk, aggression):
    return 0
def trade(view, level, risk, aggression):
    return None
`

func TestMenuOnlyStrategyUsesNativeTable(t *testing.T) {
	selection, _ := packs.Compose("standard,cities-and-knights")
	g, err := OpenTableWithBot(selection, "standard", 2, 4, [32]byte{1}, menuOnlyStrategy)
	if err != nil {
		t.Fatal(err)
	}
	if g.session.native == nil || g.session.SupportsRobber() || g.View(0).RobberOnline {
		t.Fatal("four-argument strategy did not open its compatible native profile")
	}
	options := TableOptions{Strategy: menuOnlyStrategy, StartingCards: SecondBuilding}
	if _, err := OpenTableWith(selection, "standard", 2, 4, [32]byte{1}, options); err != nil {
		t.Fatal(err)
	}
	if got, err := g.scoutDecision("bankbot", 1); err != nil || got != "0" {
		t.Fatal(got, err)
	}
}

// specscore:verifies feature/bots#ac:shared-runtime
func TestCustomStrategyAndExtensionsMatchJSONReplay(t *testing.T) {
	selection, err := packs.Compose("standard,cities-and-knights,farm,storm-ports")
	if err != nil {
		t.Fatal(err)
	}
	for _, peer := range []bool{false, true} {
		t.Run(fmt.Sprintf("peer=%t", peer), func(t *testing.T) {
			seed := [32]byte{1}
			native, err := OpenTableWithBot(selection, "standard", 4, 8, seed, farmStrategy())
			if err != nil {
				t.Fatal(err)
			}
			oracle, err := openOracleTable(selection, farmStrategy(), "standard", 4, 8, seed)
			if err != nil {
				t.Fatal(err)
			}
			if nativeSnapshot(t, native) != oracle.session.CommittedState() {
				t.Fatal("native opening differs")
			}
			var farm, closed, exchange, offered bool
			for index := 1; index <= 1500; index++ {
				policy := "bankbot"
				seat := oracle.pos.P
				if peer {
					policy = "decide"
					if waiting := oracle.Awaiting(1); waiting != 0 {
						seat = waiting
					}
				}
				want, err := oracle.scoutDecision(policy, seat)
				if err != nil {
					t.Fatalf("oracle decision %d: %v", index, err)
				}
				got, err := native.scoutDecision(policy, seat)
				if err != nil || got != want {
					t.Fatalf("decision %d native %q (%v), oracle %q", index, got, err, want)
				}
				for _, game := range []*Table{oracle, native} {
					if peer {
						err = game.ScoutTrade(seat)
					} else {
						err = game.Scout()
					}
					if err != nil {
						t.Fatalf("decision %d %q: %v", index, got, err)
					}
				}
				if native.session.state != "" || native.session.CommittedState() != oracle.session.CommittedState() || native.random != oracle.random ||
					!reflect.DeepEqual(native.log, oracle.log) || !reflect.DeepEqual(native.RuleEvents(), oracle.RuleEvents()) {
					t.Fatalf("decision %d %q changed state, random stream, trades or rule events", index, got)
				}
				checks := index == 1 || index%20 == 0 || native.pos.Won != 0
				for _, count := range native.pos.Farms {
					if !farm && count > 0 {
						farm, checks = true, true
					}
				}
				if !closed && len(native.pos.Market.Closed) > 0 {
					closed, checks = true, true
				}
				if !exchange && len(native.log) > 0 {
					exchange, checks = true, true
				}
				if !offered && native.pos.Market.Offer != nil {
					offered, checks = true, true
				}
				if checks {
					for seat := range 6 {
						if !reflect.DeepEqual(native.View(seat), oracle.View(seat)) {
							t.Fatalf("divergent full View after decision %d %q for seat %d", index, got, seat)
						}
					}
				}
				if native.pos.Won != 0 {
					if !farm || !closed || !exchange || offered != peer {
						t.Fatalf("missing exercise in %d decisions: farm %t, closed %t, exchange %t, offered %t", index, farm, closed, exchange, offered)
					}
					return
				}
			}
			t.Fatal("custom bot match did not finish")
		})
	}
}

func TestPinnedCustomStrategyRetainsCanonicalState(t *testing.T) {
	b := EmbeddedStandardBundle()
	b.Scout = strings.Replace(bot, "def choose(", "def original_choose(", 1) + `
def choose(menu, level, risk, aggression, pending=False, board=None):
    if board and board["opening"]:
        return len(menu) - 1
    return original_choose(menu, level, risk, aggression, pending, board)
`
	pin, err := b.Compile()
	if err != nil {
		t.Fatal(err)
	}
	actual := pin.Open()
	oracle, err := bindAdapter(b, b.Scout, b.Bridge, false)
	if err != nil {
		t.Fatal(err)
	}
	input := "[\"standard\",\"off\",3,\"place\",{\"untilWon\":10},[\"center\",0,-1],\"robber\"]"
	for _, s := range []*Session{&actual, oracle} {
		run(t, s, "start", input)
	}
	if actual.native == nil || actual.CommittedState() != oracle.CommittedState() {
		t.Fatal("custom Scout start was not canonical and native")
	}
	const settings = "[2,2,2]"
	a, ae := actual.Run("bot", settings)
	bChoice, be := oracle.Run("bot", settings)
	snapshot, snapErr := decodeValue(starlark.String(actual.CommittedState()))
	if ae != nil || be != nil || snapErr != nil || a != bChoice ||
		a != fmt.Sprint(field(snapshot.(*starlark.Dict), "menu").(*starlark.List).Len()-1) {
		t.Fatalf("custom Scout decision was %s (%v) and %s (%v), state %v", a, ae, bChoice, be, snapErr)
	}
	restored, err := pin.Restore(actual.CommittedState())
	if err != nil || restored.native == nil {
		t.Fatalf("restore did not prepare a native snapshot: %v", err)
	}
	step := run(t, &restored, "step", a)
	if want := run(t, oracle, "step", a); !reflect.DeepEqual(step, want) ||
		restored.CommittedState() != oracle.CommittedState() || restored.CommittedState() == actual.CommittedState() {
		t.Fatal("restore changed replay or shared mutable state")
	}
	if _, err := pin.Restore(`{"bad":1e999}`); err == nil {
		t.Fatal("accepted a snapshot containing a value the runtime cannot decode")
	}
}

func TestNativeAdapterKeepsWireSemantics(t *testing.T) {
	b := EmbeddedStandardBundle()
	b.Bridge = `
def invoke(raw, op, data):
    state = json.decode(raw)
    if op == "bot":
        return json.encode([state.keys(), type(state["integral"]), state["nested"]])
    return json.encode({"nested": ([1], [2]), "integral": 2.0, "negative": -0.0, "range": range(2), "big": 18446744073709551616})
`
	native, err := bind(b, b.Scout, b.Bridge)
	if err != nil || !native.nativeAdapter {
		t.Fatal("conventional adapter failed to bind natively", err)
	}
	oracle, err := bindAdapter(b, b.Scout, b.Bridge, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"test", "bot", "test", "bot"} {
		a, ae := native.Run(op, "null")
		b, be := oracle.Run(op, "null")
		if ae != nil || be != nil || a != b {
			t.Fatalf("%s: native %q (%v), oracle %q (%v)", op, a, ae, b, be)
		}
		if op == "test" && !strings.Contains(a, "\"integral\":2.0,\"negative\":-0.0") {
			t.Fatalf("float wire representation changed: %s", a)
		}
	}

	for _, body := range []string{
		"    state = raw\n    return json.encode(state)\n",
		"    state = json.decode(data)\n    return json.encode(state)\n",
		"    state = json.decode(raw)\n    return raw + data\n",
		"    state = json.decode(raw)\n    text = json.encode(state)\n    return json.encode(text)\n",
		"    state = json.decode(raw)\n    return json.encode(len(raw))\n",
		"    state = json.decode(raw)\n    if op == \"other\":\n        return data\n    return json.encode(state)\n",
		"    state = json.decode(raw)\n    def inner():\n        return json.encode(state)\n    return json.encode(inner())\n",
	} {
		bridge := "def invoke(raw, op, data):\n" + body
		custom, err := bind(b, b.Scout, bridge)
		if err != nil || custom.nativeAdapter {
			t.Fatal("adapter needs the wire interface", body, err)
		}
		if _, err := custom.Run("bot", "null"); err != nil {
			t.Fatal("wire adapter stopped working", body, err)
		}
	}
	alias := `
wire = json
def invoke(raw, op, data):
    state = wire.decode(raw)
    return wire.encode(state)
`
	custom, err := bind(b, b.Scout, alias)
	if err != nil || custom.nativeAdapter {
		t.Fatal("alias should retain its JSON codec", err)
	}
	if _, err := bind(b, b.Scout, alias+"fail('adapter init')\n"); err == nil {
		t.Fatal("accepted a failed module initialization")
	}
}

func TestRuntimeRejectsMalformedValues(t *testing.T) {
	selection, _ := packs.Compose("standard,cities-and-knights")
	table, err := OpenTable(selection, "standard", 2, 4, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	badKey, cyclicDict := starlark.NewDict(1), starlark.NewDict(1)
	_ = badKey.SetKey(starlark.MakeInt(1), starlark.None)
	_ = cyclicDict.SetKey(starlark.String("cycle"), cyclicDict)
	hugeKey := starlark.NewDict(1)
	_ = hugeKey.SetKey(starlark.String(strings.Repeat("x", MaxStateBytes*16)), starlark.None)
	cyclicList := starlark.NewList(nil)
	_ = cyclicList.Append(cyclicList)
	var nested starlark.Value = starlark.None
	for range 256 {
		nested = starlark.Tuple{nested}
	}
	long := starlark.String(strings.Repeat("x", MaxStateBytes))
	repeats := make(starlark.Tuple, 20)
	for i := range repeats {
		repeats[i] = long
	}
	for _, tc := range []struct {
		name, want string
		value      starlark.Value
	}{
		{"key", "key must be a string", badKey},
		{"dict-cycle", "cycle", cyclicDict},
		{"list-cycle", "cycle", cyclicList},
		{"tuple-depth", "too large", nested},
		{"string-aliases", "too large", repeats},
		{"huge-key", "too large", hugeKey},
		{"huge-list", "too large", starlark.NewList(make([]starlark.Value, MaxStateBytes*16))},
		{"bytes", "cannot encode bytes", starlark.Bytes("no")},
		{"float", "cannot encode float", starlark.Float(math.Inf(1))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, rng := table.session.CommittedState(), table.random
			table.session.runner = starlark.NewBuiltin("malformed", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
				if args[1] == starlark.String("bot") {
					return tc.value, nil
				}
				work := args[0].(nativeInput).Value.(*starlark.Dict)
				_ = work.SetKey(starlark.String("bad"), tc.value)
				return work, nil
			})
			if err := table.Step(0); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("transition accepted malformed result or failed incorrectly: %v", err)
			}
			if err := table.Scout(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("decision accepted malformed result or failed incorrectly: %v", err)
			}
			if table.session.CommittedState() != before || table.random != rng {
				t.Fatal("malformed result modified the table or RNG")
			}
		})
	}
}

func TestNativeRouteAwardProjection(t *testing.T) {
	state, err := decodeValue(`{"p":1,"bank":[[],[1],[1]],"opening":1,"menu":[["settle",0]]}`)
	if err != nil {
		t.Fatal(err)
	}
	state.Freeze()
	table := &Table{session: Session{nativeAdapter: true, native: state}}
	if err := table.readNative(); err != nil || table.View(0).Route != nil {
		t.Fatal("position without a route award exposed one", err)
	}
	table.session.runner = starlark.NewBuiltin("route", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		work := args[0].(nativeInput).Value.(*starlark.Dict)
		route, err := decodeValue("{\"holder\":2,\"lengths\":[0,3,6],\"minimum\":5,\"points\":2}")
		if err != nil {
			return nil, err
		}
		_ = work.SetKey(starlark.String("route"), route)
		return work, nil
	})
	if err := table.Step(0); err != nil {
		t.Fatal(err)
	}
	if got := table.View(0).Route; !reflect.DeepEqual(got, &RouteAward{Holder: 2, Lengths: []int{0, 3, 6}, Minimum: 5, Points: 2}) {
		t.Fatalf("incorrect public route: %+v", got)
	}
}

func TestSimulateScoutsUsesSharedTable(t *testing.T) {
	if _, err := SimulateScouts("standard", 1, 4, 0, [32]byte{}); err == nil {
		t.Fatal("accepted an invalid seat count")
	}
	if result, err := SimulateScouts("standard", 2, 4, 1, [32]byte{}); err != nil || result.Decisions != 1 {
		t.Fatal(result, err)
	}
}

func BenchmarkSharedRuntimeGames(b *testing.B) {
	for _, profile := range []struct {
		name, packs, mode string
		goal              int
	}{
		{"standard", "standard,cities-and-knights", "standard", 10},
		{"expansion", "standard,cities-and-knights", "expansion", 13},
		{"extensions", "standard,cities-and-knights,farm,storm-ports", "standard", 10},
	} {
		selection, err := packs.Compose(profile.packs)
		if err != nil {
			b.Fatal(err)
		}
		strategy := bot
		if profile.name == "extensions" {
			strategy = farmStrategy()
		}
		b.Run(profile.name+"/compile", func(b *testing.B) {
			for b.Loop() {
				if _, err := bind(selection, strategy, bridge); err != nil {
					b.Fatal(err)
				}
			}
		})
		for _, trading := range []string{"bank", "peer"} {
			for _, runtime := range []string{"native", "json"} {
				b.Run(profile.name+"/"+trading+"/"+runtime, func(b *testing.B) {
					session, err := bindAdapter(selection, strategy, bridge, runtime == "native")
					if err != nil {
						b.Fatal(err)
					}
					var result ScoutSimulation
					for b.Loop() {
						game, err := startTable(selection, profile.mode, 4, profile.goal, [32]byte{1}, *session, BothStartingCards)
						if err != nil {
							b.Fatal(err)
						}
						result, err = game.Simulate(3000, trading == "peer")
						if err != nil || result.Winner == 0 {
							b.Fatal(result, err)
						}
					}
					b.ReportMetric(float64(result.Decisions), "decisions/game")
				})
			}
		}
	}
}

func TestNativeTableRejectsMalformedTradeRecords(t *testing.T) {
	table := &Table{}
	for _, data := range []string{
		"null", "[1,2]", "[\"bank\",0]", "[\"bank\",0,1,1]", "[\"bank\",0,[],1]",
		"[\"accept\",0]", "[\"accept\",0,\"one\"]", "[\"accept\",0,1]",
	} {
		if err := table.record(position{}, data); err == nil {
			t.Fatalf("settled malformed market command %s", data)
		}
	}
	prior := position{Market: marketState{MarketView: MarketView{Offer: &Offer{}}}}
	if err := table.record(prior, "[\"accept\",0,1]"); err == nil || len(table.log) != 0 {
		t.Fatal("logged an unsettled peer offer")
	}
	selection, _ := packs.Compose("standard,cities-and-knights")
	game, err := OpenTable(selection, "standard", 2, 4, [32]byte{1})
	if err != nil {
		t.Fatal(err)
	}
	game.session.runner = starlark.NewBuiltin("malformed", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		return args[0].(nativeInput).Value, nil
	})
	before := game.session.CommittedState()
	if err := game.apply("market", "[\"accept\",0,2]"); err == nil || game.session.CommittedState() != before || len(game.log) != 0 {
		t.Fatal("failed settlement modified the table", err)
	}
}

func TestNativeCodecBoundaries(t *testing.T) {
	b := EmbeddedStandardBundle()
	const source = `
def invoke(raw, op, data):
    state = json.decode(raw)
    if op == "malformed":
        return json.encode()
    return json.encode({"hadState": state != None, "unicode": "\u00ff"})

initial = invoke("null", "start", "null")
`
	b.Bridge = source
	pin, err := b.Compile()
	if err != nil {
		t.Fatal(err)
	}
	game := pin.Open()
	text, err := game.Run("start", "null")
	if err != nil || !strings.Contains(text, "ÿ") || !strings.Contains(game.native.String(), "ÿ") {
		t.Fatalf("incorrect Unicode round trip %s %v", text, err)
	}
	if _, err := game.Run("malformed", "null"); err == nil || game.CommittedState() != text {
		t.Fatal("invalid codec call committed state", err)
	}
	normalized, err := copySnapshot(starlark.String("\xff"))
	if err != nil || normalized != starlark.String("\uFFFD") {
		t.Fatal("invalid UTF-8 was not normalized", normalized, err)
	}
	set := starlark.NewSet(1)
	if err := set.Insert(starlark.Bytes("no")); err != nil {
		t.Fatal(err)
	}
	if _, err := copySnapshot(set); err == nil {
		t.Fatal("accepted a non-JSON sequence element")
	}
	if _, err := encodeValue(thread(transitionSteps), set); err == nil {
		t.Fatal("JSON codec accepted a non-JSON sequence element")
	}
	game.runner = starlark.NewBuiltin("write", func(_ *starlark.Thread, _ *starlark.Builtin, _ starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		return brokenJSON{starlark.NewList(nil)}, nil
	})
	if _, err := game.Run("step", "0"); err == nil || game.CommittedState() != text {
		t.Fatal("failed wire serialization committed state", err)
	}
}

type brokenJSON struct{ *starlark.List }

func (brokenJSON) MarshalJSON() ([]byte, error) { return nil, fmt.Errorf("test serialization failure") }

func TestNativePositionRejectsInvalidReplySeat(t *testing.T) {
	state, err := decodeValue("{\"p\":1,\"bank\":[[],[1]],\"market\":{\"offer\":{\"replies\":{\"bad\":null}}}}")
	if err != nil {
		t.Fatal(err)
	}
	state.Freeze()
	table := &Table{session: Session{nativeAdapter: true, native: state}}
	if err := table.readNative(); err == nil {
		t.Fatal("expected invalid reply seat")
	}
	state, err = decodeValue("{\"p\":1,\"bank\":[[],[1]],\"score\":[0,\"bad\"]}")
	if err != nil {
		t.Fatal(err)
	}
	state.Freeze()
	table.session.native = state
	if err := table.readNative(); err == nil {
		t.Fatal("expected invalid score")
	}
}
