package match

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

// Table owns one placed game and its random stream. Serialize all access.
// Rolls and hidden draws are resolved here, never by a player.
type Table struct {
	session Session
	random  rand.ChaCha8
	pos     position
	log     []Exchange
	rules   []packs.HouseRule
	events  []RuleEvent
}

// Board is an allowlist of public fields. Seat arrays have a zero sentinel.
type Board struct {
	Mode                                            string
	Phase                                           string
	HandTotals                                      []int
	Merchant, MerchantSeat, Barbarians              int
	ProgressPlayed                                  string
	Revealed                                        [][]string
	Awards                                          []int
	RobberOnline                                    bool
	P, Turn, Opening, Goal, Won, Robber             int
	Before                                          bool
	Score, Dice, Stock, Cards, Farms, Walls, Guilds []int
	Terrain, Coords, Tiles, Edges, Roads, Levels    [][]int
	Sites                                           []json.RawMessage
	Route                                           *RouteAward   `json:",omitempty"`
	StartingCards                                   StartingCards `json:",omitempty"`
	Clock                                           struct{ Pre, Turn, Bonus int }
}

// StartingCards names what a player holds before the first roll. The host
// chooses it before the game. The zero value deals both kinds, as every game
// did before the choice existed.
type StartingCards string

const (
	BothStartingCards StartingCards = ""
	// SecondBuilding deals one card for each producing tile at the second home.
	SecondBuilding StartingCards = "second"
	// EachResource deals one card of each enabled resource.
	EachResource    StartingCards = "each"
	NoStartingCards StartingCards = "none"
)

// TableOptions holds the settings with a default.
type TableOptions struct {
	// Strategy is trusted Starlark source. Scout plays when it is empty.
	Strategy      string
	StartingCards StartingCards
}

// RouteAward records the Longest Route holder and one length per seat.
// Lengths[0] is zero and Holder is zero if no seat holds the award.
type RouteAward struct {
	Holder  int   `json:"holder"`
	Lengths []int `json:"lengths"`
	Minimum int   `json:"minimum"`
	Points  int   `json:"points"`
}

// SeatView adds only that seat's hand and actionable choices to the board.
type SeatView struct {
	Board
	Seat          int
	Hand, Goods   []int
	ProgressCards []string
	Menu          []json.RawMessage
	Discard       int
	Market        MarketView
	Trades        []Exchange
	// Rules counts what each house rule did. Events has its latest entries.
	Rules  []RuleStat  `json:",omitempty"`
	Events []RuleEvent `json:",omitempty"`
}

type position struct {
	Board
	Die, Discard   int
	Market         marketState
	ProgressPhase  string
	ProgressRandom []int
	Menu           []json.RawMessage
	Bank, Goods    [][]int
	Progress       struct{ Hands [][]string }
	RuleEvents     []ruleNote
	RuleStats      map[string]map[string]ruleCount
	nativeMenu     *starlark.List
	nativeSites    *starlark.List
}

func (p *position) menuLen() int {
	if p.nativeMenu != nil {
		return p.nativeMenu.Len()
	}
	return len(p.Menu)
}

// View returns a read-only snapshot for an authenticated seat. Seat zero
// and out-of-range seats receive only the public board.
func (t *Table) View(seat int) SeatView {
	p := &t.pos
	v := SeatView{Board: p.Board, Market: p.marketFor(seat), Trades: t.log, Rules: t.RuleStats(), Events: t.events[max(0, len(t.events)-16):]}
	if p.nativeSites != nil {
		v.Sites = rawList(p.nativeSites)
	}
	if seat > 0 && seat < len(p.Bank) {
		v.Seat = seat
		v.Hand = p.Bank[seat]
		if seat < len(p.Goods) {
			v.Goods = p.Goods[seat]
		}
		if seat < len(p.Progress.Hands) {
			v.ProgressCards = p.Progress.Hands[seat]
		}
		if seat == p.P && p.Won == 0 {
			v.Menu, v.Discard = p.Menu, p.Discard
			if p.nativeMenu != nil {
				v.Menu = rawList(p.nativeMenu)
			}
		}
	}
	return v
}

// OpenTable starts the selected trusted rules from a seed. Use a fresh
// private seed for a live game and a fixed one for repeatable simulations.
func OpenTable(sel packs.Selection, mode string, seats, goal int, seed [32]byte) (*Table, error) {
	return OpenTableWith(sel, mode, seats, goal, seed, TableOptions{})
}

// OpenTableWithBot uses a trusted Starlark strategy for every automated seat.
// The strategy supplies choose and trade, with the same inputs as Scout.
func OpenTableWithBot(sel packs.Selection, mode string, seats, goal int, seed [32]byte, strategy string) (*Table, error) {
	return openTable(sel, mode, seats, goal, seed, strategy, BothStartingCards)
}

// OpenTableWith also accepts the choice of starting cards.
// specscore:implements feature/local-match#req:starting-cards
func OpenTableWith(sel packs.Selection, mode string, seats, goal int, seed [32]byte, options TableOptions) (*Table, error) {
	return openTable(sel, mode, seats, goal, seed, cmp.Or(options.Strategy, bot), options.StartingCards)
}

func openTable(sel packs.Selection, mode string, seats, goal int, seed [32]byte, strategy string, cards StartingCards) (*Table, error) {
	s, err := bind(sel, strategy, bridge)
	if err != nil {
		return nil, err
	}
	return startTable(sel, mode, seats, goal, seed, *s, cards)
}

