package match

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"go.starlark.net/starlark"
)

// A provider catalogue supplies source files without an explicit adapter pin.
type providerCatalogue struct{ catalogue }

func TestPinnedStandard(t *testing.T) {
	b := EmbeddedStandardBundle()
	p, err := b.Compile()
	if err != nil {
		t.Fatal(err)
	}
	const source, profile = "build", `["standard","off",2,"place",10]`
	baseline, rules, err := StandardRules(source, profile)
	if err != nil || rules != p.Fingerprint(source, profile) {
		t.Fatal("pinned runner changed the commitment fingerprint", err)
	}
	original, err := baseline.Run("start", profile)
	if err != nil {
		t.Fatal(err)
	}
	pinned := p.Open()
	data, err := pinned.Run("start", profile)
	if err != nil || data != original || pinned.CommittedState() != original {
		t.Fatal("pinned opening changed state", err)
	}
	for _, invalid := range []string{"", "[]", "{", strings.Repeat("{", MaxStateBytes+1)} {
		if _, err := p.Restore(invalid); err == nil {
			t.Fatal("restored invalid committed state")
		}
	}
	restored, err := p.Restore(original)
	if err != nil {
		t.Fatal(err)
	}
	want, err := baseline.Run("step", "0")
	if err != nil {
		t.Fatal(err)
	}
	got, err := restored.Run("step", "0")
	if err != nil || got != want || pinned.CommittedState() != original || p.Open().CommittedState() != "null" {
		t.Fatal("pinned restore changed the next command or aliased another game", err)
	}
	b.Scout += "\n# trusted Scout revision"
	next, err := b.Compile()
	if err != nil || next.Digest() == p.Digest() {
		t.Fatal("Scout source did not affect bundle digest", err)
	}
	b.Bridge = "syntax ?"
	if _, err := b.Compile(); err == nil {
		t.Fatal("compiled a broken trusted bundle")
	}
}

func TestLegacyStandardBundleExact(t *testing.T) {
	const revision = "legacy-artifact"
	bundle := LegacyStandardBundle()
	if standardBundle(providerCatalogue{bundle}) != bundle {
		t.Fatal("original provider sources selected a different adapter or Scout")
	}
	if got := fmt.Sprintf("%x", bundle.Digest()); got != "3a9c44288d569a60d69a3e411426fed307ef5f5438b2d507125a706f9c39b74a" {
		t.Fatal("original bundle changed", got)
	}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	for _, profile := range []struct{ start, pin, digest string }{
		{`["standard","off",2,"place",10]`, `["standard","off","place"]`, "5bda32849b061ac1a65eec8d24a1794d852facbd7784f6ef3cb510feb4e3be27"},
		{`["expansion","off",2,"place",13]`, `["cities-and-knights",1,"expansion","off","place"]`, "188f3357ebce44c4fffe597cca0d9fd15f0b6d6f4c5e5973430910a1d40faa80"},
	} {
		if got := fmt.Sprintf("%x", pin.Fingerprint(revision, profile.pin)); got != profile.digest {
			t.Fatal("historical fingerprint changed", got)
		}
		game := pin.Open()
		if game.SupportsProgress() {
			t.Fatal("historical bundle supports a newer profile")
		}
		run(t, &game, "start", profile.start)
		restored, err := pin.Restore(game.CommittedState())
		if err != nil {
			t.Fatal(err)
		}
		want, err := game.Run("step", "0")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := restored.Run("step", "0"); err != nil || got != want {
			t.Fatal("legacy restorer changed opening choice", err)
		}
	}
}

// The rules released before house rules. Rooms and saved games name them by
// these digests, computed from the engine as released.
func TestPreDealtStandardBundleExact(t *testing.T) {
	bundle := PreDealtStandardBundle()
	if standardBundle(providerCatalogue{bundle}) != bundle || bundle.Digest() == EmbeddedStandardBundle().Digest() {
		t.Fatal("released sources selected a different adapter or Scout")
	}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", pin.Digest()); got != "d6ea6f06ebb513750a948aeb8af11023983fabd0e65790a18e18c976124a7ff7" {
		t.Fatal("released bundle changed", got)
	}
	if got := fmt.Sprintf("%x", pin.Fingerprint("pre-dealt-artifact", `["standard","off","place"]`)); got != "6930826ac9784bd988a7efe5651f2ded2d62c7d75b35c5cb0a9671e1659e3d32" {
		t.Fatal("released fingerprint changed", got)
	}
	game := pin.Open()
	run(t, &game, "start", `["standard","off",3,"place",{"untilWon":10},["center",0,-1],"robber"]`)
	restored, err := pin.Restore(game.CommittedState())
	if err != nil {
		t.Fatal(err)
	}
	run(t, &restored, "step", "0")
}

