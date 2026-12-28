package match

import (
	"bytes"
	"errors"
	"maps"
	"slices"

	"github.com/sneat-games/hextlers/packs"
	starjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
)

var errCardTransition = errors.New("card call does not match the live progress transition")

type cardPhase struct{ card, phase string }
type cardReveal struct {
	seat int
	card string
}

type cardBinding struct {
	cardPhase
	actor, seat int
	move        starlark.Value
	targets     *starlark.List
}

// Track the accepted move, current phase and public reveals independently of
// the effect's command. Eligibility and fact selection belong to the trusted
// authority provider. Run the SDK only after matching the live transition.
type cardWitness struct {
	op       string
	step     cardBinding
	revealed map[cardReveal]int
	applied  map[cardPhase]int
	drawn    map[cardReveal]int
}

func watchCardProgress(policy *packs.CardPolicy, state *starlark.Dict, op string, arg starlark.Value) *cardWitness {
	if state == nil {
		return nil
	}
	w := &cardWitness{op: op, revealed: cardReveals(state), applied: map[cardPhase]int{}, drawn: map[cardReveal]int{}}
	if op != "step" {
		return w
	}
	args, ok := arg.(*starlark.List)
	if !ok || args.Len() != 2 {
		return w
	}
	move := args.Index(0)
	card, phase := progressText(state, "progressPlayed"), progressText(state, "progressPhase")
	if !policy.HasPhase(card, phase) {
		choice, ok := move.(*starlark.List)
		if !ok || choice.Len() != 2 || choice.Index(0) != starlark.String("progress-play") {
			return w
		}
		card, _ = starlark.AsString(choice.Index(1))
		phase = "play"
	}
	// The normalized move is the authority's original command for this hook.
	move.Freeze()
	w.step = liveCardBinding(state, cardPhase{card, phase}, move)
	return w
}

func liveCardBinding(state *starlark.Dict, phase cardPhase, move starlark.Value) cardBinding {
	progress, _ := stateField(state, "progress").(*starlark.Dict)
	return cardBinding{cardPhase: phase, actor: progressSeat(progress, "owner"), seat: progressSeat(state, "p"), move: move}
}

func (b *cardBinding) resolveTargets(t *starlark.Thread, resolver *starlark.Function, state *starlark.Dict) error {
	snapshot, err := copyCardState(t, state)
	if err != nil {
		return errCardTransition
	}
	snapshot.Freeze()
	value, err := starlark.Call(t, resolver, starlark.Tuple{snapshot, starlark.String(b.phase), starlark.MakeInt(b.actor)}, nil)
	targets, ok := value.(*starlark.List)
	if err != nil || !ok {
		return errCardTransition
	}
	b.targets = starlark.NewList(slices.Collect(starlark.Elements(targets)))
	return nil
}

func copyCardState(t *starlark.Thread, state *starlark.Dict) (starlark.Value, error) {
	data, err := encodeCardValue(t, state)
	if err != nil {
		return nil, err
	}
	return starlark.Call(t, starjson.Module.Members["decode"], starlark.Tuple{starlark.String(data)}, nil)
}

func (w *cardWitness) authorize(t *starlark.Thread, policy *packs.CardPolicy, resolver *starlark.Function, state *starlark.Dict, call cardCall) error {
	if w == nil {
		return errCardTransition
	}
	if call.phase == "draw" {
		// The provider consumes a queued draw before invoking the runner.
		// Require a factless policy and verify its seat against the reveal delta.
		binding := cardBinding{cardPhase: call.cardPhase, actor: call.audience.Actor, seat: call.audience.Actor,
			move: starlark.None, targets: starlark.NewList(nil)}
		if (w.op != "step" && w.op != "roll") || !w.finishedStep() || !policy.IsFactlessReveal(call.card) || !binding.matches(t, state, call) {
			return errCardTransition
		}
		return nil
	}
	if w.step.phase != "" && call.cardPhase == w.step.cardPhase && w.applied[call.cardPhase] == 0 {
		live := liveCardBinding(state, w.step.cardPhase, w.step.move)
		if live.actor != w.step.actor || live.seat != w.step.seat || !w.step.matches(t, state, call) ||
			(w.step.phase != "play" && (progressText(state, "progressPhase") != w.step.phase || progressText(state, "progressPlayed") != w.step.card)) {
			return errCardTransition
		}
		return nil
	}
	phase := progressText(state, "progressPhase")
	menu := cardPhase{progressText(state, "progressPlayed"), phase + "-menu"}
	if phase == "" || !slices.Contains([]string{"roll", "step", "end", "seven"}, w.op) || call.cardPhase != menu ||
		w.applied[menu] != 0 || !w.finishedStep() || !policy.HasPhase(menu.card, menu.phase) {
		return errCardTransition
	}
	binding := liveCardBinding(state, menu, starlark.None)
	if !binding.matchesAudience(state, call) || binding.resolveTargets(t, resolver, state) != nil || !binding.matches(t, state, call) {
		return errCardTransition
	}
	return nil
}

