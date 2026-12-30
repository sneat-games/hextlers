package match

import _ "embed"

// These sources were frozen at d6997493dfe661e0de075e9a7df3099394236bcd.
// Development, its manifest and Scout were unchanged from the pre-dealt bundle.
//
//go:embed pre_basket/standard.star
var preBasketStandard string

//go:embed pre_basket/bridge.star
var preBasketBridge string

// PreBasketStandardBundle restores and replays rooms that opened before
// Scout's build-specific basket strategy.
func PreBasketStandardBundle() StandardBundle {
	bundle := PreDealtStandardBundle()
	bundle.Standard = preBasketStandard
	bundle.Bridge = preBasketBridge
	return bundle
}
