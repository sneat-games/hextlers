//go:build js && wasm

package packs

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"
)

//go:embed */manifest.json
var runtimeCatalogue embed.FS

// The browser uses the same scripts, models and fingerprints as native.
// The archive is verified against the pinned pack sources.
//
//go:embed wasm-sources.lz
var sourceArchive string

type compressedCatalogue struct{ embed.FS }

var catalog = compressedCatalogue{runtimeCatalogue}

var archivedSources = sync.OnceValues(func() (map[string]string, error) {
	data, err := unpackSourceArchive(sourceArchive)
	if err != nil {
		return nil, err
	}
	var models map[string]string
	if err := json.Unmarshal(data, &models); err != nil {
		return nil, err
	}
	return models, nil
})

// Each token is a literal run (0–127), a match with a short distance
// (128–191), or a match with a two-byte little-endian distance (192–255).
// Distances are stored minus one. A match can extend into its own output.
func unpackSourceArchive(source string) ([]byte, error) {
	bad := errors.New("invalid embedded source archive")
	data := make([]byte, 0, len(source)*3)
	for len(source) > 0 {
		control := int(source[0])
		source = source[1:]
		if control < 128 {
			length := control + 1
			if length > len(source) {
				return nil, bad
			}
			data = append(data, source[:length]...)
			source = source[length:]
			continue
		}
		width := 1
		if control >= 192 {
			width = 2
		}
		if len(source) < width {
			return nil, bad
		}
		distance := 1 + int(source[0])
		if width == 2 {
			distance += int(source[1]) << 8
		}
		source = source[width:]
		if distance > len(data) {
			return nil, bad
		}
		start, length := len(data)-distance, control%64+4
		for i := start; i < start+length; i++ {
			data = append(data, data[i])
		}
	}
	return data, nil
}

func (c compressedCatalogue) Glob(pattern string) ([]string, error) {
	matches, err := fs.Glob(c.FS, pattern)
	if err != nil {
		return nil, err
	}
	models, err := archivedSources()
	if err != nil {
		return nil, err
	}
	for name := range models {
		if matched, _ := path.Match(pattern, name); matched {
			matches = append(matches, name)
		}
	}
	slices.Sort(matches)
	return matches, nil
}

func (c compressedCatalogue) ReadFile(name string) ([]byte, error) {
	if strings.HasSuffix(name, "/manifest.json") {
		return c.FS.ReadFile(name)
	}
	models, err := archivedSources()
	if err != nil {
		return nil, err
	}
	source, found := models[name]
	if !found {
		return nil, &fs.PathError{Op: "read", Path: name, Err: fs.ErrNotExist}
	}
	return []byte(source), nil
}
