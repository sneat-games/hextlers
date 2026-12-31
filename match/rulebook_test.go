package match

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

// The TestRulebook tests compare classic games with a second description of
// the rules. It is written from the rules of the board game, never from the
// packs or the Lean models, so a mistake shared by those two still shows here.
//
// A "checklist:" line above a test names the rows of the rule checklist that
// it plays. The checklist refuses a rule that no test claims.
//
// Seeds are fixed. HEXTLERS_RULEBOOK=20 plays twenty times as many positions.

func rounds(t testing.TB, n int) int {
	scale := 1
	if raw := os.Getenv("HEXTLERS_RULEBOOK"); raw != "" {
		if _, err := fmt.Sscan(raw, &scale); err != nil || scale < 1 {
			t.Fatal("HEXTLERS_RULEBOOK must be a positive number")
		}
	}
	return n * scale
}

func rulebookRand(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, 2026)) }

type fields = map[string]any

// A rulebookGame is one classic game whose private state a test may arrange.
type rulebookGame struct {
	testing.TB
	session *Session
	cities  bool
	seats   int
	read    fields
}

const (
	wood = iota
	stone
	brick
	iron
	grain
	wool
	paper
	coin
	cloth
	cardKinds
)

var (
	resourceKinds = []int{wood, stone, brick, grain, wool}
	// A city sends the second card of these three terrains as a commodity.
	cityGoods = map[int]int{wood: paper, stone: coin, wool: cloth}
	plenty    = []int{9, 9, 9, 0, 9, 9}
)

func whole(v any) int { n, _ := v.(float64); return int(n) }
func wholes(v any) []int {
	list, _ := v.([]any)
	out := make([]int, len(list))
	for i, n := range list {
		out[i] = whole(n)
	}
	return out
}
func text(v any) string { raw, _ := json.Marshal(v); return string(raw) }
func total(cards []int) int {
	n := 0
	for _, c := range cards {
		n += c
	}
	return n
}

// scan reads the numbers of a menu entry, the first ones only if fewer are
// asked for.
func scan(t testing.TB, move string, numbers ...*int) {
	t.Helper()
	var entry []any
	if err := json.Unmarshal([]byte(move), &entry); err != nil || len(entry) <= len(numbers) {
		t.Fatal("menu entry", move, err)
	}
	for i, n := range numbers {
		*n = whole(entry[i+1])
	}
}

