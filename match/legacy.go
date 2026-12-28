package match

import _ "embed"

// These are the released contents of the first pinned Standard rules.
// Keep them byte-for-byte, including the adapter's leading newline. The exact
// bundle digest and fingerprints are checked independently of the current pins.
//
//go:embed legacy/standard.star
var legacyStandard string

//go:embed legacy/develop.star
var legacyDevelopment string

//go:embed legacy/bridge.star
var legacyBridge string

//go:embed legacy/choose.star
var legacyScout string

const legacyDevelopmentOK = "developed"

// LegacyStandardBundle supplies the original Standard and trial Cities rules
// for replaying matches saved before the progress-deck profile.
func LegacyStandardBundle() StandardBundle {
	return StandardBundle{Standard: legacyStandard, Development: legacyDevelopment, DevelopmentOK: legacyDevelopmentOK, Bridge: legacyBridge, Scout: legacyScout}
}
