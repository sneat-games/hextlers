package match

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sneat-games/hextlers/packs"
	starjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func TestGuardedCardRunnerErrors(t *testing.T) {
	policy, err := packs.CompilePinnedCardPolicy("develop", progressFixture, progressManifest)
	if err != nil {
		t.Fatal(err)
	}
	const probes = `
def load_fact(need, seat):
    fail("private-fixture-data")
def not_json(need, seat):
    return load_fact
def progress(state, op, arg, runner=None):
    return runner("test-card", "take", [2,4], 1, 2, [2], load_fact)
def test(guard, runner, probe):
    if probe == "guard":
        return guard(None, "catalog")
    if probe == "arguments":
        return runner("test-card")
    if probe == "target":
        return runner("test-card", "take", [2,4], 1, 2, ["wrong"], load_fact)
    if probe == "command":
        return runner("test-card", "take", load_fact, 1, 2, [2], load_fact)
    if probe == "fact":
        return runner("test-card", "take", [2,4], 1, 2, [2], not_json)
    return runner("test-card", "take", [2,4], 1, 2, [2], load_fact)
`
	program, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread(100000), "scoped-tests", probes, nil)
	if err != nil {
		t.Fatal(err)
	}
	guard := guardedCardProgress(program["progress"].(*starlark.Function), nil, policy)
	runner := starlark.NewBuiltin("card_runner", applyCardPolicy(policy, func(*starlark.Thread, cardCall) error { return nil }, nil))
	for _, tc := range [][2]string{{"guard", "invalid progress hook arguments"}, {"arguments", "invalid card runner arguments"},
		{"target", "invalid card target"}, {"command", "card command is not JSON"},
		{"fact", "card fact server:entropy is unavailable"}, {"source", "card fact server:entropy is unavailable"}} {
		_, err := starlark.Call(thread(100000), program["test"], starlark.Tuple{guard, runner, starlark.String(tc[0])}, nil)
		if err == nil || !strings.Contains(err.Error(), tc[1]) || strings.Contains(err.Error(), "private-fixture-data") {
			t.Fatalf("%s: wanted redacted %q", tc[0], tc[1])
		}
	}
}

func TestScopedAuthorityModuleErrors(t *testing.T) {
	for _, source := range []string{"?", "initiative = missing"} {
		if _, err := loadMatchModule("test", source, true); err == nil {
			t.Fatal("invalid scoped authority module accepted")
		}
	}
}

func TestCardRunnerBudgetSpansProgressHooks(t *testing.T) {
	policy, err := packs.CompilePinnedCardPolicy("develop", progressFixture, progressManifest)
	if err != nil {
		t.Fatal(err)
	}
	const probes = `
def no_facts(need, seat):
    fail("unexpected read")
def targets(state, phase, actor):
    return []
def progress(state, op, arg, runner=None):
    return runner("test-card", "play", {"actor":1,"seat":1,"move":arg[0],"targets":[]}, 1, 0, [], no_facts)
def command(guard, calls):
    for _ in range(calls):
        guard({"p":1,"score":[0,1,1],"progress":{"owner":1}}, "step", [["progress-play", "test-card"], []])
    return True
`
	program, err := starlark.ExecFileOptions(&syntax.FileOptions{}, thread(100000), "budget-tests", probes, nil)
	if err != nil {
		t.Fatal(err)
	}
	guard := guardedCardProgress(program["progress"].(*starlark.Function), program["targets"].(*starlark.Function), policy)
	for _, count := range []int{maxCardCalls, maxCardCalls + 1, 1} {
		_, err := starlark.Call(thread(100000), program["command"], starlark.Tuple{guard, starlark.MakeInt(count)}, nil)
		if count > maxCardCalls {
			if err == nil || !strings.Contains(err.Error(), "card runner command budget exhausted") {
				t.Fatal("runner budget reset within a command", err)
			}
		} else if err != nil {
			t.Fatal("a fresh command did not get its own runner budget", err)
		}
	}
}

func TestCardParticipationTracksResponsesMenusAndReveals(t *testing.T) {
	policy, err := packs.CompilePinnedCardPolicy("develop", progressFixture, progressManifest)
	if err != nil {
		t.Fatal(err)
	}
	before := parseTestCardState(t, `{"progressPlayed":"test-card","progressPhase":"take","revealed":[[],["test-card"],["other"]]}`)
	after := parseTestCardState(t, `{"progressPlayed":"test-card","progressPhase":"take","revealed":[[],["test-card","test-card"],["other"]]}`)
	arg := starlark.NewList([]starlark.Value{starlark.NewList(nil), starlark.NewList(nil)})
	witness := watchCardProgress(policy, before, "step", arg)
	for _, phase := range []string{"take", "take-menu"} {
		if witness.complete(policy, after) {
			t.Fatal("accepted an unwitnessed card operation", phase)
		}
		witness.applied[cardPhase{"test-card", phase}]++
	}
	if witness.complete(policy, after) {
		t.Fatal("accepted an unwitnessed reveal")
	}
	witness.drawn[cardReveal{1, "test-card"}]++
	if !witness.complete(policy, after) {
		t.Fatal("already revealed cards must not be counted again")
	}
}

