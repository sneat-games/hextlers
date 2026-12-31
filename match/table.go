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
	Classic, BonusCards                             bool          `json:",omitempty"`
	// LostCities are corners with a city on its side. It counts as a settlement.
	LostCities []int `json:",omitempty"`
	// Shortage lists the kinds that the last roll could not pay in full.
	Shortage     []int `json:",omitempty"`
	Metropolises []int `json:",omitempty"`
	// First is the seat that starts a classic game.
	First int `json:",omitempty"`
	// Army counts the played patrols of each seat. Leader holds Largest Army.
	Army   []int `json:",omitempty"`
	Leader int   `json:",omitempty"`
	Clock  struct{ Pre, Turn, Bonus int }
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
	// BothNamed deals both kinds in a classic game, where every choice has a name.
	BothNamed StartingCards = "both"
)

// TableOptions holds the settings with a default.
type TableOptions struct {
	// Strategy is trusted Starlark source. Scout plays when it is empty.
	Strategy      string
	StartingCards StartingCards
	// Classic plays the classic rules. New games use them. Their starting
	// cards always have a name, SecondBuilding by default.
	Classic bool
	// BonusCards keeps the free cards of earlier versions in a classic game.
	BonusCards bool
	// Island names another island for a classic game.
	Island Island
	// First names the seat that starts a classic game. Zero draws it from the
	// seed, with equal chances for every seat.
	First int
}

// Island selects the board of a classic game. The zero value shuffles the
// terrain, the start of the numbers and the coast.
type Island string

const (
	ShuffledIsland     Island = ""
	IntroductoryIsland Island = "intro"
	// IntroductoryHomes also places every home and road. Standard only.
	IntroductoryHomes Island = "homes"
)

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
	Development    struct {
		Hands  [][]string
		Army   []int
		Leader int
	}
	RuleEvents  []ruleNote
	RuleStats   map[string]map[string]ruleCount
	nativeMenu  *starlark.List
	nativeSites *starlark.List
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
		if seat < len(p.Development.Hands) {
			v.ProgressCards = p.Development.Hands[seat]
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
	return openTable(sel, mode, seats, goal, seed, strategy, TableOptions{})
}

// OpenTableWith also accepts the start options.
// specscore:implements feature/local-match#req:starting-cards
func OpenTableWith(sel packs.Selection, mode string, seats, goal int, seed [32]byte, options TableOptions) (*Table, error) {
	return openTable(sel, mode, seats, goal, seed, cmp.Or(options.Strategy, bot), options)
}

func openTable(sel packs.Selection, mode string, seats, goal int, seed [32]byte, strategy string, options TableOptions) (*Table, error) {
	s, err := bind(sel, strategy, bridge)
	if err != nil {
		return nil, err
	}
	return startTable(sel, mode, seats, goal, seed, *s, options)
}

