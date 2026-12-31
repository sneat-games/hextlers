package match

import (
	_ "embed"

	"github.com/sneat-games/hextlers/packs"
)

// Frozen at 8cd0d11b6f7314571de40479ba4e227369f450b9, before new games named
// the classic rules.
//
//go:embed pre_classic/standard.star
var preClassicStandard string

//go:embed pre_classic/develop.star
var preClassicDevelopment string

//go:embed pre_classic/manifest.json
var preClassicCards string

//go:embed pre_classic/choose.star
var preClassicScout string

//go:embed pre_classic/attack.star
var preClassicAttack string

//go:embed pre_classic/bridge.star
var preClassicBridge string

// PreClassicStandardBundle restores and replays rooms opened before new games
// named the classic rules.
func PreClassicStandardBundle() StandardBundle {
	return StandardBundle{Standard: preClassicStandard, Development: preClassicDevelopment, DevelopmentOK: "developed", Bridge: preClassicBridge, Scout: preClassicScout, DevelopmentManifest: preClassicCards}
}

// PreClassic opens a saved local game of that version, as Earlier does for the
// version before it.
// specscore:implements feature/free-play#req:earlier-rules
func PreClassic(combat, farm, iron bool, rules []string, shared ...packs.Answers) (*Session, error) {
	return openEarlier(PreClassicStandardBundle(), preClassicAttack, combat, farm, iron, rules, shared)
}
