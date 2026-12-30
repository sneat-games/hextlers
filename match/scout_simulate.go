package match

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/sneat-games/hextlers/packs"
	sj "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Only the bundled headless runner uses this codec. The adapter text and the
// JSON interface used by live and retained sessions stay the same.
const nativeResult = "hextlers.native-result"

var scoutJSON = &starlarkstruct.Module{Name: "json", Members: starlark.StringDict{
	"decode": starlark.NewBuiltin("decode", func(t *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if state, ok := args[0].(*starlark.Dict); ok {
			return state, nil
		}
		return starlark.Call(t, sj.Module.Members["decode"], args, kwargs)
	}),
	"encode": starlark.NewBuiltin("encode", func(t *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if t.Local(nativeResult) != nil {
			return args[0], nil
		}
		return starlark.Call(t, sj.Module.Members["encode"], args, kwargs)
	}),
}}

// cloneScoutState detaches the working state for an atomic transition. Like
// the normal JSON round trip, it breaks aliases, sorts object keys, and turns
// tuples into lists. The compiled bundled rules produce only JSON values.
func cloneScoutState(value starlark.Value) starlark.Value {
	switch v := value.(type) {
	case *starlark.Dict:
		items := v.Items()
		slices.SortFunc(items, func(a, b starlark.Tuple) int {
			return cmp.Compare(a[0].(starlark.String), b[0].(starlark.String))
		})
		copy := starlark.NewDict(len(items))
		for _, item := range items {
			_ = copy.SetKey(item[0], cloneScoutState(item[1]))
		}
		return copy
	case *starlark.List:
		items := make([]starlark.Value, v.Len())
		for i := range items {
			items[i] = cloneScoutState(v.Index(i))
		}
		return starlark.NewList(items)
	case starlark.Tuple:
		items := make([]starlark.Value, v.Len())
		for i, item := range v {
			items[i] = cloneScoutState(item)
		}
		return starlark.NewList(items)
	default:
		return value
	}
}

func (t *Table) applyNative(op, data string) error {
	if len(data) > 128 {
		return fmt.Errorf("oversize argument")
	}
	worker := thread(transitionSteps)
	worker.SetLocal(nativeResult, true)
	state, err := starlark.Call(worker, t.session.runner, starlark.Tuple{cloneScoutState(t.native), starlark.String(op), starlark.String(data)}, nil)
	if err != nil {
		return err
	}
	// Treat the result like a JSON commit before either Scout or the next
	// rule transition sees it. The decision path only reads this frozen value.
	t.native = cloneScoutState(state).(*starlark.Dict)
	t.native.Freeze()
	t.readNative()
	return nil
}

func scoutField(dict *starlark.Dict, name string) starlark.Value {
	value, _, _ := dict.Get(starlark.String(name))
	return value
}

func scoutNumber(dict *starlark.Dict, key string) int {
	var value int
	_ = starlark.AsInt(scoutField(dict, key), &value)
	return value
}

func scoutIntList(value starlark.Value) []int {
	items, _ := value.(*starlark.List)
	if items == nil {
		return nil
	}
	values := make([]int, items.Len())
	for i := range values {
		_ = starlark.AsInt(items.Index(i), &values[i])
	}
	return values
}

// readNative extracts only fields needed by the table scheduler and its
// trade log. The full game position stays in the bundled runner.
func (t *Table) readNative() {
	s := t.native
	p := &t.pos
	p.P, p.Won, p.Opening, p.Turn = scoutNumber(s, "p"), scoutNumber(s, "won"), scoutNumber(s, "opening"), scoutNumber(s, "turn")
	p.Score, p.ProgressRandom = scoutIntList(scoutField(s, "score")), scoutIntList(scoutField(s, "progressRandom"))
	p.Menu = make([]json.RawMessage, scoutField(s, "menu").(*starlark.List).Len())
	p.Market.Offer = nil
	market := scoutField(s, "market").(*starlark.Dict)
	if offer, ok := scoutField(market, "offer").(*starlark.Dict); ok {
		replies := make(map[int][][]int)
		for _, answer := range scoutField(offer, "replies").(*starlark.Dict).Items() {
			seat, _ := strconv.Atoi(string(answer[0].(starlark.String)))
			replies[seat] = nil
			if terms, ok := answer[1].(*starlark.List); ok {
				replies[seat] = [][]int{scoutIntList(terms.Index(0)), scoutIntList(terms.Index(1))}
			}
		}
		p.Market.Offer = &Offer{Peers: scoutIntList(scoutField(offer, "peers")), Replies: replies}
	}
}

// ScoutSimulation reports an untimed game with the bundled rules and Scout in
// every seat. A zero winner means the decision limit was reached.
type ScoutSimulation struct {
	Winner, Decisions, PeerOffers int
	Score                         []int
}

func SimulateScouts(mode string, seats, goal, limit int, seed [32]byte) (ScoutSimulation, error) {
	selection, _ := packs.Compose("standard,cities-and-knights")
	return simulateScouts(selection, mode, seats, goal, limit, seed)
}

func simulateScouts(selection packs.Selection, mode string, seats, goal, limit int, seed [32]byte) (ScoutSimulation, error) {
	g, err := openTable(selection, mode, seats, goal, seed, true)
	if err != nil {
		return ScoutSimulation{}, err
	}
	return runScoutGame(g, limit)
}

func runScoutGame(g *Table, limit int) (ScoutSimulation, error) {
	var result ScoutSimulation
	for result.Decisions < limit && g.pos.Won == 0 {
		seat := g.Awaiting(1)
		if seat == 0 {
			seat = g.pos.P
		}
		if err := g.ScoutTrade(seat); err != nil {
			return ScoutSimulation{}, fmt.Errorf("decision %d: %w", result.Decisions+1, err)
		}
		if offer := g.pos.Market.Offer; offer != nil && len(offer.Replies) == 0 {
			result.PeerOffers++
		}
		result.Decisions++
	}
	result.Score, result.Winner = g.pos.Score, g.pos.Won
	return result, nil
}
