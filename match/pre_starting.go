package match

import (
	_ "embed"

	"github.com/sneat-games/hextlers/packs"
)

// Frozen at 2ab0d1f93c6ff8aa5fff5b9e4e03049aacdf4f1e, before a start could
// name its starting cards and while knights could be recruited in a home.
//
//go:embed pre_starting/standard.star
var preStartingStandard string

//go:embed pre_starting/develop.star
var preStartingDevelopment string

//go:embed pre_starting/manifest.json
var preStartingCards string

//go:embed pre_starting/choose.star
var preStartingScout string

//go:embed pre_starting/attack.star
var preStartingAttack string

//go:embed pre_starting/bridge.star
var preStartingBridge string

// PreStartingStandardBundle restores and replays rooms opened before the
// starting cards became a choice.
func PreStartingStandardBundle() StandardBundle {
	return StandardBundle{Standard: preStartingStandard, Development: preStartingDevelopment, DevelopmentOK: "developed", Bridge: preStartingBridge, Scout: preStartingScout, DevelopmentManifest: preStartingCards}
}

// earlierRules replaces every rule source that changed since that release.
// Farm, Iron World and the house rules have not changed. Freeze their sources
// here too before they do.
type earlierRules struct {
	catalogue
	bundle StandardBundle
	attack string
}

func (e earlierRules) Program(action string) (string, string) {
	source, accept := e.catalogue.Program(action)
	switch action {
	case "standard":
		return e.bundle.Standard, accept
	case "develop":
		return e.bundle.Development, accept
	case "attack":
		return e.attack, accept
	}
	return source, accept
}

// Conquestor's campaign is the only module that a game asks for.
func (e earlierRules) Module(name string) string {
	if e.catalogue.Module(name) == "" {
		return ""
	}
	return e.attack
}

func (e earlierRules) CardPolicyManifest(string) string { return e.bundle.DevelopmentManifest }

// Earlier opens a local game with the rules, the adapter and the Scout of that
// release. A saved game or a replay records menu positions, so it continues
// only under the rules it started with.
// specscore:implements feature/free-play#req:earlier-rules
func Earlier(combat, farm, iron bool, rules []string, shared ...packs.Answers) (*Session, error) {
	return openEarlier(PreStartingStandardBundle(), preStartingAttack, combat, farm, iron, rules, shared)
}

func openEarlier(bundle StandardBundle, attack string, combat, farm, iron bool, rules []string, shared []packs.Answers) (*Session, error) {
	sel, err := selectPacks(combat, farm, iron, rules, shared)
	if err != nil {
		return nil, err
	}
	return bind(earlierRules{sel, bundle, attack}, bundle.Scout, bundle.Bridge)
}
