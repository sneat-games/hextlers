package match

import (
	"maps"
	"slices"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

// RuleEvent is one thing a house rule did, recorded by the game. Text is the
// author's label.
type RuleEvent struct {
	Turn, Seat int
	Rule, Text string
}

// RuleStat counts, for each seat, the turns in which a rule did something and
// in how many of them that seat held a port. Seat zero is unused.
type RuleStat struct {
	Rule, Text  string
	Turns, Held []int
}

type ruleNote struct {
	Rule, Moment string
	Turn, Seat   int
}

type ruleCount struct{ Turns, Held []int }

// RuleStats adds the labels to the counts of a committed position.
// specscore:implements feature/house-rules#req:record
func (t *Table) RuleStats() []RuleStat {
	var out []RuleStat
	for _, rule := range t.rules {
		for _, moment := range slices.Sorted(maps.Keys(rule.Records)) {
			n := t.pos.RuleStats[rule.ID][moment]
			out = append(out, RuleStat{rule.ID, rule.Records[moment].Stat, n.Turns, n.Held})
		}
	}
	return out
}

// RuleEvents lists every event of the game so far.
func (t *Table) RuleEvents() []RuleEvent { return slices.Clone(t.events) }

func (t *Table) noteRules() {
	for _, note := range t.pos.RuleEvents {
		for _, rule := range t.rules {
			if rule.ID == note.Rule {
				t.events = append(slices.Clip(t.events), RuleEvent{note.Turn, note.Seat, note.Rule, rule.Records[note.Moment].Event})
			}
		}
	}
}

// The adapter passes each rule named facts and checks the answer.
// specscore:implements feature/house-rules#req:load
func bindRules(selected []packs.HouseRule) (*starlark.List, error) {
	list := starlark.NewList(nil)
	for _, rule := range selected {
		_, functions, err := rule.Hooks(100000)
		if err != nil {
			return nil, err
		}
		hooks := starlark.NewDict(1 + len(functions))
		_ = hooks.SetKey(starlark.String("id"), starlark.String(rule.ID))
		for moment, fn := range functions {
			_ = hooks.SetKey(starlark.String(moment), fn)
		}
		_ = list.Append(hooks)
	}
	list.Freeze()
	return list, nil
}
