package match

import _ "embed"

// Frozen at 48da570ea7b06ba2abb1ab177540ab8d9c5d5450. The Cities source
// and card manifest were still identical to those in the pre-dealt bundle.
//
//go:embed pre_allocation/standard.star
var preAllocationStandard string

//go:embed pre_allocation/bridge.star
var preAllocationBridge string

//go:embed pre_allocation/choose.star
var preAllocationScout string

// PreAllocationStandardBundle replays rooms started before the seat-mask
// and legal-action optimizations, including development-card games.
func PreAllocationStandardBundle() StandardBundle {
	bundle := PreDealtStandardBundle()
	bundle.Standard = preAllocationStandard
	bundle.Bridge = preAllocationBridge
	bundle.Scout = preAllocationScout
	return bundle
}
