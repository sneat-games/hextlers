package match

import _ "embed"

// The active bundle at engine commit 649a6f28ac28fcf8fc89b9b1ceb1d9a47e46f5cf
// shared Standard, Development and its manifest with the pre-basket bundle.
//
//go:embed pre_route/choose.star
var preRouteScout string

//go:embed pre_route/bridge.star
var preRouteBridge string

// PreRouteStandardBundle preserves matches started before Longest Route scoring.
func PreRouteStandardBundle() StandardBundle {
	bundle := PreBasketStandardBundle()
	bundle.Scout = preRouteScout
	bundle.Bridge = preRouteBridge
	return bundle
}
