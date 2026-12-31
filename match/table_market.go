package match

import (
	"encoding/json"
	"errors"
	"slices"
)

// Trade is submitted from the active player's perspective. Reply, pass and
// propose always act for the authenticated caller. Only accept names a partner.
type Trade struct {
	Op                      string
	Give, Take, Peers, Flex []int
	Peer                    int
}

// Offer contains only the participants and terms visible to this seat.
// A missing reply means undecided, a nil reply means declined.
type Offer struct {
	Give, Take, Peers, Flex []int
	Replies                 map[int][][]int
	// Proposed marks terms that the peers offered to the active player.
	Proposed bool `json:",omitempty"`
}

// MarketView excludes the private engine revision and other players' hands.
type MarketView struct {
	Ports              [][]int
	Kinds, Rates, Used []int
	Sent               int
	Open               bool
	Offer              *Offer
	// Closed names every house rule that closes the ports now, as its ID and
	// its reason. Everyone may see it.
	Closed [][]string `json:",omitempty"`
	// Supply tells how many cards of each kind the bank of a classic game has
	// left. Three means three or more.
	Supply []int `json:",omitempty"`
	// Proposed counts the proposals of each seat in this turn.
	Proposed []int `json:",omitempty"`
}

type marketState struct {
	MarketView
	Rev int
}

// Exchange records a completed trade. Peer zero denotes the bank.
type Exchange struct {
	Turn, Player, Peer int
	Give, Take         []int
}

func (p *position) marketOpen() bool {
	return p.Opening == 0 && p.Die != 0 && !p.Before && p.Discard <= 0 && p.Phase == "" && p.Won == 0
}

func (p *position) marketFor(seat int) MarketView {
	m := p.Market
	v := MarketView{Ports: m.Ports, Kinds: m.Kinds, Closed: m.Closed, Supply: m.Supply, Proposed: m.Proposed}
	if !p.marketOpen() {
		return v
	}
	if seat == p.P {
		v.Rates, v.Sent, v.Used, v.Open, v.Offer = m.Rates, m.Sent, m.Used, true, m.Offer
	} else if m.Offer != nil && slices.Contains(m.Offer.Peers, seat) {
		o := *m.Offer
		o.Peers = []int{seat}
		o.Replies = map[int][][]int{}
		if answer, ok := m.Offer.Replies[seat]; ok {
			o.Replies[seat] = answer
			if o.Proposed {
				// The terms on top can belong to another proposer.
				o.Give, o.Take = answer[0], answer[1]
			}
		}
		v.Offer = &o
	}
	return v
}

// Awaiting returns the first unanswered invitee at or above minSeat.
func (t *Table) Awaiting(minSeat int) int {
	if o := t.pos.Market.Offer; o != nil {
		for _, n := range o.Peers {
			if _, done := o.Replies[n]; !done && n >= minSeat {
				return n
			}
		}
	}
	return 0
}

var errTrade = errors.New("trade unavailable")

// Trade checks the authenticated seat before passing a bounded command to
// the rules. The host must serialize and reject stale requests before calling.
func (t *Table) Trade(seat int, c Trade) error {
	p := &t.pos
	responder := c.Op == "pass" || c.Op == "reply" || c.Op == "propose"
	if seat < 1 || seat >= len(p.Bank) || (seat == p.P) == responder ||
		len(c.Give) > 9 || len(c.Take) > 9 || len(c.Peers) > 3 || len(c.Flex) > 2 ||
		(c.Peer != 0 && c.Op != "accept") || (c.Op != "offer" && (c.Peers != nil || c.Flex != nil)) ||
		((c.Op == "pass" || c.Op == "accept" || c.Op == "cancel") && (c.Give != nil || c.Take != nil)) {
		return errTrade
	}
	args := []any{c.Op, p.Market.Rev}
	switch c.Op {
	case "bank", "offer":
		args = append(args, c.Give, c.Take)
		if c.Op == "offer" {
			args = append(args, c.Peers)
			if c.Flex != nil {
				args = append(args, c.Flex)
			}
		}
	case "reply", "propose":
		args = append(args, seat, c.Give, c.Take)
	case "pass":
		args = append(args, seat)
	case "accept":
		args = append(args, c.Peer)
	case "cancel":
	default:
		return errTrade
	}
	data, _ := json.Marshal(args)
	if err := t.apply("market", string(data)); err != nil {
		return errTrade
	}
	return nil
}

// The rule command carries a respondent's seat as data. Bind that field
// to the seat that produced it before handing the command to the rules.
func allowsBotTrade(data string, seat int, active, peerTrades bool) bool {
	var command []json.RawMessage
	if len(data) > maxRuleArgBytes || json.Unmarshal([]byte(data), &command) != nil || len(command) < 2 {
		return false
	}
	var action string
	if json.Unmarshal(command[0], &action) != nil {
		return false
	}
	switch action {
	case "bank":
		return active
	case "offer", "accept", "cancel":
		return active && peerTrades
	case "reply", "pass":
		var responder int
		return !active && peerTrades && len(command) >= 3 &&
			json.Unmarshal(command[2], &responder) == nil && responder == seat
	default:
		return false
	}
}

// Capture only settled terms, after the engine has accepted the command.
// Never reuse the previous log's backing array while HTTP views can read it.
func (t *Table) record(p position, data string) error {
	var a []json.RawMessage
	if json.Unmarshal([]byte(data), &a) != nil || len(a) < 2 {
		return errTrade
	}
	var action string
	if json.Unmarshal(a[0], &action) != nil {
		return errTrade
	}
	e := Exchange{Turn: p.Turn, Player: p.P}
	switch action {
	case "bank":
		if len(a) != 4 || json.Unmarshal(a[2], &e.Give) != nil || json.Unmarshal(a[3], &e.Take) != nil {
			return errTrade
		}
	case "accept":
		if len(a) != 3 || json.Unmarshal(a[2], &e.Peer) != nil || p.Market.Offer == nil {
			return errTrade
		}
		terms := p.Market.Offer.Replies[e.Peer]
		if len(terms) != 2 {
			return errTrade
		}
		e.Give, e.Take = terms[0], terms[1]
	default:
		return nil
	}
	t.log = append(slices.Clone(t.log[max(0, len(t.log)-15):]), e)
	return nil
}
