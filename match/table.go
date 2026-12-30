package match

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"

	"github.com/sneat-games/hextlers/packs"
	sj "go.starlark.net/lib/json"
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
	native  *starlark.Dict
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
	Clock                                           struct{ Pre, Turn, Bonus int }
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
}

// View returns a read-only snapshot for an authenticated seat. Seat zero
// and out-of-range seats receive only the public board.
func (t *Table) View(seat int) SeatView {
	p := &t.pos
	v := SeatView{Board: p.Board, Market: p.marketFor(seat), Trades: t.log, Rules: t.ruleStats(), Events: t.events[max(0, len(t.events)-16):]}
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
		}
	}
	return v
}

// OpenTable starts the selected trusted rules from a seed. Use a fresh
// private seed for a live game and a fixed one for repeatable simulations.
func OpenTable(sel packs.Selection, mode string, seats, goal int, seed [32]byte) (*Table, error) {
	return openTable(sel, mode, seats, goal, seed, false)
}

func openTable(sel packs.Selection, mode string, seats, goal int, seed [32]byte, native bool) (*Table, error) {
	codec := sj.Module
	if native {
		codec = scoutJSON
	}
	s, err := bindWithJSON(sel, bot, bridge, codec)
	if err != nil {
		return nil, err
	}
	t := &Table{session: *s, random: *rand.NewChaCha8(seed), rules: sel.HouseRules()}
	combat := "off"
	if sel.Module("conquestor/attack.star") != "" {
		combat = "on"
	}
	rng := rand.New(&t.random)
	var profile any = "robber"
	if mode == "expansion" {
		profile = [][]int{rng.Perm(18), rng.Perm(18), rng.Perm(18)}
	}
	data, _ := json.Marshal([]any{mode, combat, seats, "place", map[string]int{"untilWon": goal}, []any{"random", rng.IntN(19), -1}, profile})
	text, err := t.session.StartLive(string(data))
	if err != nil {
		return nil, err
	}
	if native {
		// StartLive has already returned validated JSON from the bundled runner.
		value, _ := starlark.Call(thread(transitionSteps), sj.Module.Members["decode"], starlark.Tuple{starlark.String(text)}, nil)
		t.native = value.(*starlark.Dict)
		t.native.Freeze()
	}
	return t, t.read(text)
}

func (t *Table) read(text string) error {
	var p position
	if err := json.Unmarshal([]byte(text), &p); err != nil {
		return err
	}
	missingMenu := len(p.Menu) == 0 && (p.Opening > 0 || p.Before || p.Die > 0)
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
	if index < 0 || index >= len(t.pos.Menu) || t.pos.Won != 0 {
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
	if len(move) > 0 && move[0] == '[' {
		return t.apply("market", move)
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
	if t.native == nil {
		return t.session.Run(op, args)
	}
	move, err := starlark.Call(thread(decisionSteps), t.session.runner, starlark.Tuple{t.native, starlark.String(op), starlark.String(args)}, nil)
	if err != nil {
		return "", err
	}
	return string(move.(starlark.String)), nil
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
		case p.Won == 0 && len(p.Menu) == 0:
			dice := []int{1 + rng.IntN(6), 1 + rng.IntN(6)}
			if p.Mode == "expansion" {
				dice = append(dice, 1+rng.IntN(6))
			}
			wire, _ := json.Marshal(dice)
			op, data = "roll", string(wire)
		default:
			if market {
				next.record(t.pos, command)
			}
			*t = next
			return nil
		}
	}
	return errors.New("too many automatic transitions")
}

func (t *Table) applyRule(op, data string) error {
	if t.native != nil {
		return t.applyNative(op, data)
	}
	text, err := t.session.Run(op, data)
	if err != nil {
		return err
	}
	return t.read(text)
}