func TestLiveStepRejectsMissingScopedEffect(t *testing.T) {
	legacy := LegacyStandardBundle()
	// This hook still uses the scoped runner to generate the response menu.
	// It skips only the separate call for the play itself.
	const play = `runner("test-card", "play", {"actor":1,"seat":1,"move":arg[0],"targets":[]}, 1, 0, [], fixture_source)`
	bundle := StandardBundle{Standard: progressTurns, Development: legacy.Development + strings.Replace(progressFixture, play, "pass", 1),
		DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: progressScout}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	game := pin.Open()
	run(t, &game, "start", progressStart(trialStart, progressOrders))
	before := game.CommittedState()
	if _, err := game.Run("step", "1"); err == nil || !strings.Contains(err.Error(), errCardTransition.Error()) || game.CommittedState() != before {
		t.Fatal("accepted a played card after an unrelated scoped call", err)
	}
}

func parseTestCardState(t *testing.T, data string) *starlark.Dict {
	t.Helper()
	value, err := starlark.Call(thread(100000), starjson.Module.Members["decode"], starlark.Tuple{starlark.String(data)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return value.(*starlark.Dict)
}

func TestScopedPinSharedConcurrentSessions(t *testing.T) {
	legacy := LegacyStandardBundle()
	bundle := StandardBundle{Standard: progressTurns, Development: legacy.Development + progressFixture,
		DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: progressScout}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	game := pin.Open()
	run(t, &game, "start", progressStart(trialStart, progressOrders))
	run(t, &game, "step", "1")
	before := game.CommittedState()
	for i := 0; i < 10; i++ {
		t.Run("restored scoped session", func(t *testing.T) {
			t.Parallel()
			session, err := pin.Restore(before)
			if err != nil {
				t.Fatal(err)
			}
			bad(t, &session, "step", "[0,[3]]")
			if got := run(t, &session, "step", "[0,[4]]"); got.Score[1] != 6 || got.P != 1 || game.CommittedState() != before {
				t.Fatal("scoped sessions did not remain independent")
			}
		})
	}
}

func TestScopedRuleArtifact(t *testing.T) {
	legacy := LegacyStandardBundle()
	current := StandardBundle{Standard: progressTurns, Development: legacy.Development + progressFixture,
		DevelopmentOK: legacy.DevelopmentOK, DevelopmentManifest: progressManifest, Bridge: bridge, Scout: progressScout}
	const revision, profile = "candidate", "scoped"
	serialized, err := json.Marshal(current)
	if err != nil {
		t.Fatal(err)
	}
	var restored StandardBundle
	if err := json.Unmarshal(serialized, &restored); err != nil || restored != current {
		t.Fatal("could not restore the manifest and original bytes", err)
	}
	pin, err := restored.Compile()
	if err != nil || !pin.Open().SupportsProgress() || restored.Digest() != current.Digest() {
		t.Fatal("trusted scoped artifact did not bind", err)
	}
	if restored.CardPolicyManifest("attack") != "" {
		t.Fatal("development manifest exposed under another action")
	}
	restored.DevelopmentManifest += "\n"
	if restored.Digest() == current.Digest() || restored.fingerprint(revision, profile) == current.fingerprint(revision, profile) {
		t.Fatal("manifest bytes are not bound to the profile")
	}
	restored.DevelopmentManifest = "{}"
	if _, err := restored.Compile(); err == nil {
		t.Fatal("invalid manifest reached the raw provider")
	}
	restored.DevelopmentManifest = ""
	if unavailable, err := restored.Compile(); err != nil || unavailable.Open().SupportsProgress() {
		t.Fatal("missing manifest enabled progress", err)
	}
	restored = current
	restored.Bridge = `
progress_enabled = city_progress != None
def invoke(state, op, arg):
    return json.encode(progress_enabled)
`
	if historical, err := restored.Compile(); err != nil || historical.Open().SupportsProgress() {
		t.Fatal("historical adapter could reach an unguarded hook", err)
	}
}
