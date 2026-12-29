package match

import _ "embed"

// Frozen at 8fc360c145e6d9db0f8b6d6c09abddab7a930acf, before Standard accepted dealt islands. Rooms and
// receipts opened with the robber rules resolve this exact bundle.
//
//go:embed pre_dealt/standard.star
var preDealtStandard string

//go:embed pre_dealt/develop.star
var preDealtDevelopment string

//go:embed pre_dealt/manifest.json
var preDealtCards string

//go:embed pre_dealt/choose.star
var preDealtScout string

//go:embed pre_dealt/bridge.star
var preDealtBridge string

// PreDealtStandardBundle restores and replays those earlier rooms.
func PreDealtStandardBundle() StandardBundle {
	return StandardBundle{Standard: preDealtStandard, Development: preDealtDevelopment, DevelopmentOK: "developed", Bridge: preDealtBridge, Scout: preDealtScout, DevelopmentManifest: preDealtCards}
}
