package match

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/sneat-games/hextlers/packs"
	"go.starlark.net/starlark"
)

// StandardBundle contains source provided by the caller. Retained
// bundles must come from trusted build artifacts.
type StandardBundle struct {
	Standard, Development, DevelopmentOK, Bridge, Scout string
	DevelopmentManifest                                 string `json:",omitempty"`
}

func EmbeddedStandardBundle() StandardBundle {
	// If embedded packs cannot compose, their missing programs make Compile
	// fail before a match can start.
	sel, _ := packs.Compose("standard,cities-and-knights")
	return standardBundle(sel)
}

func standardBundle(sel catalogue) StandardBundle {
	// An explicit pin includes its adapter and Scout independently of the
	// catalogue's choice of gameplay providers.
	if pinned, ok := sel.(StandardBundle); ok && pinned.Bridge != "" && pinned.Scout != "" {
		return pinned
	}
	std, _ := sel.Program("standard")
	dev, ok := sel.Program("develop")
	if std == preClassicStandard && dev == preClassicDevelopment && ok == "developed" && sel.CardPolicyManifest("develop") == preClassicCards {
		return PreClassicStandardBundle()
	}
	if std == preStartingStandard && dev == preStartingDevelopment && ok == "developed" && sel.CardPolicyManifest("develop") == preStartingCards {
		return PreStartingStandardBundle()
	}
	if std == preAllocationStandard && dev == preDealtDevelopment && ok == "developed" && sel.CardPolicyManifest("develop") == preDealtCards {
		return PreAllocationStandardBundle()
	}
	if std == preDealtStandard && dev == preDealtDevelopment && ok == "developed" && sel.CardPolicyManifest("develop") == preDealtCards {
		return PreDealtStandardBundle()
	}
	if std == preRobberStandard && dev == preRobberDevelopment && ok == "developed" && sel.CardPolicyManifest("develop") == preRobberCards {
		return PreRobberStandardBundle()
	}
	if std == legacyStandard && dev == legacyDevelopment && ok == legacyDevelopmentOK {
		return LegacyStandardBundle()
	}
	return StandardBundle{std, dev, ok, bridge, bot, sel.CardPolicyManifest("develop")}
}

func (b StandardBundle) Program(action string) (string, string) {
	switch action {
	case "standard":
		return b.Standard, ""
	case "develop":
		return b.Development, b.DevelopmentOK
	default:
		return "", ""
	}
}

func (StandardBundle) Module(string) string { return "" }

// HouseRules is empty. Online rooms play the pinned rules only.
func (StandardBundle) HouseRules() []packs.HouseRule { return nil }

func (b StandardBundle) CardPolicyManifest(action string) string {
	if action == "develop" {
		return b.DevelopmentManifest
	}
	return ""
}

// PinnedStandard holds immutable compiled functions shared across copies
// of the runner. Every game owns its own committed state.
type PinnedStandard struct {
	root   Session
	bundle StandardBundle
}

func (b StandardBundle) Compile() (PinnedStandard, error) {
	s, err := bind(b, b.Scout, b.Bridge)
	if err != nil {
		return PinnedStandard{}, err
	}
	if s.SupportsProgress() {
		trial := *s
		const order = "[0,1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17]"
		input := `["expansion","off",2,"place",13,["center",0,-1],[` + order + "," + order + "," + order + "]]"
		if _, err := trial.Run("start", input); err != nil {
			return PinnedStandard{}, fmt.Errorf("qualify progress opening: %w", err)
		}
		if _, err := trial.ProgressNumberTiles(); err != nil {
			return PinnedStandard{}, fmt.Errorf("qualify progress opening number tiles: %w", err)
		}
	}
	return PinnedStandard{root: *s, bundle: b}, nil
}

func (p PinnedStandard) Digest() [32]byte { return p.bundle.Digest() }

// Digest verifies a trusted released artifact before compiling any source.
func (b StandardBundle) Digest() [32]byte {
	return b.sourceDigest(b.Standard, b.Development, b.DevelopmentOK, b.Bridge, b.Scout)
}

func (p PinnedStandard) Fingerprint(revision, profile string) [32]byte {
	return p.bundle.fingerprint(revision, profile)
}

func (b StandardBundle) fingerprint(revision, profile string) [32]byte {
	return b.sourceDigest(revision, profile, b.Bridge, b.Standard, b.Development, b.Scout)
}

func (b StandardBundle) sourceDigest(parts ...string) [32]byte {
	if b.DevelopmentManifest != "" {
		parts = append(parts, b.DevelopmentManifest)
	}
	return sourceDigest(parts...)
}

func sourceDigest(parts ...string) [32]byte {
	var b []byte
	for _, s := range parts {
		b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
		b = append(b, s...)
	}
	return sha256.Sum256(b)
}

func (p PinnedStandard) Open() Session { return p.root }

const MaxStateBytes = 64 * 1024

// Restore supplies data to the existing runner. The persisted state is
// JSON and is never compiled or interpreted as source.
func (p PinnedStandard) Restore(raw string) (Session, error) {
	if len(raw) == 0 || len(raw) > MaxStateBytes || raw[0] != '{' || !json.Valid([]byte(raw)) {
		return Session{}, errors.New("invalid committed rule state")
	}
	s := p.root
	s.state = starlark.String(raw)
	if s.nativeAdapter {
		value, err := decodeValue(s.state)
		if err != nil {
			return Session{}, fmt.Errorf("invalid committed rule state: %w", err)
		}
		// Use the original key order until the next successful commit.
		value.Freeze()
		s.native, s.nativeText = value, s.state
	}
	return s, nil
}
