package match

import _ "embed"

// These sources preserve matches that preceded the mandatory Standard
// robber. Keep them byte-for-byte for replay and restore.
//
//go:embed pre_robber/standard.star
var preRobberStandard string

//go:embed pre_robber/develop.star
var preRobberDevelopment string

//go:embed pre_robber/manifest.json
var preRobberCards string

//go:embed pre_robber/choose.star
var preRobberScout string

//go:embed pre_robber/bridge.star
var preRobberBridge string

func PreRobberStandardBundle() StandardBundle {
	return StandardBundle{Standard: preRobberStandard, Development: preRobberDevelopment, DevelopmentOK: "developed", Bridge: preRobberBridge, Scout: preRobberScout, DevelopmentManifest: preRobberCards}
}

//go:embed pre_robber/retained.star
var retainedCitiesStandard string

// RetainedCitiesStandardBundle preserves a released Cities & Knights profile
// that paired a newer Standard source with the prior bridge.
func RetainedCitiesStandardBundle() StandardBundle {
	b := PreRobberStandardBundle()
	b.Standard = retainedCitiesStandard
	return b
}
