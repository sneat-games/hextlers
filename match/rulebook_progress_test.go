package match

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// cardTable is a three-player game in which seat one holds progress cards.
// Seat two leads with a knight beside the ring of the centre tile.
type cardTable struct {
	table *rulebookGame
	atlas
	ring  []int
	homes []int
	base  *layout
}

func newCardTable(t testing.TB) cardTable {
	table := openRulebook(t, true, 3, nil)
	c := cardTable{table: table, atlas: table.atlas()}
	c.ring = c.tiles[9]
	c.homes = c.apart(t, 5, c.ring...)
	c.base = newLayout()
	c.base.home(c.homes[0], 1, 2)
	c.base.home(c.homes[1], 2, 2)
	c.base.home(c.homes[2], 2, 1)
	c.base.home(c.homes[3], 3, 1)
	c.base.road(1, c.ring[0], c.ring[1], c.ring[2])
	return c
}

func (c cardTable) hold(p *layout, change func(fields), cards ...string) *rulebookGame {
	g := c.table.fork()
	g.lay(p, func(s fields) {
		s["serial"] = 99
		holdCards(s, 1, cards...)
		if change != nil {
			change(s)
		}
	})
	g.roll(1, 2, 6)
	return g
}

func (g *rulebookGame) play(card string) {
	g.Helper()
	g.must(text([]any{"progress-play", card}))
}

// checklist: progress.01 progress.10 progress.11 progress.13 progress.14 science.01 effects.10
func TestRulebookProgressDecks(t *testing.T) {
	c := newCardTable(t)
	raw, err := c.table.session.Run("progress-catalog", "null")
	if err != nil {
		t.Fatal(err)
	}
	copies := map[string][]string{}
	for _, row := range strings.Split(strings.Trim(raw, "[]"), "],[") {
		f := strings.Split(strings.ReplaceAll(row, `"`, ""), ",")
		copies[f[2]] = append(copies[f[2]], f[3])
	}
	// Ten kinds in science, nine in politics, six in trade, 18 cards each.
	for deck, want := range map[string]string{"science": "1122222222", "politics": "122222223", "commerce": "222246"} {
		got := slices.Clone(copies[deck])
		slices.Sort(got)
		if strings.Join(got, "") != want {
			t.Fatal(deck, got)
		}
	}
	for track, raw := range c.table.state()["progress"].(fields)["decks"].([]any) {
		if len(raw.([]any)) != 18 {
			t.Fatal("deck", track, raw)
		}
	}
	// Only the dice card is played before the roll, and only then.
	g := c.hold(c.base, nil, "dialwright", "catchment", "mustering-call", "mustering-call", "roving-levy")
	if got := g.menu("progress-play"); !sameMoves(got, []string{`["progress-play","catchment"]`, `["progress-play","mustering-call"]`}) {
		t.Fatal("cards after the roll, before the first attack", got)
	}
	// Any number in one turn, also without a benefit; each goes under its deck.
	for _, card := range []string{"mustering-call", "mustering-call", "catchment"} {
		g.play(card)
	}
	decks := g.state()["progress"].(fields)["decks"].([]any)
	if len(decks[0].([]any)) != 19 || len(decks[1].([]any)) != 20 || wholes(g.state()["cards"])[1] != 2 {
		t.Fatal("played cards", len(decks[0].([]any)), len(decks[1].([]any)), g.state()["cards"])
	}
	g = c.table.fork()
	g.lay(c.base, func(s fields) {
		holdCards(s, 1, "dialwright")
		s["before"], s["menu"] = true, []any{[]any{"wait"}, []any{"progress-play", "dialwright"}}
	})
	g.play("dialwright")
	g.must(`["progress-die",5]`)
	g.must(`["progress-die",3]`)
	g.roll(1, 1, 2)
	if !slices.Equal(wholes(g.state()["dice"]), []int{5, 3, 2}) || whole(g.state()["die"]) != 8 {
		t.Fatal("chosen dice", g.state()["dice"])
	}
}