func startTable(sel packs.Selection, mode string, seats, goal int, seed [32]byte, session Session, cards StartingCards) (*Table, error) {
	t := &Table{session: session, random: *rand.NewChaCha8(seed), rules: sel.HouseRules()}
	combat := "off"
	if sel.Module("conquestor/attack.star") != "" {
		combat = "on"
	}
	rng := rand.New(&t.random)
	args := []any{mode, combat, seats, "place", map[string]int{"untilWon": goal}}
	if mode == "expansion" {
		profile := [][]int{rng.Perm(18), rng.Perm(18), rng.Perm(18)}
		args = append(args, []any{"random", rng.IntN(19), -1}, profile)
	} else {
		args = append(args, []any{"random", rng.IntN(19), -1})
		if mode == "standard" && session.SupportsRobber() {
			args = append(args, "robber")
		}
	}
	// The choice is the eighth argument. A menu-only bot plays Standard without
	// the robber, whose shorter start has no place for it.
	if cards != BothStartingCards && len(args) == 7 {
		args = append(args, map[string]StartingCards{"startingCards": cards})
	}
	data, _ := json.Marshal(args)
	text, err := t.session.StartLive(string(data))
	if err != nil {
		return nil, err
	}
	if t.session.nativeAdapter {
		return t, t.readNative()
	}
	return t, t.read(text)
}

func (t *Table) read(text string) error {
	var p position
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		return err
	}
	return t.setPosition(p)
}

func (t *Table) setPosition(p position) error {
	missingMenu := p.menuLen() == 0 && (p.Opening > 0 || p.Before || p.Die > 0)
	if p.P <= 0 || p.P >= len(p.Bank) || p.Won == 0 && missingMenu {
		return errors.New("invalid match position")
	}
	p.Phase = p.ProgressPhase
	if p.Discard > 0 {
		p.Phase = "discard"
	}
	p.HandTotals = make([]int, len(p.Bank))
	for seat := 1; seat < len(p.Bank); seat++ {
		for _, n := range p.Bank[seat] {
			p.HandTotals[seat] += n
		}
		if seat < len(p.Goods) {
			for _, n := range p.Goods[seat] {
				p.HandTotals[seat] += n
			}
		}
	}
	t.pos = p
	return nil
}

// Step submits one menu index. A failure leaves both game and RNG intact.
func (t *Table) Step(index int) error {
	if index < 0 || index >= t.pos.menuLen() || t.pos.Won != 0 {
		return errors.New("choose a current menu index")
	}
	return t.apply("step", strconv.Itoa(index))
}

// Scout submits a regular Scout decision, including bank trades.
func (t *Table) Scout() error { return t.scout("bankbot", t.pos.P) }

// ScoutTrade lets the active Scout negotiate or an invited Scout answer.
func (t *Table) ScoutTrade(seat int) error {
	if seat != t.pos.P {
		offer := t.pos.Market.Offer
		if seat < 1 || seat >= len(t.pos.Bank) || t.pos.Opening != 0 || offer == nil || !slices.Contains(offer.Peers, seat) {
			return errTrade
		}
		if _, answered := offer.Replies[seat]; answered {
			return errTrade
		}
	}
	return t.scout("decide", seat)
}

func (t *Table) scout(policy string, seat int) error {
	move, err := t.scoutDecision(policy, seat)
	if err != nil {
		return err
	}
	active := seat == t.pos.P
	if len(move) > 0 && move[0] == '[' {
		if !t.pos.marketOpen() || !allowsBotTrade(move, seat, active, policy == "decide") {
			return errTrade
		}
		return t.apply("market", move)
	}
	if !active {
		return errTrade
	}
	index, err := strconv.Atoi(move)
	if err != nil {
		return err
	}
	return t.Step(index)
}

func (t *Table) scoutDecision(policy string, seat int) (string, error) {
	op, args := "bot", "[2,2,2]"
	if t.pos.Opening == 0 {
		op, args = policy, fmt.Sprintf("[2,2,2,%d]", seat)
	}
	return t.session.Run(op, args)
}

func (t *Table) apply(op, data string) error {
	next := *t
	market := op == "market"
	command := data
	rng := rand.New(&next.random)
	for range 16 {
		if err := next.applyRule(op, data); err != nil {
			return err
		}
		next.noteRules()
		p := &next.pos
		switch {
		case p.Won == 0 && len(p.ProgressRandom) > 0:
			samples := make([]int, len(p.ProgressRandom))
			for i, n := range p.ProgressRandom {
				if n <= 0 {
					return errors.New("invalid draw bound")
				}
				samples[i] = rng.IntN(n)
			}
			wire, _ := json.Marshal([]any{0, samples})
			op, data = "step", string(wire)
		case p.Won == 0 && p.menuLen() == 0:
			dice := []int{1 + rng.IntN(6), 1 + rng.IntN(6)}
			if p.Mode == "expansion" {
				dice = append(dice, 1+rng.IntN(6))
			}
			wire, _ := json.Marshal(dice)
			op, data = "roll", string(wire)
		default:
			if market {
				if err := next.record(t.pos, command); err != nil {
					return err
				}
			}
			*t = next
			return nil
		}
	}
	return errors.New("too many automatic transitions")
}

func (t *Table) applyRule(op, data string) error {
	text, err := t.session.run(op, data, false)
	if err != nil {
		return err
	}
	if t.session.nativeAdapter {
		return t.readNative()
	}
	return t.read(text)
}
