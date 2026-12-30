//go:build !js || !wasm

package packs

import "embed"

//go:embed */manifest.json */*.star */*.lean
var catalog embed.FS