// checklist: science.02 science.03 science.04 science.05 science.06 science.07 science.08 science.09 effects.01 effects.02 effects.03
func TestRulebookScienceCards(t *testing.T) {
	c := newCardTable(t)
	g := c.hold(c.base, func(s fields) { give(s, 1, 0, 0, 0, 0, 0, 0, 1) }, "hoistwright")
	g.play("hoistwright")
	if got := g.menu("improve"); len(got) != 3 {
		t.Fatal("first levels for nothing", got)
	}
	g.must(`["improve",1,1]`)
	if got := g.menu("improve"); !slices.Equal(got, []string{`["improve",0,1]`}) || g.hand(1)[paper] != 1 {
		t.Fatal("one discount", got, g.hand(1))
	}
	g = c.hold(c.base, nil, "bastion-works")
	g.play("bastion-works")
	g.must(text([]any{"progress-wall", c.homes[0]}))
	if wholes(g.state()["walls"])[c.homes[0]] != 1 || len(g.menu("wall")) != 0 {
		t.Fatal("free wall", g.state()["walls"])
	}
	// Swap two numbers anywhere, never 2, 6, 8 or 12. The robber stays.
	numbers := []int{2, 3, 4, 5, 6, 8, 9, 10, 11, 12}
	g = c.hold(c.base, func(s fields) {
		s["robberOnline"], s["robber"] = true, 1
		for i, n := range numbers {
			s["terrain"].([]any)[i].([]any)[1] = n
		}
	}, "contour-survey")
	before := g.state()["terrain"].([]any)
	g.play("contour-survey")
	want := []string{`["progress-pass"]`}
	for i, raw := range before {
		if row := wholes(raw); row[0] >= 0 && slices.Contains([]int{3, 4, 5, 9, 10, 11}, row[1]) {
			want = append(want, text([]any{"progress-number", i}))
		}
	}
	if got := g.menu(); !sameMoves(got, want) {
		t.Fatal("numbers to swap", got, want)
	}
	g.must(`["progress-number",1]`)
	g.must(`["progress-number",6]`)
	after := g.state()["terrain"].([]any)
	if wholes(after[1])[1] != 9 || wholes(after[6])[1] != 3 || wholes(after[1])[0] != wholes(before[1])[0] || whole(g.state()["robber"]) != 1 {
		t.Fatal("swapped", after, g.state()["robber"])
	}
	for card, kind := range map[string]int{"catchment": grain, "quarry-charter": stone} {
		p, tiles := newLayout(), 0
		p.home(c.homes[1], 2, 1)
		p.home(c.homes[3], 3, 1)
		// Two homes on one tile count it once.
		tile := slices.IndexFunc(c.table.state()["terrain"].([]any), func(raw any) bool { return wholes(raw)[0] == kind })
		p.home(c.tiles[tile][0], 1, 1)
		p.home(c.tiles[tile][2], 1, 2)
		for i, around := range c.tiles {
			if wholes(c.table.state()["terrain"].([]any)[i])[0] == kind &&
				slices.ContainsFunc(around, func(v int) bool { return p.owner[v] == 1 }) {
				tiles++
			}
		}
		for _, held := range []int{0, 18} {
			g = c.hold(p, func(s fields) {
				hand := cardsOf(kind, held)
				give(s, 2, hand[:]...)
			}, card)
			g.play(card)
			if got := g.hand(1)[kind]; got != min(2*tiles, 19-held) {
				t.Fatal(card, "beside", tiles, "tiles with", held, "held gave", got)
			}
		}
	}
	p := *c.base
	p.home(c.homes[4], 1, 1)
	g = c.hold(&p, func(s fields) { give(s, 1, 0, 5, 0, 0, 3) }, "ward-clinic")
	g.play("ward-clinic")
	g.must(text([]any{"city", c.homes[4]}))
	if g.hand(1)[stone] != 3 || g.hand(1)[grain] != 2 {
		t.Fatal("cheap city", g.hand(1))
	}
	for _, stock := range []int{5, 1} {
		g = c.hold(c.base, func(s fields) { s["stock"].([]any)[1] = stock }, "paver-crews")
		g.play("paver-crews")
		for g.phase() != "" {
			g.must(`["progress-build"`)
		}
		if got := len(g.state()["roads"].([]any)); got != 2+min(2, stock) || total(g.hand(1)) != 0 {
			t.Fatal("free roads with", stock, "left", got)
		}
	}
	// Knight 1 rose already this turn, knight 4 needs politics three. That
	// leaves knight 2, and only while a piece of rank two is free.
	for _, strong := range []int{0, 1} {
		p = *c.base
		p.post(c.ring[0], 1, 1, 1)
		p.post(c.ring[1], 1, 2, 1)
		if strong == 1 {
			p.post(c.ring[2], 1, 4, 2)
		}
		g = c.hold(&p, func(s fields) { give(s, 1, plenty...) }, "forge-tutors")
		g.must(text([]any{"promote", c.ring[0], 1}))
		before := g.hand(1)
		g.play("forge-tutors")
		if strong == 1 {
			if g.phase() != "" || len(g.menu("progress-promote")) != 0 {
				t.Fatal("a third knight of rank two", g.menu())
			}
			continue
		}
		if got := g.menu("progress-promote"); !slices.Equal(got, []string{text([]any{"progress-promote", c.ring[1], 2})}) {
			t.Fatal("free promotions", got)
		}
		if g.must(`["progress-promote"`); !slices.Equal(g.hand(1), before) {
			t.Fatal("the promotion was paid", g.hand(1), before)
		}
	}
}

