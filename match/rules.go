package match

import (
	"fmt"
	"maps"
	"slices"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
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

// ruleStats adds the labels to the counts of a committed position.
// specscore:implements feature/house-rules#req:record
func (t *Table) ruleStats() []RuleStat {
	var out []RuleStat
	for _, rule := range t.rules {
		for _, moment := range slices.Sorted(maps.Keys(rule.Records)) {
			n := t.pos.RuleStats[rule.ID][moment]
			out = append(out, RuleStat{rule.ID, rule.Records[moment].Stat, n.Turns, n.Held})
		}
	}
	return out
}

// noteRules keeps the 16 latest events for the log.
func (t *Table) noteRules() {
	for _, note := range t.pos.RuleEvents {
		for _, rule := range t.rules {
			if rule.ID == note.Rule {
				t.events = append(slices.Clip(t.events), RuleEvent{note.Turn, note.Seat, note.Rule, rule.Records[note.Moment].Event})
			}
		}
	}
	t.events = t.events[max(0, len(t.events)-16):]
}

// Each rule compiles by itself, without I/O, host globals or a loader. Standard
// passes it named facts and checks the answer.
// specscore:implements feature/house-rules#req:load
func bindRules(selected []packs.HouseRule) (*starlark.List, error) {
	list := starlark.NewList(nil)
	for _, rule := range selected {
		program, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread(100000), rule.ID, rule.Source, nil)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", rule.ID, err)
		}
		hooks := starlark.NewDict(1 + len(rule.Records))
		_ = hooks.SetKey(starlark.String("id"), starlark.String(rule.ID))
		for moment := range rule.Records {
			fn, ok := program[moment].(*starlark.Function)
			if !ok || !positionalHook(fn, 1) {
				return nil, fmt.Errorf("%s: its manifest records %q, so define %s(facts)", rule.ID, moment, moment)
			}
			_ = hooks.SetKey(starlark.String(moment), fn)
		}
		_ = list.Append(hooks)
	}
	list.Freeze()
	return list, nil
}
