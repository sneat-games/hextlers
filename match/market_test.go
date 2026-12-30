package match

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

type basket [9]int

type tradeBoard struct {
	snapshot
	Market struct {
		Rev, Sent int
		Kinds     []int
		Rates     basket
		Used      []int
		Offer     map[string]any
	}
}

func table(t *testing.T, s *Session) tradeBoard {
	t.Helper()
	var b tradeBoard
	if err := json.Unmarshal([]byte(s.state), &b); err != nil {
		t.Fatal(err)
	}
	return b
}

// Alter only the test's private snapshot, never the public runner API.
func marketFixture(t *testing.T, s *Session, patch map[string]any) {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(s.CommittedState()), &data); err != nil {
		t.Fatal(err)
	}
	for k, v := range patch {
		data[k] = v
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	s.state = starlark.String(raw)
}

// Trading cases isolate the market from tile payouts. A seven now
// starts mandatory discards, so use a non-producing eight instead.
func marketRoll(t *testing.T, s *Session, city bool) snapshot {
	t.Helper()
	if city {
		return marketRollEight(t, s, "[2,6,6]")
	}
	return marketRollEight(t, s, "[2,6]")
}

func marketRollEight(t *testing.T, s *Session, dice string) snapshot {
	t.Helper()
	terrain := table(t, s).Terrain
	for _, tile := range terrain {
		if tile[1] == 8 {
			tile[1] = 9
		}
	}
	marketFixture(t, s, map[string]any{"terrain": terrain})
	return run(t, s, "roll", dice)
}