func TestPreBasketStandardBundleExact(t *testing.T) {
	const release = "d6997493dfe661e0de075e9a7df3099394236bcd"
	const profile = `["standard","off","place","robber"]`
	bundle := PreBasketStandardBundle()
	if standardBundle(bundle) != bundle {
		t.Fatal("explicit historical pin lost its bridge or Scout")
	}
	if current := EmbeddedStandardBundle(); current.Bridge != bridge || current.Scout != bot || current.Digest() == bundle.Digest() {
		t.Fatal("current catalogue selected the historical bundle")
	}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", pin.Digest()); got != "dbb4e872dbf0f73e816f9f2f0ae6a1c274db7224bcc7c3edf917087cfaf316b7" {
		t.Fatal("pre-basket bundle digest changed", got)
	}
	if got := fmt.Sprintf("%x", pin.Fingerprint(release, profile)); got != "d4b80dbe82202d0a8e66e1867d31432fde53269cf1cb2bc3fde62862b5398b89" {
		t.Fatal("pre-basket rules fingerprint changed", got)
	}
	// These state digests and the Scout decision were recorded by the released
	// runner. Replay the opening and resume at the trading window.
	game := pin.Open()
	if !game.SupportsRobber() || !game.SupportsProgress() {
		t.Fatal("pre-basket rules lost a supported profile")
	}
	run(t, &game, "start", `["standard","off",3,"place",{"untilWon":10},["center",0,-1],"robber"]`)
	for range 12 {
		run(t, &game, "step", "0")
	}
	run(t, &game, "roll", "[2,3]")
	checkpoint := game.CommittedState()
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(checkpoint))); got != "6d1530ad902b1647d55e8cb59482b08e8ee8f6c79c02472f34018274a258610e" {
		t.Fatal("pre-basket opening and roll replay changed", got)
	}
	restored, err := pin.Restore(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if decision := decide(t, &restored, 1); decision != "1" {
		t.Fatal("restored Scout made a different decision", decision)
	}
	run(t, &restored, "step", "1")
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(restored.CommittedState()))); got != "2c6fdce997dc0574292dddd54ef53b4de6e249b40e7dbc435b7c910269cb682a" {
		t.Fatal("pre-basket replay after restore changed", got)
	}
}

func TestPreRouteStandardBundleExact(t *testing.T) {
	const release = "649a6f28ac28fcf8fc89b9b1ceb1d9a47e46f5cf"
	const profile = `["standard","off","place","robber"]`
	bundle := PreRouteStandardBundle()
	if standardBundle(bundle) != bundle {
		t.Fatal("explicit historical pin lost its adapter or Scout")
	}
	pin, err := bundle.Compile()
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", pin.Digest()); got != "16eeb7fb463091cbba6c7687bd2910e60ffecd559ba374f674a258049415a92a" {
		t.Fatal("historical bundle changed", got)
	}
	if got := fmt.Sprintf("%x", pin.Fingerprint(release, profile)); got != "35cbeb6f4fa0c2fbcb411778917853666e0c064ec0cf0fdf3a773238938b5332" {
		t.Fatal("historical fingerprint changed", got)
	}
	game := pin.Open()
	run(t, &game, "start", `["standard","off",3,"place",{"untilWon":10},["center",0,-1],"robber"]`)
	for range 12 {
		run(t, &game, "step", "0")
	}
	run(t, &game, "roll", "[2,3]")
	checkpoint := game.CommittedState()
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(checkpoint))); got != "6d1530ad902b1647d55e8cb59482b08e8ee8f6c79c02472f34018274a258610e" {
		t.Fatal("historical opening and roll replay changed", got)
	}
	restored, err := pin.Restore(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if decision := decide(t, &restored, 1); decision != "1" {
		t.Fatal("historical Scout decision changed", decision)
	}
	run(t, &restored, "step", "1")
	if got := fmt.Sprintf("%x", sha256.Sum256([]byte(restored.CommittedState()))); got != "2c6fdce997dc0574292dddd54ef53b4de6e249b40e7dbc435b7c910269cb682a" {
		t.Fatal("historical replay after restore changed", got)
	}
}