func (b cardBinding) matches(t *starlark.Thread, state *starlark.Dict, call cardCall) bool {
	if !b.matchesAudience(state, call) {
		return false
	}
	command, ok := call.command.(*starlark.Dict)
	return ok && command.Len() == 4 && progressSeat(command, "actor") == b.actor && progressSeat(command, "seat") == b.seat &&
		cardValueEqual(t, stateField(command, "move"), b.move) && cardValueEqual(t, call.targets, b.targets) &&
		cardValueEqual(t, stateField(command, "targets"), b.targets)
}

func (b cardBinding) matchesAudience(state *starlark.Dict, call cardCall) bool {
	responder := 0
	if b.seat != b.actor {
		responder = b.seat
	}
	return b.actor == call.audience.Actor && responder == call.audience.Responder && livingCardSeat(state, b.actor) && livingCardSeat(state, b.seat)
}

func livingCardSeat(state *starlark.Dict, seat int) bool {
	score, ok := stateField(state, "score").(*starlark.List)
	return ok && seat > 0 && seat < score.Len() && score.Index(seat).Truth() == starlark.True
}

func cardValueEqual(t *starlark.Thread, a, b starlark.Value) bool {
	if a == nil {
		return false
	}
	// Canonical JSON preserves both dictionary order independence and the
	// difference between integer and fractional wire values.
	given, givenErr := encodeCardValue(t, a)
	wanted, wantedErr := encodeCardValue(t, b)
	return givenErr == nil && wantedErr == nil && bytes.Equal(given, wanted)
}

func (w *cardWitness) record(call cardCall) {
	w.applied[call.cardPhase]++
	if call.phase == "draw" {
		w.drawn[cardReveal{call.audience.Actor, call.card}]++
	}
}

func (w *cardWitness) finishedStep() bool {
	return w.step.phase == "" || w.applied[w.step.cardPhase] == 1
}

func (w *cardWitness) complete(policy *packs.CardPolicy, state *starlark.Dict) bool {
	if !w.finishedStep() {
		return false
	}
	card, phase := progressText(state, "progressPlayed"), progressText(state, "progressPhase")+"-menu"
	if slices.Contains([]string{"roll", "step", "end", "seven"}, w.op) && policy.HasPhase(card, phase) && w.applied[cardPhase{card, phase}] == 0 {
		return false
	}
	after := cardReveals(state)
	for reveal, count := range w.revealed {
		after[reveal] -= count
		if after[reveal] == 0 {
			delete(after, reveal)
		}
	}
	return maps.Equal(after, w.drawn)
}

func stateField(state *starlark.Dict, key string) starlark.Value {
	if state == nil {
		return nil
	}
	value, found, _ := state.Get(starlark.String(key))
	if !found {
		return nil
	}
	return value
}

func progressText(state *starlark.Dict, key string) string {
	s, _ := starlark.AsString(stateField(state, key))
	return s
}

func progressSeat(state *starlark.Dict, key string) int {
	if value, ok := stateField(state, key).(starlark.Int); ok {
		var seat int
		_ = starlark.AsInt(value, &seat)
		return seat
	}
	return 0
}

func cardReveals(state *starlark.Dict) map[cardReveal]int {
	counts := map[cardReveal]int{}
	if seats, ok := stateField(state, "revealed").(*starlark.List); ok {
		for seat := 0; seat < seats.Len(); seat++ {
			if cards, ok := seats.Index(seat).(*starlark.List); ok {
				for card := range starlark.Elements(cards) {
					id, _ := starlark.AsString(card)
					counts[cardReveal{seat, id}]++
				}
			}
		}
	}
	return counts
}