func (b tradeBoard) cmd(kind string, terms ...any) string {
	raw, err := json.Marshal(append([]any{kind, b.Market.Rev}, terms...))
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func exchange(t *testing.T, s *Session, cmd string) tradeBoard {
	t.Helper()
	prev := table(t, s)
	run(t, s, "market", cmd)
	next := table(t, s)
	if next.Market.Rev != prev.Market.Rev+1 || next.P != prev.P || next.Die != prev.Die || next.Turn != prev.Turn {
		t.Fatal("wrong market epoch or turn", cmd)
	}
	bad(t, s, "market", cmd) // every command, including an invitation, is single-use
	return next
}

func decide(t *testing.T, s *Session, seat int) string {
	t.Helper()
	before := s.state
	answer, err := s.Run("decide", fmt.Sprintf("[2,2,2,%d]", seat))
	if err != nil || s.state != before {
		t.Fatal("Scout decision changed state or failed", err)
	}
	return answer
}

// Seat one chooses its two homes, with seats two and three inland.
func marketPlacement(t *testing.T, s *Session, mode, combat string, first, second int) {
	t.Helper()
	x := run(t, s, "start", fmt.Sprintf(`["%s","%s",3,"place"]`, mode, combat))
	bad(t, s, "market", table(t, s).cmd("offer", basket{1}, basket{0, 1}, []int{2}))
	for _, v := range []int{first, 13, 40, 12, 41, second} {
		idx := slices.IndexFunc(x.Menu, func(m []any) bool { return m[1] == float64(v) })
		if idx < 0 {
			t.Fatal("placement fixture", first, second, v)
		}
		x = run(t, s, "step", strconv.Itoa(idx))
		x = run(t, s, "step", "0")
	}
	bad(t, s, "decide", "[2,2,2,1]")
}

// specscore:verifies feature/trading#ac:ports
// specscore:verifies feature/trading#ac:payments
func TestBankPortRates(t *testing.T) {
	for _, tc := range []struct {
		first, second int
		rates         basket
	}{
		{22, 31, basket{4, 4, 4, 0, 4, 4}},
		{6, 31, basket{2, 4, 4, 0, 4, 4}},
		{10, 37, basket{2, 3, 3, 0, 3, 3}},
		{32, 31, basket{3, 3, 3, 0, 3, 3}},
		{37, 43, basket{3, 2, 3, 0, 3, 3}},
		{15, 50, basket{4, 4, 4, 0, 2, 2}},
		{49, 31, basket{4, 4, 2, 0, 4, 4}},
		{0, 31, basket{3, 3, 3, 0, 3, 3}},
	} {
		s, err := New(false)
		if err != nil {
			t.Fatal(err)
		}
		marketPlacement(t, s, "standard", "off", tc.first, tc.second)
		marketFixture(t, s, map[string]any{"bank": [][]int{{}, {8, 8, 8, 0, 8, 8}, {1, 1, 1, 0, 1, 1}, {1, 1, 1, 0, 1, 1}}})
		marketRoll(t, s, false)
		b := table(t, s)
		if find(b.snapshot, "trade") >= 0 || b.Market.Rates != tc.rates || !slices.Equal(b.Market.Kinds, []int{0, 2, 1, 4, 5}) {
			t.Fatal(tc, b.Market.Rates, b.Market.Kinds)
		}
		wood, stone := tc.rates[0], tc.rates[1]
		for _, wrong := range []basket{{wood - 1}, {wood + 1}, {1, 1}, {0, 0, 1}, {-1}, {100}} {
			bad(t, s, "market", b.cmd("bank", wrong, basket{0, 1}))
		}
		for _, wrong := range []basket{{}, {1}, {0, 2}, {3: 1}, {6: 1}, {7: 1}, {8: 1}} {
			bad(t, s, "market", b.cmd("bank", basket{wood}, wrong))
		}
		next := exchange(t, s, b.cmd("bank", basket{wood}, basket{0, 1}))
		if !slices.Equal(next.Bank[1], []int{10 - wood, 10, 8, 0, 8, 8}) {
			t.Fatal(tc, next.Bank)
		}
		next = exchange(t, s, next.cmd("bank", basket{0, stone}, basket{1}))
		if !slices.Equal(next.Bank[1], []int{11 - wood, 10 - stone, 8, 0, 8, 8}) || !reflect.DeepEqual(next.Bank[2:], b.Bank[2:]) {
			t.Fatal("payment direction", tc, next.Bank)
		}
		for _, i := range []int{2, 4, 5} {
			var payment basket
			payment[i] = tc.rates[i]
			want := slices.Clone(next.Bank[1])
			want[i] -= payment[i]
			want[0]++
			next = exchange(t, s, next.cmd("bank", payment, basket{1}))
			if !slices.Equal(next.Bank[1], want) {
				t.Fatal("brick, grain or wool payment", tc, i, next.Bank)
			}
		}
	}
}

// specscore:verifies feature/trading#ac:ports
func TestMarketAfterSiege(t *testing.T) {
	s := world(t)
	x := opening(t, s, 2, "standard", false)
	for i := range x.Sites {
		x.Sites[i] = []any{0, 0, []any{}}
	}
	x.Sites[6], x.Sites[22] = []any{1, 1, []any{}}, []any{1, 1, []any{}}
	x.Sites[10], x.Sites[31] = []any{2, 0, [][]int{{1, 2}}}, []any{2, 1, []any{}}
	marketFixture(t, s, map[string]any{"sites": x.Sites, "score": []int{0, 2, 1}, "serial": 1,
		"stock": []int{0, 11, 12}, "roads": [][]int{{6, 10, 1}}})
	first := marketRoll(t, s, false)
	if table(t, s).Market.Rates[0] != 2 {
		t.Fatal("missing initial wood port")
	}
	move(t, s, first, "wait")
	b := table(t, s)
	if b.Market.Rates[0] != 4 {
		t.Fatal("knight granted a port")
	}
	after := move(t, s, marketRoll(t, s, false), "attack")
	move(t, s, after, "wait")
	marketRoll(t, s, false)
	b = table(t, s)
	if b.Market.Rates[0] != 4 || b.Bank[1][0] < 4 {
		t.Fatal("lost wood port", b.Market, b.Bank)
	}
	bad(t, s, "market", b.cmd("bank", basket{2}, basket{0, 1}))
	exchange(t, s, b.cmd("bank", basket{4}, basket{0, 1}))
}

// specscore:verifies feature/trading#ac:payments
// specscore:verifies feature/trading#ac:negotiation
func TestMarketBaskets(t *testing.T) {
	s := world(t)
	opening(t, s, 4, "expansion", false)
	marketFixture(t, s, map[string]any{
		"bank":  [][]int{{}, {2, 2, 0, 0, 2, 1}, {0, 0, 4, 0, 1, 2}, {0, 0, 5, 0, 0, 0}, {0, 0, 1, 0, 0, 0}},
		"goods": [][]int{{}, {1, 2, 0}, {0, 0, 1}, {0, 0, 0}, {0, 0, 0}},
	})
	marketRoll(t, s, true)
	b := table(t, s)
	give, take := basket{2, 1}, basket{0, 0, 4}
	// A regular resource can buy a commodity in the expansion. An action
	// card is never part of either nine-kind basket.
	bank := *s
	bought := exchange(t, &bank, b.cmd("bank", basket{4}, basket{8: 1}))
	if !slices.Equal(bought.Bank[1], []int{0, 3, 0, 0, 2, 1}) || !slices.Equal(bought.Goods[1], []int{1, 2, 1}) {
		t.Fatal("wrong commodity purchase", bought.Bank, bought.Goods)
	}
	bad(t, s, "market", b.cmd("bank", basket{4}, [10]int{9: 1}))
	bad(t, s, "market", b.cmd("bank", [7]int{4}, basket{8: 1}))
	bad(t, s, "market", b.cmd("bank", basket{4}, [7]int{6: 1}))
	bad(t, s, "market", b.cmd("bank", basket{4}, [8]int{7: 1}))
	bad(t, s, "market", b.cmd("offer", [7]int{2, 1}, [7]int{2: 4}, []int{2}))
	bad(t, s, "market", b.cmd("offer", give, basket{1, 0, 4}, []int{2}))
	bad(t, s, "market", b.cmd("offer", basket{5}, take, []int{2}))
	for _, peers := range [][]int{{}, {0}, {1}, {2, 2}, {5}} {
		bad(t, s, "market", b.cmd("offer", give, take, peers))
	}
	invite := b.cmd("offer", give, take, []int{2, 3})
	pending := exchange(t, s, invite)
	bad(t, s, "market", pending.cmd("reply", 2, [7]int{2, 1}, [7]int{2: 4}))
	bad(t, s, "market", pending.cmd("reply", 4, give, take))
	bad(t, s, "market", pending.cmd("accept", 2))
	bad(t, s, "market", pending.cmd("bank", basket{4}, basket{0, 1}))
	pending = exchange(t, s, pending.cmd("reply", 2, give, take))
	bad(t, s, "market", pending.cmd("reply", 2, give, take))
	old := pending.cmd("accept", 2)
	// A confirmed willingness to trade cannot outlive a withdrawal or
	// reserve either hand. Settlement must independently recheck both.
	withdrawn := *s
	cancelled := exchange(t, &withdrawn, pending.cmd("cancel"))
	bad(t, &withdrawn, "market", old)
	bad(t, &withdrawn, "market", cancelled.cmd("accept", 2))
	for _, seat := range []int{1, 2} {
		short := *s
		wallets := slices.Clone(pending.Bank)
		wallets[seat] = []int{0, 0, 0, 0, 0, 0}
		marketFixture(t, &short, map[string]any{"bank": wallets})
		bad(t, &short, "market", old)
	}
	pending = exchange(t, s, pending.cmd("reply", 3, basket{1}, basket{0, 0, 1}))
	bad(t, s, "market", old)
	if !reflect.DeepEqual(b.Bank, pending.Bank) {
		t.Fatal("spent before final choice")
	}
	settled := exchange(t, s, pending.cmd("accept", 2))
	if settled.Market.Offer != nil || !slices.Equal(settled.Market.Used, []int{2}) ||
		!reflect.DeepEqual(settled.Bank, [][]int{{}, {2, 2, 4, 0, 2, 1}, {2, 1, 0, 0, 1, 2}, {0, 0, 5, 0, 0, 0}, {0, 0, 1, 0, 0, 0}}) ||
		!reflect.DeepEqual(settled.Goods, b.Goods) {
		t.Fatal("nonconserving exchange", settled.Bank, settled.Goods)
	}
	bad(t, s, "market", settled.cmd("accept", 3))
	bad(t, s, "market", settled.cmd("offer", take, give, []int{2}))
	// A published request need not be affordable to a recipient. Only their
	// chosen response is checked and the actor confirms the counter itself.
	pending = exchange(t, s, settled.cmd("offer", give, take, []int{4}))
	bad(t, s, "market", pending.cmd("reply", 4, give, take))
	pending = exchange(t, s, pending.cmd("reply", 4, basket{6: 1, 7: 2}, basket{0, 0, 1}))
	settled = exchange(t, s, pending.cmd("accept", 4))
	if !reflect.DeepEqual(settled.Goods, [][]int{{}, {0, 0, 0}, {0, 0, 1}, {0, 0, 0}, {1, 2, 0}}) ||
		!reflect.DeepEqual(settled.Bank, [][]int{{}, {2, 2, 5, 0, 2, 1}, {2, 1, 0, 0, 1, 2}, {0, 0, 5, 0, 0, 0}, {0, 0, 0, 0, 0, 0}}) {
		t.Fatal("counter not binding", settled.Bank, settled.Goods)
	}
	pending = exchange(t, s, settled.cmd("offer", give, take, []int{3}))
	pending = exchange(t, s, pending.cmd("reply", 3, give, take))
	pending = exchange(t, s, pending.cmd("pass", 3))
	bad(t, s, "market", pending.cmd("accept", 3))
	pending = exchange(t, s, pending.cmd("cancel"))
	bad(t, s, "market", pending.cmd("offer", give, take, []int{3}))
	move(t, s, pending.snapshot, "wait")
	marketRoll(t, s, true)
	rotated := table(t, s)
	if rotated.P != 2 || rotated.Market.Sent != 0 || len(rotated.Market.Used) != 0 {
		t.Fatal("limits not reset", rotated.Market)
	}
	pending = exchange(t, s, rotated.cmd("offer", give, take, []int{1}))
	pending = exchange(t, s, pending.cmd("reply", 1, give, take))
	move(t, s, pending.snapshot, "wait")
	if table(t, s).Market.Offer != nil {
		t.Fatal("offer survived turn end")
	}
	bad(t, s, "market", pending.cmd("accept", 1))
}

// specscore:verifies feature/trading#ac:payments
// specscore:verifies feature/trading#ac:ports
// specscore:verifies feature/trading#ac:negotiation
func TestMarketAllKinds(t *testing.T) {
	s := world(t)
	marketPlacement(t, s, "expansion", "on", 0, 31)
	marketFixture(t, s, map[string]any{
		"bank":  [][]int{{}, {6, 7, 8, 8, 8, 8}, {5, 5, 5, 5, 5, 5}, {0, 0, 0, 0, 0, 0}},
		"goods": [][]int{{}, {8, 8, 8}, {5, 5, 5}, {0, 0, 0}},
	})
	marketRoll(t, s, true)
	b := table(t, s)
	rates := basket{4, 4, 4, 2, 4, 4, 4, 4, 4}
	if b.Market.Rates != rates {
		t.Fatal("expected Iron World port", b.Market)
	}
	// Pay with every resource and commodity in turn, receiving the next kind.
	for i, rate := range rates {
		var give, take basket
		give[i] = rate
		take[(i+1)%len(rates)] = 1
		b = exchange(t, s, b.cmd("bank", give, take))
	}
	if !slices.Equal(b.Bank[1], []int{5, 5, 5, 7, 5, 5}) || !slices.Equal(b.Goods[1], []int{5, 5, 5}) {
		t.Fatal("bank charged the wrong kind", b.Bank, b.Goods)
	}
	// One disjoint offer exercises all nine slots across the resource boundary.
	give, take := basket{1, 0, 1, 0, 2, 0, 1, 0, 1}, basket{0, 2, 0, 1, 0, 1, 0, 2, 0}
	b = exchange(t, s, b.cmd("offer", give, take, []int{2}))
	reply := decide(t, s, 2)
	if reply != b.cmd("reply", 2, give, take) {
		t.Fatal("Scout did not accept a funded mixed offer", reply)
	}
	b = exchange(t, s, reply)
	b = exchange(t, s, b.cmd("accept", 2))
	if !slices.Equal(b.Bank[1], []int{4, 7, 4, 8, 3, 6}) || !slices.Equal(b.Goods[1], []int{4, 7, 4}) ||
		!slices.Equal(b.Bank[2], []int{6, 3, 6, 4, 7, 4}) || !slices.Equal(b.Goods[2], []int{6, 3, 6}) {
		t.Fatal("wrong mixed transfer", b.Bank, b.Goods)
	}
}

// specscore:verifies feature/trading#ac:negotiation
func TestRetainedMarketScout(t *testing.T) {
	pin, err := PreBasketStandardBundle().Compile()
	if err != nil {
		t.Fatal(err)
	}
	session := pin.Open()
	s := &session
	run(t, s, "start", `["standard","off",3,"place"]`)
	for range 12 {
		run(t, s, "step", "0")
	}
	marketFixture(t, s, map[string]any{"bank": [][]int{{}, {3, 0, 0, 0, 0, 0}, {1, 1, 0, 0, 0, 0}, {0, 2, 0, 0, 0, 0}}})
	marketRoll(t, s, false)
	b := table(t, s)
	for _, arg := range []string{"[]", "[1,2,3]", "[3,3,3,0]", "[true,2,3,1]", "[2,2,2,true]", "[2,2,2,4]", "[2,2,2,2]"} {
		bad(t, s, "decide", arg)
	}
	play := func(seat int, want string) {
		t.Helper()
		got := decide(t, s, seat)
		if got != want {
			t.Fatalf("seat %d decision %s, want %s", seat, got, want)
		}
		b = exchange(t, s, got)
	}
	wood, stone := basket{1}, basket{0, 1}
	// Scout accepts a generous basket in either role. Exercise the two
	// strict boundaries separately so replacing >= with == is detectable.
	saved := s.state
	b = exchange(t, s, b.cmd("offer", basket{2}, stone, []int{3}))
	play(3, b.cmd("reply", 3, basket{2}, stone))
	b = exchange(t, s, b.cmd("accept", 3))
	if !slices.Equal(b.Bank[1], []int{3, 2, 0, 0, 0, 0}) || !slices.Equal(b.Bank[3], []int{2, 1, 0, 0, 0, 0}) {
		t.Fatal("generous offer settled at wrong quantity", b.Bank)
	}
	s.state = saved
	b = table(t, s)
	play(1, b.cmd("offer", wood, stone, []int{2, 3}))
	play(2, b.cmd("pass", 2))
	b = exchange(t, s, b.cmd("reply", 3, wood, basket{0, 2}))
	play(1, b.cmd("accept", 3))
	if !slices.Equal(b.Bank[1], []int{4, 3, 0, 0, 0, 0}) || !slices.Equal(b.Bank[3], []int{1, 0, 0, 0, 0, 0}) {
		t.Fatal("generous counter settled at wrong quantity", b.Bank)
	}
	s.state = saved
	b = table(t, s)
	play(1, b.cmd("offer", wood, stone, []int{2, 3}))
	play(2, b.cmd("pass", 2))
	bad(t, s, "decide", "[2,2,2,2]")
	bad(t, s, "decide", "[2,2,2,1]")
	play(3, b.cmd("reply", 3, wood, stone))
	play(1, b.cmd("accept", 3))
	if !reflect.DeepEqual(b.Bank, [][]int{{}, {4, 2, 0, 0, 0, 0}, {1, 1, 0, 0, 0, 0}, {1, 1, 0, 0, 0, 0}}) {
		t.Fatal("wrong Scout transfer", b.Bank)
	}
	chosen, err := strconv.Atoi(decide(t, s, 1))
	if err != nil || chosen < 0 || chosen >= len(b.Menu) {
		t.Fatal("expected ordinary menu choice", chosen, err)
	}
}

const scoutProjectionProbe = `
def observe(board):
    observed = dict(board)
    measure = observed.pop("routeLength", None)
    if measure != None:
        observed["routeMeasured"] = measure(board["roads"], board["sites"], board["player"])
    return observed

def choose(menu, level, risk, aggression, pending=False, board=None):
    return 0 if board == None else observe(board)
def trade(view, *args):
    return dict(view, board=observe(view["board"]))
`

func marketProjectionSession(t *testing.T, ids string) *Session {
	t.Helper()
	sel, err := packs.Compose(ids)
	if err != nil {
		t.Fatal(err)
	}
	s, err := bind(sel, scoutProjectionProbe, bridge)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// specscore:verifies feature/trading#ac:negotiation
func TestMarketProjection(t *testing.T) {
	// Observe the actual dictionary crossing the adapter boundary. A change in
	// a different invitee's reply cannot alter what this responder receives.
	s := marketProjectionSession(t, "standard,cities-and-knights,conquestor,farm,iron-world")
	x := opening(t, s, 4, "expansion", false)
	for i, site := range x.Sites {
		if site[0] == float64(2) && site[1] == float64(2) {
			x.Walls[i] = 2
			break
		}
	}
	const robber = 0
	marketFixture(t, s, map[string]any{
		"bank":   [][]int{{}, {3, 2, 1, 1, 2, 3}, {1, 3, 2, 1, 4, 5}, {1, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0}},
		"goods":  [][]int{{}, {0, 0, 0}, {1, 2, 3}, {0, 0, 4}, {0, 0, 0}},
		"walls":  x.Walls,
		"robber": robber,
	})
	marketRoll(t, s, true)
	b := table(t, s)
	wood, cloth := basket{1}, basket{8: 1}
	b = exchange(t, s, b.cmd("offer", wood, cloth, []int{2, 3}))
	bad(t, s, "decide", "[2,2,2,4]")
	fork := *s
	// Change the third player's private hand without changing its market-card
	// total. Pass and acceptance must also look identical to seat two.
	marketFixture(t, &fork, map[string]any{
		"bank":  [][]int{{}, b.Bank[1], b.Bank[2], {0, 0, 1, 0, 0, 0}, b.Bank[4]},
		"goods": [][]int{{}, b.Goods[1], b.Goods[2], {0, 4, 0}, b.Goods[4]},
	})
	exchange(t, &fork, b.cmd("pass", 3))
	b = exchange(t, s, b.cmd("reply", 3, wood, cloth))
	marketFixture(t, s, map[string]any{"progress": map[string]any{"hands": [][]string{{}, {"patent"}, nil, {"sage"}}}})
	marketFixture(t, &fork, map[string]any{"progress": map[string]any{"hands": [][]string{{}, {"sage", "spy"}, nil, {"spy"}}}})
	responder := decide(t, s, 2)
	if responder != decide(t, &fork, 2) {
		t.Fatal("another seat's hidden hand or response leaked to the responder")
	}
	type scoutFacts struct {
		Mine, Totals, Scores, Limits []int
		Goal                         int
		Cost                         map[string][]int
	}
	var view struct {
		scoutFacts
		Board struct {
			Player, Stock, RouteMeasured int
			Mode                         string
			Opening                      bool
			Income                       [][][]any
			Sites                        [][2]int
			Roads, Edges                 [][]int
			Route                        *RouteAward
		}
		Menu     [][]any
		Partners []int
		Market   struct {
			Kinds, Rates []int
			Offer        struct {
				Peers   []int
				Replies map[string]any
			}
		}
	}
	if err := json.Unmarshal([]byte(responder), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Menu) != 0 || len(view.Partners) != 0 || len(view.Market.Offer.Replies) != 0 ||
		!slices.Equal(view.Market.Kinds, []int{0, 2, 1, 4, 5, 3, 6, 7, 8}) ||
		!slices.Equal(view.Market.Offer.Peers, []int{2}) || !slices.Equal(view.Mine, []int{1, 3, 2, 1, 4, 5, 1, 2, 3}) {
		t.Fatal("unexpected responder view", responder)
	}
	if view.Goal != 13 || !slices.Equal(view.Scores, b.Score) || !slices.Equal(view.Limits, []int{0, 7, 9, 7, 7}) ||
		!slices.Equal(view.Totals, []int{0, 15, 22, 5, 0}) || !reflect.DeepEqual(view.Cost, b.Cost) {
		t.Fatal("incorrect public facts", view.scoutFacts)
	}
	if view.Board.Player != 2 || view.Board.Mode != "expansion" || view.Board.Stock != b.Stock[2] || view.Board.Opening ||
		!reflect.DeepEqual(view.Board.Roads, b.Roads) || !reflect.DeepEqual(view.Board.Edges, b.Edges) || len(view.Board.Sites) != len(b.Sites) {
		t.Fatal("incorrect public board", view.Board)
	}
	if b.Route == nil || !reflect.DeepEqual(view.Board.Route, b.Route) || view.Board.RouteMeasured != b.Route.Lengths[2] {
		t.Fatal("incorrect route projection or public route evaluator", view.Board.Route, view.Board.RouteMeasured)
	}
	for i, site := range view.Board.Sites {
		if float64(site[0]) != b.Sites[i][0] || float64(site[1]) != b.Sites[i][1] {
			t.Fatal("wrong owner or building level at", i, site)
		}
		entries := [][]any{}
		for tile, terrain := range b.Terrain {
			if tile != robber && terrain[0] >= 0 && slices.Contains(b.Tiles[tile], i) {
				entries = append(entries, []any{float64(terrain[0]), float64(terrain[1]), b.Guilds[tile] >= 0})
			}
		}
		if !reflect.DeepEqual(view.Board.Income[i], entries) {
			t.Fatal("wrong production at", i, view.Board.Income[i], entries)
		}
	}
	exchange(t, s, b.cmd("pass", 2))
	actor := decide(t, s, 1)
	if err := json.Unmarshal([]byte(actor), &view); err != nil {
		t.Fatal(err)
	}
	if len(view.Menu) == 0 || len(view.Market.Offer.Replies) != 2 || !slices.Equal(view.Mine, []int{5, 3, 1, 1, 2, 3, 0, 0, 0}) ||
		!slices.Equal(view.Partners, []int{2, 3, 4}) || !slices.Equal(view.Market.Rates, b.Market.Rates[:]) {
		t.Fatal("unexpected active projection", actor)
	}
	choice, err := s.Run("bot", "[2,2,2]")
	if err != nil {
		t.Fatal(err)
	}
	var choiceBoard struct {
		scoutFacts
		Player int
		Mode   string
		Ports  [][]int
	}
	if err = json.Unmarshal([]byte(choice), &choiceBoard); err != nil {
		t.Fatal(err)
	}
	if choiceBoard.Player != 1 || choiceBoard.Mode != "expansion" || len(choiceBoard.Ports) == 0 || !reflect.DeepEqual(choiceBoard.scoutFacts, view.scoutFacts) {
		t.Fatal("wrong choose projection", choiceBoard)
	}
}

func TestMarketProjectionQuotesActiveCityDiscount(t *testing.T) {
	s := marketProjectionSession(t, "standard,cities-and-knights")
	run(t, s, "start", progressStart(trialStart, progressOrders))
	for range 9 {
		run(t, s, "step", "0")
	}
	run(t, s, "roll", "[2,3,1]")
	var state struct{ Progress map[string]any }
	if err := json.Unmarshal([]byte(s.state), &state); err != nil {
		t.Fatal(err)
	}
	state.Progress["clinic"] = [][]int{{1, 2}, {4, 1}}
	marketFixture(t, s, map[string]any{"progress": state.Progress})
	b := table(t, s)
	wood, stone := basket{1}, basket{1: 1}
	b = exchange(t, s, b.cmd("offer", wood, stone, []int{2}))
	checkPrice := func(view string, own, opponent []int) {
		t.Helper()
		var data struct{ Cost, OpponentCost map[string][]int }
		if err := json.Unmarshal([]byte(view), &data); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(data.Cost["city"], own) || !slices.Equal(data.OpponentCost["city"], opponent) {
			t.Fatal("wrong projected city prices", data.Cost["city"], data.OpponentCost["city"], own, opponent)
		}
	}
	discounted := []int{0, 2, 0, 0, 1, 0}
	checkPrice(decide(t, s, 2), b.Cost["city"], discounted)
	exchange(t, s, b.cmd("pass", 2))
	checkPrice(decide(t, s, 1), discounted, b.Cost["city"])
}

// specscore:verifies feature/trading#ac:payments
func TestBankMultiplesAndFlexibleReplies(t *testing.T) {
	s, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	marketPlacement(t, s, "standard", "off", 22, 31)
	marketFixture(t, s, map[string]any{"bank": [][]int{{}, {7, 0, 0, 0, 0, 0}, {0, 0, 6, 0, 0, 0}, {0, 1, 1, 0, 1, 0}}})
	marketRoll(t, s, false)
	b := table(t, s)
	for _, n := range []int{4, 7, 9} {
		bad(t, s, "market", b.cmd("bank", basket{n}, basket{2: 2}))
	}
	bad(t, s, "market", b.cmd("bank", basket{12}, basket{2: 3}))
	bad(t, s, "market", b.cmd("offer", basket{10}, basket{}, []int{2}, []int{0, 2}))
	paid := exchange(t, s, b.cmd("bank", basket{8}, basket{2: 2}))
	if paid.Bank[1][0] != 1 || paid.Bank[1][2] != 2 {
		t.Fatal(paid.Bank)
	}
	invite := exchange(t, s, paid.cmd("offer", basket{}, basket{}, []int{2}, []int{1, 2}))
	bad(t, s, "market", invite.cmd("accept", 2))
	reply := decide(t, s, 2)
	if !strings.HasPrefix(reply, `["reply",`) {
		t.Fatal("expected a precise counter", reply)
	}
	pending := exchange(t, s, reply)
	if !slices.Equal(pending.Bank[1], paid.Bank[1]) {
		t.Fatal("premature spend")
	}
	done := exchange(t, s, pending.cmd("accept", 2))
	if done.Market.Offer != nil || done.Bank[2][2] >= 6 {
		t.Fatal(done.Bank)
	}
}
