// Package engine commits one-slot actions from trusted, embedded packs.
// It deliberately provides no API for loading third-party code.
package engine

import (
	"fmt"
	"slices"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

type Slot string

const (
	Ready Slot = "ready"
	Spent Slot = "spent"
)

type Rule struct {
	ID, Source, Accept, Event string
	Reject                    []string
}

type Event struct {
	Rule  string   `json:"rule"`
	Kind  string   `json:"kind"`
	Facts []string `json:"facts"`
}

type Result struct {
	Decision string  `json:"decision"`
	Slot     Slot    `json:"slot"`
	Events   []Event `json:"events"`
}

// Apply takes values, never a pointer to live state. Even on errors a caller
// gets back the unchanged slot and no events.
// specscore:implements feature/conquestor-attack#req:check
func Apply(rule Rule, slot Slot, facts []string) (Result, error) {
	out := Result{Slot: slot, Events: []Event{}}
	if slot == Spent {
		out.Decision = "spent"
		return out, nil
	}
	if slot != Ready || rule.ID == "" || rule.Event == "" || rule.Accept == "" || rule.Accept == "spent" ||
		slices.Contains(rule.Reject, "spent") || slices.Contains(rule.Reject, rule.Accept) {
		return out, fmt.Errorf("invalid slot or action definition")
	}
	thread := &starlark.Thread{Name: rule.ID, Print: func(t *starlark.Thread, _ string) { t.Cancel("print disabled") }}
	thread.SetMaxExecutionSteps(10000)
	// No Load callback or predeclared host functions. The same budget covers
	// initialisation and evaluation. Step limits do not bound allocation.
	globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread, rule.ID, rule.Source, nil)
	if err != nil {
		return out, err
	}
	fn, ok := globals["propose"].(*starlark.Function)
	if !ok {
		return out, fmt.Errorf("%s: expected propose function", rule.ID)
	}
	args := make(starlark.Tuple, len(facts))
	for i, f := range facts {
		args[i] = starlark.String(f)
	}
	value, err := starlark.Call(thread, fn, args, nil)
	if err != nil {
		return out, err
	}
	decision, ok := starlark.AsString(value)
	if !ok || (decision != rule.Accept && !slices.Contains(rule.Reject, decision)) {
		return out, fmt.Errorf("%s: invalid proposal", rule.ID)
	}
	out.Decision = decision
	if decision == rule.Accept {
		out.Slot = Spent
		out.Events = append(out.Events, Event{Rule: rule.ID, Kind: rule.Event, Facts: slices.Clone(facts)})
	}
	return out, nil
}
