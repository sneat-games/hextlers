package match

import (
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func TestCardContextDeniesBeforeFactLoad(t *testing.T) {
	declared := strings.Replace(progressFixture, `"take-menu": []`, `"take-menu": ["responder:resources"]`, 1)
	declared = strings.Replace(declared, `if phase != "take":`, "if phase == \"take-menu\":\n        return read(\"responder:resources\")\n    if phase != \"take\":", 1)
	policy, err := packs.CompilePinnedCardPolicy("develop", declared, progressManifest)
	if err != nil {
		t.Fatal(err)
	}
	const source = `
def targets(s, phase, actor):
    if s["control"] == "resolver":
        return None
    if s["control"] == "resolver-write":
        s["progress"]["owner"] = 3
    return [2] if phase == "take" else []

def progress(s, op, arg, runner=None):
    chosen = arg[0] if arg != None else ["current-choice"]
    stable = {"actor":1,"seat":2,"move":chosen,"targets":[2]}
    if s == None:
        return runner("test-card", "hidden", stable, 1, 2, [], load_declined)
    if s["control"] in ("valid", "after", "repeat", "menu"):
        runner("test-card", "take", stable, 1, 2, [2], load_accepted)
    if s["control"] != "valid":
        phase = "hidden" if s["control"] in ("phase", "after") else "take"
        actor = 3 if s["control"] == "actor" else 1
        responder = 3 if s["control"] in ("responder", "menu") else 2
        target = [3] if s["control"] == "target" else [2]
        chosen = ["old-choice"] if s["control"] == "move" else chosen
        seat = 3 if s["control"] == "command-seat" else 2
        listed = [3] if s["control"] == "command-target" else ([2.0] if s["control"] == "float-target" else target)
        request = {"actor":actor,"seat":seat,"move":chosen,"targets":listed}
        if s["control"] == "missing-field":
            request["extra"] = request.pop("move")
        if s["control"] == "menu":
            phase, target, request["targets"], request["move"] = "take-menu", [], [], None
        if s["control"] == "stale-phase":
            s["progressPhase"] = "hidden"
        runner("test-card", phase, request, actor, responder, target, load_declined)
    s["progressPhase"] = ""
`
	for _, control := range []string{"valid", "phase", "after", "repeat", "actor", "responder", "move", "target", "command-seat",
		"command-target", "float-target", "operation", "resolver", "resolver-write", "resolver-input", "missing-field", "missing-state", "missing-arg", "wait", "menu", "stale-phase"} {
		t.Run(control, func(t *testing.T) {
			accepted, declined := 0, 0
			guard := testCardGuard(t, policy, source, starlark.StringDict{
				"load_accepted": countingFact(&accepted), "load_declined": countingFact(&declined),
			})
			phase := "take"
			if control == "wait" {
				phase = ""
			}
			var state starlark.Value = parseTestCardState(t, `{"p":2,"score":[0,3,3,3],"progress":{"owner":1},"progressPhase":"`+phase+`",
                "progressPlayed":"test-card","control":"`+control+`"}`)
			if control == "missing-state" {
				state = starlark.None
			}
			if control == "resolver-input" {
				if err := state.(*starlark.Dict).SetKey(starlark.String("bad_input"), countingFact(&declined)); err != nil {
					t.Fatal(err)
				}
			}
			op := "step"
			if control == "operation" {
				op = "score"
			}
			move := starlark.NewList([]starlark.Value{starlark.String("current-choice")})
			var arg starlark.Value = starlark.NewList([]starlark.Value{move, starlark.NewList(nil)})
			if control == "missing-arg" {
				arg = starlark.None
			}
			_, err := starlark.Call(thread(100000), guard, starlark.Tuple{state, starlark.String(op), arg}, nil)
			if control == "resolver-write" {
				progress := stateField(state.(*starlark.Dict), "progress").(*starlark.Dict)
				if progressSeat(progress, "owner") != 1 {
					t.Fatal("target resolver mutated live authority state")
				}
			}
			if declined != 0 {
				t.Fatal("an out-of-context callback reached the fact source")
			}
			if control == "valid" {
				if err != nil || accepted != 2 {
					t.Fatal("live effect failed to load its two facts", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), errCardTransition.Error()) ||
				(control == "after" || control == "repeat" || control == "menu") != (accepted == 2) {
				t.Fatal("wrong live context was not rejected", err)
			}
		})
	}
}

func TestOnlyFactlessRevealMayBindAfterDraw(t *testing.T) {
	manifest := strings.Replace(progressManifest, `"timing":"action"`, `"timing":"on-draw"`, 1)
	const fixture = `
def targets(s, phase, actor):
    return []
def progress(s, op, arg, runner=None):
    if op != "begin":
        runner("test-card", "draw", {"actor":arg,"seat":arg,"move":None,"targets":[]}, arg, 0, [], load_declined)
    s["revealed"][2].append("test-card")
`
	for _, tc := range []struct {
		name, op, needs, want string
		actor                 int
	}{
		{"legal-reveal", "roll", "[]", "", 2},
		{"wrong-seat-delta", "roll", "[]", "progress transition requires the scoped runner", 1},
		{"needs-facts", "roll", `["actor:resources"]`, errCardTransition.Error(), 2},
		{"other-operation", "score", "[]", errCardTransition.Error(), 2},
		{"inline-reveal", "begin", "[]", "progress transition requires the scoped runner", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := `CARD_REQUIREMENTS = {"test-card":{"draw":` + tc.needs + `},"test-politics":{"play":[]},"test-trade":{"play":[]}}` + "\n" + `
def card_effect(card, phase, command, read):
    return `
			if tc.needs == "[]" {
				source += "None"
			} else {
				source += `read("actor:resources")`
			}
			policy, err := packs.CompilePinnedCardPolicy("develop", source+"\n", manifest)
			if err != nil {
				t.Fatal(err)
			}
			loads := 0
			guard := testCardGuard(t, policy, fixture, starlark.StringDict{"load_declined": countingFact(&loads)})
			state := parseTestCardState(t, `{"p":1,"score":[0,3,3],"progress":{"owner":1},"revealed":[[],[],[]]}`)
			_, err = starlark.Call(thread(100000), guard, starlark.Tuple{state, starlark.String(tc.op), starlark.MakeInt(tc.actor)}, nil)
			if loads != 0 || (tc.want == "" && err != nil) || (tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want))) {
				t.Fatal("reveal did not honor the factless live binding", err)
			}
		})
	}
}

func countingFact(calls *int) *starlark.Builtin {
	return starlark.NewBuiltin("counting_fact", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, _ []starlark.Tuple) (starlark.Value, error) {
		*calls++
		if need, _ := starlark.AsString(args[0]); need == "server:entropy" {
			return starlark.MakeInt(4), nil
		}
		return starlark.MakeInt(2), nil
	})
}

func testCardGuard(t *testing.T, policy *packs.CardPolicy, source string, globals starlark.StringDict) *starlark.Builtin {
	t.Helper()
	program, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread(100000), "context-fixture", source, globals)
	if err != nil {
		t.Fatal(err)
	}
	return guardedCardProgress(program["progress"].(*starlark.Function), program["targets"].(*starlark.Function), policy)
}
