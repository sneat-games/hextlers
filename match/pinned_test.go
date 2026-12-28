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
	const revision = "c6bfe56e67f39297e779113d5cc04ad7ec7aa2a0"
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
		{`["standard","off",2,"place",10]`, `["standard","off","place"]`, "b7d6abb6f1c8dcdf605cada01d49d70e3209a4b228699a88e7eada6af5ea64e7"},
		{`["expansion","off",2,"place",13]`, `["cities-and-knights",1,"expansion","off","place"]`, "90de8af0c79aeaeda8c0385ceb612d79eeacc2c32c96d7e52ebffaba46fa0379"},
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