func TestPinnedStandardRejectsBadBridge(t *testing.T) {
	b := EmbeddedStandardBundle()
	b.Bridge = "invoke = 1"
	if _, err := b.Compile(); err == nil {
		t.Fatal("accepted a non-callable bridge entry")
	}
	b.Bridge = "def invoke(state, op, data):\n    return 17"
	pin, err := b.Compile()
	if err != nil {
		t.Fatal(err)
	}
	g := pin.Open()
	if _, err := g.Run("start", "{}"); err == nil || g.CommittedState() != "null" {
		t.Fatal("committed a non-JSON result")
	}
}

func TestPinnedStandardConcurrentSessions(t *testing.T) {
	p, err := EmbeddedStandardBundle().Compile()
	if err != nil {
		t.Fatal(err)
	}
	const profile = `["standard","off",4,"place",10]`
	baseline := p.Open()
	open, err := baseline.Run("start", profile)
	if err != nil {
		t.Fatal(err)
	}
	next, err := baseline.Run("step", "0")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 12 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			game, err := p.Restore(open)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := game.Run("bot", "[1,2,3]"); err != nil || game.CommittedState() != open {
				t.Fatal("read-only Scout affected the shared runner", err)
			}
			if got, err := game.Run("step", "0"); err != nil || got != next {
				t.Fatal("concurrent games disagreed on their transition", err)
			}
		})
	}
}

// specscore:verifies feature/bots#ac:shared-runtime
func TestPreAllocationBundleReplay(t *testing.T) {
	b := PreAllocationStandardBundle()
	// Recorded against the released engine before updating any sources.
	if got := fmt.Sprintf("%x", b.Digest()); got != "ec5a7a2bca503813e30b024cf34950bf79e309e78527df2533507b7071663ebb" {
		t.Fatal("archived source changed", got)
	}
	if standardBundle(providerCatalogue{b}) != b || b.Digest() == EmbeddedStandardBundle().Digest() {
		t.Fatal("historical providers selected the current adapter or Scout")
	}
	pin, err := b.Compile()
	if err != nil {
		t.Fatal(err)
	}
	original := pin.Open()
	if !original.SupportsDevelopment() || !original.SupportsProgress() {
		t.Fatal("historical profile lost a supported deck")
	}
	run(t, &original, "start", developmentStart)
	restored, err := pin.Restore(original.CommittedState())
	if err != nil {
		t.Fatal(err)
	}
	for range 8 {
		want, err := original.Run("bot", "[2,2,2]")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := restored.Run("bot", "[2,2,2]"); err != nil || got != want {
			t.Fatal("restored opening decision", got, want, err)
		}
		run(t, &original, "step", want)
		run(t, &restored, "step", want)
		if restored.CommittedState() != original.CommittedState() {
			t.Fatal("restored opening diverged")
		}
	}
}

func TestArchivedProgressLayout(t *testing.T) {
	previous := PreAllocationStandardBundle()
	script := strings.Replace(previous.Bridge, "def invoke(raw, op, data):", `def invoke(raw, op, data):
    if op == "check":
        return json.encode([scout_progress_context({"p": 1}, seat, phase, {"pending": [2,3]}) for seat in (1,2) for phase in ("red", "number-second")])`, 1)
	for _, tc := range []struct{ name, dev, want string }{
		{"historical", previous.Development, "[[2,3],[2,3],null,null]"},
		{"new", EmbeddedStandardBundle().Development, "[[2,3],[2,3],null,null]"},
		{"foreign", previous.Development + "\n# unaudited", "[null,null,null,null]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := previous
			b.Development = tc.dev
			session, err := bindAdapter(b, b.Scout, script, false)
			if err != nil {
				t.Fatal(err)
			}
			result, err := starlark.Call(thread(100000), session.runner, starlark.Tuple{starlark.String("null"), starlark.String("check"), starlark.String("null")}, nil)
			if err != nil || result != starlark.String(tc.want) {
				t.Fatal(result, err)
			}
		})
	}
}
