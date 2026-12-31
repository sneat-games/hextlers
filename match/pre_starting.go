package match

import _ "embed"

// Frozen at 2ab0d1f93c6ff8aa5fff5b9e4e03049aacdf4f1e, before a start could
// name its starting cards.
//
//go:embed pre_starting/standard.star
var preStartingStandard string

//go:embed pre_starting/develop.star
var preStartingDevelopment string

//go:embed pre_starting/manifest.json
var preStartingCards string

//go:embed pre_starting/choose.star
var preStartingScout string

//go:embed pre_starting/bridge.star
var preStartingBridge string

// PreStartingStandardBundle restores and replays rooms opened before the
// starting cards became a choice.
func PreStartingStandardBundle() StandardBundle {
	return StandardBundle{Standard: preStartingStandard, Development: preStartingDevelopment, DevelopmentOK: "developed", Bridge: preStartingBridge, Scout: preStartingScout, DevelopmentManifest: preStartingCards}
}
