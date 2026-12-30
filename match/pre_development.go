package match

import _ "embed"

// Frozen at engine commit ecb9a870bbc7726126db823141519db04bcdae8a.
// The Cities provider and manifest still match the pre-dealt bundle.
//
//go:embed pre_development/standard.star
var preDevelopmentStandard string

//go:embed pre_development/bridge.star
var preDevelopmentBridge string

//go:embed pre_development/choose.star
var preDevelopmentScout string

// PreDevelopmentStandardBundle keeps route-scoring games and receipts replayable.
func PreDevelopmentStandardBundle() StandardBundle {
	bundle := PreDealtStandardBundle()
	bundle.Standard = preDevelopmentStandard
	bundle.Bridge = preDevelopmentBridge
	bundle.Scout = preDevelopmentScout
	return bundle
}