func startTable(sel packs.Selection, mode string, seats, goal int, seed [32]byte, session Session, options TableOptions) (*Table, error) {
	t := &Table{session: session, random: *rand.NewChaCha8(seed), rules: sel.HouseRules()}
	combat := "off"
	if sel.Module("conquestor/attack.star") != "" {
		combat = "on"
	}
	rng := rand.New(&t.random)
	// A menu-only bot cannot answer the robber. It plays the short Standard
	// start of earlier versions, which has no place for options.
	classic := options.Classic && (mode != "standard" || session.SupportsRobber())
	if !classic && options.BonusCards {
		return nil, errors.New("only classic games choose the bonus cards")
	}
	if !classic && (options.Island != ShuffledIsland || options.First != 0) {
		return nil, errors.New("only a classic game can choose its island or first seat")
	}
	switch options.Island {
	case ShuffledIsland, IntroductoryIsland, IntroductoryHomes:
	default:
		return nil, fmt.Errorf("unknown island %q", options.Island)
	}
	args := []any{mode, combat, seats, "place", map[string]int{"untilWon": goal}}
	if classic {
		args = append(args, classicIsland(rng, options.Island), classicDeck(rng, mode, session))
	} else if mode == "expansion" {
		profile := [][]int{rng.Perm(18), rng.Perm(18), rng.Perm(18)}
		args = append(args, []any{"random", rng.IntN(19), -1}, profile)
	} else {
		args = append(args, []any{"random", rng.IntN(19), -1})
		if mode == "standard" && session.SupportsRobber() {
			args = append(args, "robber")
		}
	}
	// The options are the eighth argument.
	if classic {
		first := options.First
		if first == 0 {
			first = 1 + rng.IntN(max(1, seats))
		}
		start := map[string]any{"startingCards": cmp.Or(options.StartingCards, SecondBuilding), "classic": true, "first": first}
		if options.BonusCards {
			start["bonusCards"] = true
		}
		if source, _ := sel.Program("iron"); source != "" {
			start["ironPort"] = rng.IntN(4)
		}
		args = append(args, start)
	} else if len(args) == 7 && options.StartingCards != BothStartingCards {
		args = append(args, map[string]StartingCards{"startingCards": options.StartingCards})
	}
	data, _ := json.Marshal(args)
	text, err := t.session.StartLive(string(data))
	if err != nil {
		return nil, err
	}
	if t.session.nativeAdapter {
		err = t.readNative()
	} else {
		err = t.read(text)
	}
	if err == nil && t.pos.menuLen() == 0 {
		// Introductory homes leave only the first roll.
		err = t.apply("roll", rollDice(rng, mode))
	}
	return t, err
}

func classicIsland(rng *rand.Rand, island Island) []any {
	switch island {
	case ShuffledIsland:
		return []any{"shuffled", rng.Perm(19), rng.IntN(6), rng.Perm(6)}
	case IntroductoryHomes:
		return []any{"intro", 1, -1}
	}
	return []any{"intro", 0, -1}
}

func classicDeck(rng *rand.Rand, mode string, session Session) any {
	if mode == "expansion" {
		return [][]int{rng.Perm(18), rng.Perm(18), rng.Perm(18)}
	}
	if session.SupportsDevelopment() {
		return map[string][]int{"development": rng.Perm(25)}
	}
	return "robber"
}

func rollDice(rng *rand.Rand, mode string) string {
	dice := []int{1 + rng.IntN(6), 1 + rng.IntN(6)}
	if mode == "expansion" {
		dice = append(dice, 1+rng.IntN(6))
	}
	wire, _ := json.Marshal(dice)
	return string(wire)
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
	p.Army, p.Leader = p.Development.Army, p.Development.Leader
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

// Scout submits a regular Scout decision, including bank trades. It first
// answers proposals of other players, which a bank trader could not do.
func (t *Table) Scout() error {
	if o := t.pos.Market.Offer; o != nil && o.Proposed {
		return t.ScoutTrade(t.pos.P)
	}
	return t.scout("bankbot", t.pos.P)
}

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
	err := t.scout("decide", seat)
	if o := t.pos.Market.Offer; err != nil && seat == t.pos.P && o != nil && o.Proposed {
		// A strategy without an answer declines. It must not stop the game.
		return t.Trade(seat, Trade{Op: "cancel"})
	}
	return err
}

// PlayScout is for a live game. A Scout that finds no usable decision, for
// example because it ran out of steps, plays the safe move, and the game goes
// on. Simulations use Scout and ScoutTrade, which report the failure.
// specscore:implements feature/bots#req:safe-move
func (t *Table) PlayScout(seat int, peerTrades bool) error {
	if !peerTrades && seat != t.pos.P {
		return errTrade
	}
	decide := t.Scout
	if peerTrades {
		decide = func() error { return t.ScoutTrade(seat) }
	}
	if decide() == nil {
		return nil
	}
	switch {
	case seat != t.pos.P:
		return t.Trade(seat, Trade{Op: "pass"})
	case t.pos.Market.Offer != nil:
		return t.Trade(seat, Trade{Op: "cancel"})
	}
	return t.Step(0)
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
			op, data = "roll", rollDice(rng, p.Mode)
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
