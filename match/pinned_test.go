package match

import (
	"fmt"
	"strings"
	"testing"
)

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
	if standardBundle(bundle) != bundle {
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
	if standardBundle(bundle) != bundle || bundle.Digest() == EmbeddedStandardBundle().Digest() {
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
