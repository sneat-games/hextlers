package packs

import (
	"fmt"
	"slices"

	"github.com/sneat-games/hextlers/engine"
)

type Availability struct {
	Action    string `json:"action"`
	Rule      string `json:"rule"`
	Available bool   `json:"available"`
	Reason    string `json:"reason,omitempty"`
}

// specscore:implements feature/rule-composition#req:discovery
// Discover projects a pure transition. It discards the next slot and events.
func (s Selection) Discover(action string, args []string) ([]Availability, error) {
	b, ok := s.active[action]
	if !ok {
		return []Availability{}, nil
	}
	out, err := s.Execute(action, args)
	if err != nil {
		return nil, err
	}
	a := Availability{Action: action, Rule: b.Rule, Available: out.Decision == b.Action.Accept}
	if !a.Available {
		a.Reason = out.Decision
	}
	return []Availability{a}, nil
}

// Execute checks the selected vocabulary before handing a value snapshot to
// the host. A valid but prohibited move is a decision, not a command error.
func (s Selection) Execute(action string, args []string) (engine.Result, error) {
	b, ok := s.active[action]
	if !ok {
		return engine.Result{}, fmt.Errorf("unknown action %q", action)
	}
	if len(args) != len(b.Action.Inputs)+1 {
		return engine.Result{}, fmt.Errorf("%s: expected %d facts and slot", action, len(b.Action.Inputs))
	}
	for i, domain := range b.Action.Inputs {
		if !slices.Contains(domain, args[i]) {
			return engine.Result{}, fmt.Errorf("argument %d: expected one of %v", i+1, domain)
		}
	}
	slot := len(args) - 1
	return engine.Apply(b.rule(), engine.Slot(args[slot]), args[:slot])
}

// Count is scoped to the winning rules of this selection. Always replay an
// event stream with its original selection.
func (s Selection) Count(metric string, events []engine.Event) int {
	n := 0
	for _, e := range events {
		for _, b := range s.active {
			if b.Action.Metric == metric && b.Rule == e.Rule && b.Action.Event == e.Kind {
				n++
			}
		}
	}
	return n
}