// counting lists 0 to n-1, the plainest order of a deck or an island.
func counting(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

func startRulebook(t testing.TB, cities bool, seats int, island any, options fields) (*rulebookGame, error) {
	t.Helper()
	session, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	mode, goal, deck := "standard", 10, any(fields{"development": counting(25)})
	if cities {
		mode, goal, deck = "expansion", 13, [][]int{counting(18), counting(18), counting(18)}
	}
	all := fields{"startingCards": "second", "classic": true}
	for key, value := range options {
		all[key] = value
	}
	_, err = session.StartLive(text([]any{mode, "off", seats, "place", fields{"untilWon": goal}, island, deck, all}))
	return &rulebookGame{TB: t, session: session, cities: cities, seats: seats}, err
}

// openRulebook places the first legal pieces and stops before the first roll.
func openRulebook(t testing.TB, cities bool, seats int, options fields) *rulebookGame {
	t.Helper()
	g, err := startRulebook(t, cities, seats, []any{"center", 0, -1}, options)
	if err != nil {
		t.Fatal(err)
	}
	for whole(g.state()["opening"]) > 0 {
		g.do("step", "0")
	}
	if g.state()["before"] == true {
		g.do("step", "0")
	}
	return g
}

func (g *rulebookGame) fork() *rulebookGame {
	session := *g.session
	return &rulebookGame{TB: g.TB, session: &session, cities: g.cities, seats: g.seats}
}

func (g *rulebookGame) state() fields {
	if g.read == nil {
		if err := json.Unmarshal([]byte(g.session.CommittedState()), &g.read); err != nil {
			g.Fatal(err)
		}
	}
	return g.read
}

func (g *rulebookGame) try(op, arg string) error {
	_, err := g.session.Run(op, arg)
	if err == nil {
		g.read = nil
	}
	return err
}

func (g *rulebookGame) do(op, arg string) {
	g.Helper()
	if err := g.try(op, arg); err != nil {
		g.Fatal(op, arg, err)
	}
}

func (g *rulebookGame) roll(white, red, event int) {
	g.Helper()
	dice := []int{white, red}
	if g.cities {
		dice = append(dice, event)
	}
	g.do("roll", text(dice))
}

func (g *rulebookGame) menu(kinds ...string) []string {
	var out []string
	list, _ := g.state()["menu"].([]any)
	for _, move := range list {
		if kind := move.([]any)[0].(string); len(kinds) == 0 || slices.Contains(kinds, kind) {
			out = append(out, text(move))
		}
	}
	return out
}

// choose takes the first entry that begins like this.
func (g *rulebookGame) choose(prefix string) bool {
	g.Helper()
	i := slices.IndexFunc(g.menu(), func(m string) bool { return strings.HasPrefix(m, prefix) })
	if i < 0 {
		return false
	}
	arg := fmt.Sprint(i)
	if bounds := wholes(g.state()["progressRandom"]); len(bounds) > 0 {
		arg = text([]any{i, make([]int, len(bounds))})
	}
	g.do("step", arg)
	return true
}

func (g *rulebookGame) must(prefix string) {
	g.Helper()
	if !g.choose(prefix) {
		g.Fatalf("missing %s in %v", prefix, g.menu())
	}
}

func (g *rulebookGame) market(command string, terms ...any) error {
	market := g.state()["market"].(fields)
	return g.try("market", text(append([]any{command, whole(market["rev"])}, terms...)))
}

func (g *rulebookGame) turn() int     { return whole(g.state()["p"]) }
func (g *rulebookGame) phase() string { s, _ := g.state()["progressPhase"].(string); return s }
func (g *rulebookGame) hand(seat int) []int {
	hand := append(wholes(g.state()["bank"].([]any)[seat]), 0, 0, 0)
	if goods, ok := g.state()["goods"].([]any); ok {
		copy(hand[paper:], wholes(goods[seat]))
	}
	return hand
}

// checkBank compares the public stock, which is told up to three cards.
func (g *rulebookGame) checkBank() {
	g.Helper()
	shown := wholes(g.state()["market"].(fields)["supply"])
	for kind := range cardKinds {
		if kind == iron || kind >= paper && !g.cities {
			continue
		}
		left := packSize(kind)
		for seat := 1; seat <= g.seats; seat++ {
			left -= g.hand(seat)[kind]
		}
		if shown[kind] != min(3, left) {
			g.Fatal("the bank shows", shown, "kind", kind, "has", left)
		}
	}
}

func (g *rulebookGame) ready() fields {
	return g.state()["progress"].(fields)["active"].(fields)
}

// arrange writes the private state between two commands.
func (g *rulebookGame) arrange(change func(fields)) {
	g.Helper()
	raw := []byte(g.session.CommittedState())
	var state fields
	if err := json.Unmarshal(raw, &state); err != nil {
		g.Fatal(err)
	}
	change(state)
	g.session.state, g.session.native, g.read = starlark.String(text(state)), nil, nil
}

func give(state fields, seat int, cards ...int) {
	hand := make([]int, cardKinds)
	copy(hand, cards)
	state["bank"].([]any)[seat] = hand[:paper]
	if goods, ok := state["goods"].([]any); ok {
		goods[seat] = hand[paper:]
	}
}

func onTurn(state fields, seat int) {
	state["p"] = seat
	if progress, ok := state["progress"].(fields); ok {
		state["progressActor"], progress["owner"] = seat, seat
	}
}

// A knight has an identity and a rank from one to three.
type piece struct{ id, rank int }

// layout is the board as a player sees it. Seat zero owns nothing.
type layout struct {
	owner, level [54]int
	knights      [54]piece
	roads        map[[2]int]int
}

func newLayout() *layout { return &layout{roads: map[[2]int]int{}} }

func side(a, b int) [2]int { return [2]int{min(a, b), max(a, b)} }

func (p *layout) home(corner, seat, level int) { p.owner[corner], p.level[corner] = seat, level }
func (p *layout) post(corner, seat, id, rank int) {
	p.owner[corner], p.knights[corner] = seat, piece{id, rank}
}
func (p *layout) road(seat int, corners ...int) {
	for i := 1; i < len(corners); i++ {
		p.roads[side(corners[i-1], corners[i])] = seat
	}
}

func (p *layout) sites() []any {
	out := make([]any, len(p.owner))
	for v := range out {
		army := [][2]int{}
		if k := p.knights[v]; k.id > 0 {
			army = append(army, [2]int{k.id, k.rank})
		}
		out[v] = []any{p.owner[v], p.level[v], army}
	}
	return out
}

// lay replaces the board, empties every hand and silences the terrain: only
// a roll of twelve pays until the test says otherwise.
func (g *rulebookGame) lay(p *layout, change func(fields)) {
	g.Helper()
	g.arrange(func(s fields) {
		s["sites"] = p.sites()
		roads := [][3]int{}
		for edge, seat := range p.roads {
			roads = append(roads, [3]int{edge[0], edge[1], seat})
		}
		slices.SortFunc(roads, func(a, b [3]int) int { return (a[0]-b[0])*100 + a[1] - b[1] })
		s["roads"] = roads
		score := make([]int, g.seats+1)
		for v, seat := range p.owner {
			if seat > 0 {
				score[seat] += p.level[v]
			}
		}
		s["score"] = score
		for _, tile := range s["terrain"].([]any) {
			tile.([]any)[1] = 12
		}
		for seat := 1; seat <= g.seats; seat++ {
			give(s, seat)
		}
		if change != nil {
			change(s)
		}
	})
}

// atlas is the fixed shape of the island.
type atlas struct {
	beside map[int][]int
	tiles  [][]int
}

func (g *rulebookGame) atlas() atlas {
	a := atlas{beside: map[int][]int{}}
	for _, raw := range g.state()["edges"].([]any) {
		e := wholes(raw)
		a.beside[e[0]], a.beside[e[1]] = append(a.beside[e[0]], e[1]), append(a.beside[e[1]], e[0])
	}
	for _, raw := range g.state()["tiles"].([]any) {
		a.tiles = append(a.tiles, wholes(raw))
	}
	return a
}

// apart finds corners that keep the distance rule, also from the given ones.
func (a atlas) apart(t testing.TB, count int, keep ...int) []int {
	t.Helper()
	closed := map[int]bool{}
	take := func(v int) {
		closed[v] = true
		for _, w := range a.beside[v] {
			closed[w] = true
		}
	}
	for _, v := range keep {
		take(v)
	}
	var out []int
	for v := 0; v < 54 && len(out) < count; v++ {
		if !closed[v] {
			out = append(out, v)
			take(v)
		}
	}
	if len(out) < count {
		t.Fatal("no room for", count)
	}
	return out
}

// walk follows a seat's own roads from a corner, past free corners and its own
// pieces. It returns the free corners and the rival corners at the end of a way.
func (p *layout) walk(a atlas, seat, from int) (free, rivals map[int]bool) {
	free, rivals = map[int]bool{}, map[int]bool{}
	seen, queue := map[int]bool{from: true}, []int{from}
	for len(queue) > 0 {
		v := queue[0]
		queue = queue[1:]
		for _, w := range a.beside[v] {
			if p.roads[side(v, w)] != seat || seen[w] {
				continue
			}
			seen[w] = true
			switch p.owner[w] {
			case 0:
				free[w] = true
			case seat:
			default:
				rivals[w] = true
				continue
			}
			queue = append(queue, w)
		}
	}
	return free, rivals
}

// longest tries every way over a seat's roads. No road counts twice, and a
// rival piece ends the way at its corner.
func (p *layout) longest(a atlas, seat int) int {
	best, used := 0, map[[2]int]bool{}
	var walk func(v, length int)
	walk = func(v, length int) {
		best = max(best, length)
		if length > 0 && p.owner[v] != 0 && p.owner[v] != seat {
			return
		}
		for _, w := range a.beside[v] {
			if e := side(v, w); p.roads[e] == seat && !used[e] {
				used[e] = true
				walk(w, length+1)
				used[e] = false
			}
		}
	}
	for v := range p.owner {
		walk(v, 0)
	}
	return best
}

func (p *layout) lengths(a atlas, seats int) []int {
	out := make([]int, seats+1)
	for seat := 1; seat <= seats; seat++ {
		out[seat] = p.longest(a, seat)
	}
	return out
}

// awarded names the holder of an award: the present one keeps it on a tie,
// and without a holder a tie awards nobody.
func awarded(values []int, holder, least int) int {
	high := slices.Max(values)
	if high < least {
		return 0
	}
	if values[holder] == high {
		return holder
	}
	first := slices.Index(values, high)
	if slices.Contains(values[first+1:], high) {
		return 0
	}
	return first
}

func (p *layout) score(seats int, award int) []int {
	out := make([]int, seats+1)
	for v, seat := range p.owner {
		if seat > 0 {
			out[seat] += p.level[v]
			if p.level[v] == 3 {
				out[seat]++ // a metropolis city is worth four
			}
		}
	}
	if award > 0 {
		out[award] += 2
	}
	return out
}

// sameMoves compares a menu with the expected entries in any order.
func sameMoves(got, want []string) bool {
	got, want = slices.Clone(got), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	return slices.Equal(got, slices.Compact(want))
}

func modeName(cities bool) string {
	if cities {
		return "Guilds & Knights"
	}
	return "Standard"
}

// eachTable runs a test for both modes and two to four seats.
func eachTable(t *testing.T, run func(*testing.T, *rulebookGame)) {
	for _, cities := range []bool{false, true} {
		for seats := 2; seats <= 4; seats++ {
			t.Run(fmt.Sprintf("%s %d", modeName(cities), seats), func(t *testing.T) {
				run(t, openRulebook(t, cities, seats, nil))
			})
		}
	}
}

// What a player sees and may do, asked through the table that hosts use.
//
// checklist: opening.17 progress.03 development.03 trade.01 peer.01
func TestRulebookSeats(t *testing.T) {
	for _, mode := range []string{"standard", "expansion"} {
		sel, err := packs.Compose("standard,cities-and-knights")
		if err != nil {
			t.Fatal(err)
		}
		table, err := OpenTableWith(sel, mode, 3, 10, [32]byte{5}, TableOptions{Classic: true})
		if err != nil {
			t.Fatal(err)
		}
		traded := false
		for step := 0; step < 600 && table.pos.Won == 0; step++ {
			public := table.View(0)
			for seat := 1; seat <= 3; seat++ {
				v, cards := table.View(seat), []string(nil)
				if mode == "expansion" {
					cards = table.pos.Progress.Hands[seat]
				} else {
					cards = table.pos.Development.Hands[seat]
				}
				if !slices.Equal(v.Hand, table.pos.Bank[seat]) || !slices.Equal(v.ProgressCards, cards) || len(v.Menu) > 0 && seat != table.pos.P {
					t.Fatal("seat", seat, "sees", v.Hand, v.ProgressCards, v.Menu)
				}
				// Apart from the own cards and choices everybody sees one board.
				if text(v.Board) != text(public.Board) {
					t.Fatal("seat", seat, "has another board")
				}
			}
			if public.Hand != nil || public.Goods != nil || public.ProgressCards != nil || public.Menu != nil {
				t.Fatal("a visitor sees a hand")
			}
			if table.pos.Market.Rates != nil && table.pos.Die > 0 {
				p := table.pos.P
				give, take := cardsOf(wood, table.pos.Market.Rates[wood]), cardsOf(wool, 1)
				other := p%3 + 1
				if table.Trade(other, Trade{Op: "bank", Give: give[:], Take: take[:]}) == nil {
					t.Fatal("a player out of turn used the bank")
				}
				if table.pos.Bank[p][wood] >= give[wood] && table.pos.Phase == "" && table.pos.ProgressPhase == "" && table.pos.Market.Offer == nil {
					traded = table.Trade(p, Trade{Op: "bank", Give: give[:], Take: take[:]}) == nil || traded
				}
			}
			scoutTableAction(t, table, step)
		}
		if !traded {
			t.Fatal("nobody traded with the bank")
		}
	}
}