// checklist: commerce.01 commerce.02 commerce.03 commerce.04 commerce.05 commerce.06 effects.04 effects.05 effects.06
func TestRulebookTradeCards(t *testing.T) {
	c := newCardTable(t)
	rivals := func(s fields) {
		give(s, 1, 3, 0, 1)
		give(s, 2, 3, 0, 0, 0, 1, 0, 2, 0, 1)
		give(s, 3, 1)
	}
	// One resource for a commodity of the rival's choice, once per rival and
	// at any time of the turn. Nothing changes hands without a commodity.
	g := c.hold(c.base, rivals, "quayside-barter")
	g.play("quayside-barter")
	g.must(text([]any{"progress-offer", 2, wood}))
	if got := g.menu(); g.turn() != 2 || !sameMoves(got, []string{text([]any{"progress-reply", paper, wood}), text([]any{"progress-reply", cloth, wood})}) {
		t.Fatal("the rival chooses", g.turn(), got)
	}
	g.must(text([]any{"progress-reply", cloth, wood}))
	if g.hand(1)[cloth] != 1 || g.hand(1)[wood] != 2 || g.hand(2)[wood] != 4 || g.hand(2)[cloth] != 0 {
		t.Fatal("barter", g.hand(1), g.hand(2))
	}
	g.must(`["progress-later"]`)
	if g.phase() != "" || len(g.menu("road")) == 0 {
		t.Fatal("no build between two offers", g.menu())
	}
	g.must(`["road"`)
	g.must(`["progress-barter"]`)
	if got := g.menu("progress-offer"); !sameMoves(got, []string{text([]any{"progress-offer", 3, wood})}) {
		t.Fatal("each rival once", got)
	}
	g.must(`["progress-offer",3`)
	g.must(`["progress-pass"]`)
	if g.hand(1)[wood] != 1 || g.hand(3)[wood] != 1 || g.turn() != 1 {
		t.Fatal("paid for nothing", g.hand(1), g.hand(3))
	}
	// Look at the hand of a player with more points and take two cards.
	g = c.hold(c.base, rivals, "tithe-audit")
	g.play("tithe-audit")
	if got := g.menu(); !sameMoves(got, []string{`["progress-pass"]`, `["progress-seat",2]`}) {
		t.Fatal("players with more points", got)
	}
	g.must(`["progress-seat",2]`)
	g.must(text([]any{"progress-take", paper, 2}))
	g.must(text([]any{"progress-take", paper, 1}))
	if g.phase() != "" || g.hand(1)[paper] != 2 || g.hand(2)[paper] != 0 {
		t.Fatal("two cards", g.hand(1), g.hand(2))
	}
	g = c.hold(c.base, rivals, "bulk-requisition")
	g.play("bulk-requisition")
	g.must(text([]any{"progress-kind", wood}))
	if g.hand(1)[wood] != 6 || g.hand(2)[wood] != 1 || g.hand(3)[wood] != 0 {
		t.Fatal("two of a resource from each", g.hand(1), g.hand(2), g.hand(3))
	}
	g = c.hold(c.base, rivals, "guild-requisition")
	g.play("guild-requisition")
	g.must(text([]any{"progress-kind", paper}))
	if g.hand(1)[paper] != 1 || g.hand(2)[paper] != 1 {
		t.Fatal("one of a commodity from each", g.hand(1), g.hand(2))
	}
	g = c.hold(c.base, func(s fields) { give(s, 1, 0, 0, 0, 0, 0, 0, 0, 0, 4) }, "convoy-license")
	g.play("convoy-license")
	g.must(text([]any{"progress-kind", cloth}))
	for range 2 {
		if err := g.bank(cardsOf(cloth, 2), cardsOf(grain, 1)); err != nil {
			t.Fatal("two for one all turn", err)
		}
	}
	g.must(`["wait"]`)
	for g.turn() != 1 {
		g.must(`["wait"]`)
		if g.state()["before"] != true && whole(g.state()["die"]) == 0 {
			g.roll(1, 1, 6)
			g.must(`["wait"]`)
		}
	}
	if rate := wholes(g.state()["market"].(fields)["rates"])[cloth]; rate == 2 {
		t.Fatal("the licence outlives its turn")
	}
	g = c.hold(c.base, nil, "market-steward")
	g.play("market-steward")
	if g.must(`["progress-merchant"`); whole(g.state()["merchantSeat"]) != 1 {
		t.Fatal("merchant", g.state()["merchantSeat"])
	}
}

