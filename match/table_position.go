package match

import (
	"encoding/json"
	"fmt"
	"strconv"

	"go.starlark.net/starlark"
)

// Project the typed table without a JSON round trip. Arbitrary menu and site
// entries stay native until a caller asks for a full view.
func (t *Table) readNative() error {
	r := positionReader{}
	state := r.dict(t.session.native)
	market := r.dict(field(state, "market"))
	clock := r.dict(field(state, "clock"))
	var p position
	p.Mode = r.string(field(state, "mode"))
	p.P, p.Won, p.Goal = r.int(field(state, "p")), r.int(field(state, "won")), r.int(field(state, "goal"))
	p.Opening, p.Turn = r.int(field(state, "opening")), r.int(field(state, "turn"))
	p.Robber = r.int(field(state, "robber"))
	p.Before, p.RobberOnline = r.bool(field(state, "before")), r.bool(field(state, "robberOnline"))
	p.Merchant, p.MerchantSeat = r.int(field(state, "merchant")), r.int(field(state, "merchantSeat"))
	p.Barbarians = r.int(field(state, "barbarians"))
	p.ProgressPlayed = r.string(field(state, "progressPlayed"))
	p.Revealed = readList(&r, field(state, "revealed"), r.strings)
	p.Awards = r.ints(field(state, "awards"))
	p.Score, p.Dice, p.Stock = r.ints(field(state, "score")), r.ints(field(state, "dice")), r.ints(field(state, "stock"))
	p.Cards, p.Farms = r.ints(field(state, "cards")), r.ints(field(state, "farms"))
	p.Walls, p.Guilds = r.ints(field(state, "walls")), r.ints(field(state, "guilds"))
	p.Terrain, p.Coords, p.Tiles = r.rows(field(state, "terrain")), r.rows(field(state, "coords")), r.rows(field(state, "tiles"))
	p.Edges, p.Roads, p.Levels = r.rows(field(state, "edges")), r.rows(field(state, "roads")), r.rows(field(state, "levels"))
	p.Classic, p.BonusCards = r.bool(field(state, "classic")), r.bool(field(state, "bonusCards"))
	p.LostCities, p.Shortage = r.ints(field(state, "lostCities")), r.ints(field(state, "shortage"))
	p.Metropolises = r.ints(field(state, "metropolises"))
	p.First = r.int(field(state, "first"))
	p.StartingCards = StartingCards(r.string(field(state, "startingCards")))
	if route := r.dict(field(state, "route")); route != nil {
		p.Route = &RouteAward{
			Holder: r.int(field(route, "holder")), Lengths: r.ints(field(route, "lengths")),
			Minimum: r.int(field(route, "minimum")), Points: r.int(field(route, "points")),
		}
	}
	p.Clock.Pre, p.Clock.Turn, p.Clock.Bonus = r.int(field(clock, "pre")), r.int(field(clock, "turn")), r.int(field(clock, "bonus"))

	p.Die, p.Discard = r.int(field(state, "die")), r.int(field(state, "discard"))
	p.ProgressPhase = r.string(field(state, "progressPhase"))
	p.ProgressRandom = r.ints(field(state, "progressRandom"))
	p.nativeMenu, p.nativeSites = r.list(field(state, "menu")), r.list(field(state, "sites"))
	p.Bank, p.Goods = r.rows(field(state, "bank")), r.rows(field(state, "goods"))
	p.Progress.Hands = readList(&r, field(r.dict(field(state, "progress")), "hands"), r.strings)
	development := r.dict(field(state, "development"))
	p.Development.Hands = readList(&r, field(development, "hands"), r.strings)
	p.Development.Army, p.Development.Leader = r.ints(field(development, "army")), r.int(field(development, "leader"))
	p.RuleEvents = readList(&r, field(state, "ruleEvents"), r.note)
	p.RuleStats = readDict(&r, field(state, "ruleStats"), r.counts)

	p.Market.Rev = r.int(field(market, "rev"))
	p.Market.Sent = r.int(field(market, "sent"))
	p.Market.Ports = r.rows(field(market, "ports"))
	p.Market.Kinds, p.Market.Rates, p.Market.Used = r.ints(field(market, "kinds")), r.ints(field(market, "rates")), r.ints(field(market, "used"))
	p.Market.Supply, p.Market.Proposed = r.ints(field(market, "supply")), r.ints(field(market, "proposed"))
	p.Market.Closed = readList(&r, field(market, "closed"), r.strings)
	if offer := r.dict(field(market, "offer")); offer != nil {
		p.Market.Offer = &Offer{
			Give: r.ints(field(offer, "give")), Take: r.ints(field(offer, "take")),
			Peers: r.ints(field(offer, "peers")), Flex: r.ints(field(offer, "flex")),
			Proposed: r.bool(field(offer, "proposed")),
		}
		if replies := r.dict(field(offer, "replies")); replies != nil {
			p.Market.Offer.Replies = make(map[int][][]int, replies.Len())
			for key, value := range replies.Entries() {
				seat, err := strconv.Atoi(string(key.(starlark.String)))
				if err != nil {
					return fmt.Errorf("invalid match position: bad reply seat")
				}
				p.Market.Offer.Replies[seat] = r.rows(value)
			}
		}
	}
	if r.err != nil {
		return r.err
	}
	return t.setPosition(p)
}

