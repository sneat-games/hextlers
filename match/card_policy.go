package match

import (
	"encoding/json"
	"errors"

	"github.com/sneat-games/hextlers/packs"
	starjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
)

const (
	cardCallsKey = "hextlers.card-runner-calls"
	maxCardCalls = 32
)

// Only this wrapper reaches the turn adapter. Even an earlier retained
// adapter cannot call the raw provider without the scoped runner.
func guardedCardProgress(progress, resolveTargets *starlark.Function, policy *packs.CardPolicy) *starlark.Builtin {
	return starlark.NewBuiltin("bound_city_progress", func(t *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if len(args) != 3 || len(kwargs) != 0 {
			return nil, errors.New("invalid progress hook arguments")
		}
		state, _ := args[0].(*starlark.Dict)
		op, _ := starlark.AsString(args[1])
		witness := watchCardProgress(policy, state, op, args[2])
		if witness != nil && witness.step.phase != "" {
			if err := witness.step.resolveTargets(t, resolveTargets, state); err != nil {
				return nil, err
			}
		}
		runner := starlark.NewBuiltin("card_runner", applyCardPolicy(policy, func(t *starlark.Thread, call cardCall) error {
			return witness.authorize(t, policy, resolveTargets, state, call)
		}, func(call cardCall) { witness.record(call) }))
		result, err := starlark.Call(t, progress, starlark.Tuple{args[0], args[1], args[2], runner}, nil)
		if err == nil && witness != nil && !witness.complete(policy, state) {
			return nil, errors.New("progress transition requires the scoped runner")
		}
		return result, err
	})
}

type cardCall struct {
	cardPhase
	command  starlark.Value
	audience packs.CardAudience
	targets  *starlark.List
	source   starlark.Callable
}

func applyCardPolicy(policy *packs.CardPolicy, authorize func(*starlark.Thread, cardCall) error, record func(cardCall)) func(*starlark.Thread, *starlark.Builtin, starlark.Tuple, []starlark.Tuple) (starlark.Value, error) {
	return func(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		calls, _ := t.Local(cardCallsKey).(*int)
		if calls == nil || *calls >= maxCardCalls {
			return nil, errors.New("card runner command budget exhausted")
		}
		*calls++
		var call cardCall
		if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 7, &call.card, &call.phase, &call.command,
			&call.audience.Actor, &call.audience.Responder, &call.targets, &call.source); err != nil {
			return nil, errors.New("invalid card runner arguments")
		}
		call.audience.Targets = make([]int, call.targets.Len())
		for i := range call.audience.Targets {
			if err := starlark.AsInt(call.targets.Index(i), &call.audience.Targets[i]); err != nil {
				return nil, errors.New("invalid card target")
			}
		}
		if err := authorize(t, call); err != nil {
			return nil, err
		}
		input, err := encodeCardValue(t, call.command)
		if err != nil {
			return nil, errors.New("card command is not JSON")
		}
		result, err := policy.Apply(call.card, call.phase, input, call.audience, func(read packs.CardRead) (json.RawMessage, error) {
			// Apply authorizes the read before the closure visits live rule
			// state. Use the same match thread and never retain the source.
			value, err := starlark.Call(t, call.source, starlark.Tuple{starlark.String(read.Need), starlark.MakeInt(read.Seat)}, nil)
			if err != nil {
				return nil, err
			}
			return encodeCardValue(t, value)
		})
		if err != nil {
			return nil, err
		}
		decoded, err := starlark.Call(t, starjson.Module.Members["decode"], starlark.Tuple{starlark.String(result)}, nil)
		if err == nil && record != nil {
			record(call)
		}
		return decoded, err
	}
}

func encodeCardValue(t *starlark.Thread, value starlark.Value) (json.RawMessage, error) {
	encoded, err := starlark.Call(t, starjson.Module.Members["encode"], starlark.Tuple{value}, nil)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(encoded.(starlark.String)), nil
}