// checklist: politics.01 politics.02 politics.03 politics.04 politics.05 politics.06 politics.07 politics.09
// checklist: effects.07 effects.08 effects.09 effects.11 effects.12 effects.13 effects.14 effects.15 effects.16 progress.06
func TestRulebookPoliticsCards(t *testing.T) {
	c := newCardTable(t)
	ring := c.ring
	// An open road ends beside none of its owner's roads, homes and knights.
	p := *c.base
	p.roads = map[[2]int]int{}
	p.road(1, ring[0], ring[1], ring[2])
	p.road(2, ring[3], ring[4])
	p.post(ring[3], 2, 1, 1)
	p.post(ring[0], 1, 2, 1)
	g := c.hold(&p, nil, "right-of-way")
	g.play("right-of-way")
	mine, theirs := side(ring[1], ring[2]), side(ring[3], ring[4])
	want := []string{`["progress-pass"]`, text([]any{"progress-remove", mine[0], mine[1]}), text([]any{"progress-remove", theirs[0], theirs[1]})}
	if got := g.menu(); !sameMoves(got, want) {
		t.Fatal("open roads", got, want)
	}
	h := g.fork()
	h.must(want[2])
	if h.phase() != "" || wholes(h.state()["stock"])[2] != 14 || len(h.state()["roads"].([]any)) != 2 {
		t.Fatal("a rival road goes back to its owner", h.phase(), h.state()["stock"])
	}
	g.must(want[1])
	if g.phase() != "road" {
		t.Fatal("an own road may be built again", g.phase())
	}
	if g.must(`["progress-build"`); len(g.state()["roads"].([]any)) != 3 || total(g.hand(1)) != 0 {
		t.Fatal("free road", g.state()["roads"])
	}
	// All knights become ready, but rest until the next turn.
	p = *c.base
	p.post(ring[0], 1, 1, 1)
	p.post(ring[2], 1, 2, 2)
	g = c.hold(&p, nil, "mustering-call")
	g.play("mustering-call")
	if len(g.ready()) != 2 || len(g.menu("move")) != 0 {
		t.Fatal("mustered", g.ready(), g.menu("move"))
	}
	// A shown point card stays with its owner.
	g = c.hold(c.base, func(s fields) {
		holdCards(s, 2, "catchment", "hoistwright")
		s["revealed"].([]any)[2] = []string{"guild-archive"}
	}, "quiet-inquiry")
	g.play("quiet-inquiry")
	g.must(`["progress-seat",2]`)
	if got := g.menu(); !sameMoves(got, []string{`["progress-pass"]`, `["progress-take-card","catchment",1]`, `["progress-take-card","hoistwright",1]`}) {
		t.Fatal("cards to take", got)
	}
	g.must(`["progress-take-card","hoistwright"`)
	if !slices.Equal(wholes(g.state()["cards"]), []int{0, 1, 1, 0}) || len(g.menu("progress-play")) != 1 {
		t.Fatal("taken card", g.state()["cards"], g.menu("progress-play"))
	}
	// A rival knight at an own road must go, without the help of a knight.
	p = *c.base
	p.roads = map[[2]int]int{}
	p.road(1, ring[0], ring[1])
	p.road(2, ring[1], ring[2])
	p.post(ring[1], 2, 1, 3)
	g = c.hold(&p, func(s fields) { s["progress"].(fields)["active"] = fields{"1": true} }, "border-writ")
	g.play("border-writ")
	g.must(text([]any{"progress-displace", ring[1], 1}))
	if got := g.menu(); g.turn() != 2 || !slices.Equal(got, []string{text([]any{"progress-retreat", ring[2]})}) {
		t.Fatal("retreat", g.turn(), got)
	}
	if g.must("["); g.ready()["1"] == nil || g.turn() != 1 {
		t.Fatal("readiness after the retreat", g.ready())
	}
	debt := func(card, move string, change func(fields)) *rulebookGame {
		g := c.hold(c.base, change, card)
		g.play(card)
		for g.phase() != "" {
			if g.turn() == 1 {
				t.Fatal(card, "asks its player")
			}
			g.must(move)
		}
		return g
	}
	// Seat one has two points, seat two three and seat three one.
	g = debt("seizure-order", `["progress-give"`, func(s fields) {
		give(s, 1, 9)
		give(s, 2, 4, 0, 0, 0, 0, 0, 3)
		give(s, 3, 5)
	})
	if total(g.hand(1)) != 9 || total(g.hand(2)) != 4 || total(g.hand(3)) != 5 {
		t.Fatal("half of the hands of players with as many points", g.hand(1), g.hand(2), g.hand(3))
	}
	// As many points are enough for the seizure, not for the feast.
	equal := *c.base
	equal.level[c.homes[3]] = 2
	for card, want := range map[string]int{"seizure-order": 3, "tribute-feast": 5} {
		g = c.hold(&equal, func(s fields) { give(s, 3, 5) }, card)
		g.play(card)
		for g.phase() != "" {
			g.must(`["progress-give"`)
		}
		if total(g.hand(3)) != want {
			t.Fatal(card, "with equal points", g.hand(3))
		}
	}
	for _, held := range []int{4, 1, 0} {
		g = debt("tribute-feast", `["progress-give"`, func(s fields) {
			give(s, 2, held)
			give(s, 3, 5)
		})
		if total(g.hand(1)) != min(2, held) || total(g.hand(3)) != 5 {
			t.Fatal("two cards from players with more points", held, g.hand(1), g.hand(3))
		}
	}
	// The robber takes one card from everybody with a home at the new tile.
	p = *newLayout()
	tile := c.tiles[0]
	p.home(tile[0], 2, 1)
	p.home(tile[2], 2, 1)
	p.home(tile[4], 3, 1)
	p.home(c.ring[0], 1, 1)
	g = c.hold(&p, func(s fields) {
		s["robberOnline"], s["robber"] = true, 9
		give(s, 2, 3)
		give(s, 3, 0, 0, 0, 0, 0, 0, 3)
	}, "roving-levy")
	g.play("roving-levy")
	g.must(`["progress-robber",0]`)
	for g.phase() != "" {
		g.must("[")
	}
	if total(g.hand(1)) != 2 || total(g.hand(2)) != 2 || total(g.hand(3)) != 2 || whole(g.state()["robber"]) != 0 {
		t.Fatal("one card from each owner", g.hand(1), g.hand(2), g.hand(3))
	}
	// The rival gives up a knight of its choice. Mine takes its rank and state,
	// even rank three without the politics for it.
	for _, active := range []bool{true, false} {
		p = *c.base
		p.post(ring[4], 2, 1, 3)
		p.post(ring[5], 2, 2, 1)
		g = c.hold(&p, func(s fields) {
			if active {
				s["progress"].(fields)["active"] = fields{"1": true}
			}
		}, "pledge-levy")
		g.play("pledge-levy")
		g.must(`["progress-seat",2]`)
		if got := g.menu(); g.turn() != 2 || len(got) != 2 {
			t.Fatal("the rival chooses the knight", g.turn(), got)
		}
		g.must(text([]any{"progress-knight", ring[4], 1}))
		ranks := map[string]bool{}
		for _, m := range g.menu("progress-replace") {
			var v, rank int
			scan(t, m, &v, &rank)
			ranks[fmt.Sprint(rank)] = true
		}
		if len(ranks) != 3 || !slices.Contains(g.menu(), `["progress-pass"]`) {
			t.Fatal("ranks to place", g.menu())
		}
		h := g.fork()
		h.must(`["progress-pass"]`)
		if strings.Contains(text(h.state()["sites"]), "[[1,3]]") {
			t.Fatal("the removed knight came back")
		}
		g.must(text([]any{"progress-replace", ring[1], 3}))
		if site := g.state()["sites"].([]any)[ring[1]].([]any); whole(site[0]) != 1 || whole(site[2].([]any)[0].([]any)[1]) != 3 || (len(g.ready()) == 1) != active {
			t.Fatal("my knight", site, g.ready(), active)
		}
	}
}