type positionReader struct{ err error }

func (r *positionReader) invalid(value starlark.Value, want string) {
	if r.err == nil && value != nil && value != starlark.None {
		r.err = fmt.Errorf("invalid match position: got %s, want %s", value.Type(), want)
	}
}

func field(dict *starlark.Dict, name string) starlark.Value {
	if dict == nil {
		return nil
	}
	value, _, _ := dict.Get(starlark.String(name))
	return value
}

func (r *positionReader) dict(value starlark.Value) *starlark.Dict {
	out, ok := value.(*starlark.Dict)
	if !ok {
		r.invalid(value, "object")
	}
	return out
}

func (r *positionReader) list(value starlark.Value) *starlark.List {
	out, ok := value.(*starlark.List)
	if !ok {
		r.invalid(value, "list")
	}
	return out
}

func (r *positionReader) int(value starlark.Value) int {
	if integer, ok := value.(starlark.Int); ok {
		if n, exact := integer.Int64(); exact && int64(int(n)) == n {
			return int(n)
		}
	}
	r.invalid(value, "integer")
	return 0
}

func (r *positionReader) bool(value starlark.Value) bool {
	out, ok := value.(starlark.Bool)
	if !ok {
		r.invalid(value, "boolean")
	}
	return bool(out)
}

func (r *positionReader) string(value starlark.Value) string {
	out, ok := value.(starlark.String)
	if !ok {
		r.invalid(value, "string")
	}
	return string(out)
}

func readList[T any](r *positionReader, value starlark.Value, read func(starlark.Value) T) []T {
	list := r.list(value)
	if list == nil {
		return nil
	}
	out := make([]T, list.Len())
	for i := range out {
		out[i] = read(list.Index(i))
	}
	return out
}

func readDict[T any](r *positionReader, value starlark.Value, read func(starlark.Value) T) map[string]T {
	dict := r.dict(value)
	if dict == nil {
		return nil
	}
	out := make(map[string]T, dict.Len())
	for key, item := range dict.Entries() {
		out[string(key.(starlark.String))] = read(item)
	}
	return out
}

func (r *positionReader) ints(value starlark.Value) []int {
	return readList(r, value, r.int)
}

func (r *positionReader) rows(value starlark.Value) [][]int {
	list := r.list(value)
	if list == nil {
		return nil
	}
	// The board has many small rows. Store their elements together to keep
	// each transition from allocating a separate backing slice per row.
	size := 0
	for i := range list.Len() {
		if row := r.list(list.Index(i)); row != nil {
			size += row.Len()
		}
	}
	data := make([]int, size)
	rows := make([][]int, list.Len())
	for i := range rows {
		if row, ok := list.Index(i).(*starlark.List); ok {
			n := row.Len()
			for j := range n {
				data[j] = r.int(row.Index(j))
			}
			rows[i], data = data[:n:n], data[n:]
		}
	}
	return rows
}

func (r *positionReader) strings(value starlark.Value) []string {
	return readList(r, value, r.string)
}

func (r *positionReader) note(value starlark.Value) ruleNote {
	note := r.dict(value)
	return ruleNote{
		Rule: r.string(field(note, "rule")), Moment: r.string(field(note, "moment")),
		Turn: r.int(field(note, "turn")), Seat: r.int(field(note, "seat")),
	}
}

func (r *positionReader) counts(value starlark.Value) map[string]ruleCount {
	return readDict(r, value, r.count)
}

func (r *positionReader) count(value starlark.Value) ruleCount {
	count := r.dict(value)
	return ruleCount{Turns: r.ints(field(count, "turns")), Held: r.ints(field(count, "held"))}
}

func rawList(list *starlark.List) []json.RawMessage {
	values := make([]json.RawMessage, list.Len())
	worker := thread(transitionSteps)
	for i := range values {
		// Canonical commits contain only JSON values.
		value, _ := encodeValue(worker, list.Index(i))
		values[i] = json.RawMessage(value)
	}
	return values
}