// checklist: robber.03 discard.09 progress.07 defence.08 active.03 effects.13 science.02 science.06
func TestRulebookSequences(t *testing.T) {
	c := newCardTable(t)
	// The first attack and a seven in one roll: the attack, the discards and
	// then the robber, which is on the island by now.
	g := c.table.fork()
	g.lay(c.base, func(s fields) {
		s["barbarians"], s["goal"] = 6, 30
		give(s, 2, 9)
	})
	g.roll(3, 4, 6)
	g.must(`["progress-pillage"`)
	g.must(`["progress-pillage"`)
	for owed := 4; owed > 0; owed-- {
		if g.turn() != 2 || whole(g.state()["discard"]) != owed {
			t.Fatal("discard after the attack", g.turn(), g.state()["discard"])
		}
		g.must(`["discard",0]`)
	}
	if g.phase() != "robber-seven" || g.turn() != 1 || len(g.menu()) != 18 {
		t.Fatal("robber after the attack", g.phase(), g.turn(), g.menu())
	}
	// A prize beyond four cards: only the player on turn may keep it for now.
	p := *c.base
	p.post(c.ring[0], 1, 1, 1)
	p.post(c.ring[2], 3, 3, 1)
	p.post(c.ring[4], 2, 2, 1)
	g = c.table.fork()
	g.lay(&p, func(s fields) {
		s["barbarians"], s["goal"] = 6, 30
		s["progress"].(fields)["active"] = fields{"1": true, "2": true, "3": true}
		s["progress"].(fields)["decks"].([]any)[0] = []int{0, 0, 0}
		for seat := 1; seat <= 3; seat++ {
			holdCards(s, seat, "catchment", "catchment", "hoistwright", "hoistwright")
		}
	})
	g.roll(1, 2, 6)
	g.must(`["progress-reward",0]`)
	for _, seat := range []int{2, 3} {
		if g.turn() != seat {
			t.Fatal("prize of seat", seat, g.turn())
		}
		g.must(`["progress-reward",0]`)
		if g.phase() != "discard" || g.turn() != seat {
			t.Fatal("the fifth card of seat", seat, g.phase(), g.turn())
		}
		g.must(`["progress-discard"`)
	}
	if g.phase() != "" || !slices.Equal(wholes(g.state()["cards"]), []int{0, 5, 4, 4}) {
		t.Fatal("cards after the prizes", g.phase(), g.state()["cards"])
	}
	// A knight that the levy placed ready was not ready when the turn began.
	p = *c.base
	p.post(c.ring[4], 2, 1, 3)
	g = c.hold(&p, func(s fields) { s["progress"].(fields)["active"] = fields{"1": true} }, "pledge-levy")
	g.play("pledge-levy")
	g.must(`["progress-seat",2]`)
	if g.turn() == 2 {
		g.must(`["progress-knight"`)
	}
	g.must(text([]any{"progress-replace", c.ring[1], 3}))
	if len(g.ready()) != 1 || len(g.menu("move", "displace", "chase")) != 0 {
		t.Fatal("the placed knight acts at once", g.ready(), g.menu())
	}
	// Two cards of a kind, each used before the next, give two discounts.
	g = c.hold(c.base, func(s fields) { give(s, 1, 0, 0, 0, 0, 0, 0, 1) }, "hoistwright", "hoistwright")
	for level := 1; level <= 2; level++ {
		g.play("hoistwright")
		g.must(text([]any{"improve", 0, level}))
	}
	if g.hand(1)[paper] != 0 {
		t.Fatal("two cheap improvements", g.hand(1))
	}
	p = *c.base
	p.home(c.homes[4], 1, 1)
	p.home(c.ring[4], 1, 1)
	g = c.hold(&p, func(s fields) { give(s, 1, 0, 4, 0, 0, 2) }, "ward-clinic", "ward-clinic")
	for range 2 {
		g.play("ward-clinic")
		g.must(`["city"`)
	}
	if total(g.hand(1)) != 0 {
		t.Fatal("two cheap cities", g.hand(1))
	}
	// Both cards first and the purchases afterwards change nothing.
	g = c.hold(c.base, func(s fields) { give(s, 1, 0, 0, 0, 0, 0, 0, 1) }, "hoistwright", "hoistwright")
	g.play("hoistwright")
	g.play("hoistwright")
	g.must(text([]any{"improve", 0, 1}))
	if g.hand(1)[paper] != 1 {
		t.Fatal("two copies on one improvement", g.hand(1))
	}
	if g.must(text([]any{"improve", 0, 2})); g.hand(1)[paper] != 0 {
		t.Fatal("the second copy was lost", g.hand(1))
	}
	g = c.hold(&p, func(s fields) { give(s, 1, 0, 4, 0, 0, 2) }, "ward-clinic", "ward-clinic")
	g.play("ward-clinic")
	g.play("ward-clinic")
	g.must(`["city"`)
	if g.must(`["city"`); total(g.hand(1)) != 0 {
		t.Fatal("the second cheap city", g.hand(1))
	}
}
