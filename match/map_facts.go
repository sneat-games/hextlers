package match

import (
	"slices"

	"go.starlark.net/starlark"
)

const incomeCacheKey = "hextlers.public-income"

// Track a bounded set of seat indexes. An entry belongs to its exact seat,
// including when an extension's seat range is wider than the cache.
type incomeCache [4]struct {
	seat     int
	mapFacts *publicIncome
	source   frozenTiles
}

// These are references to public, frozen fields only. An extension that
// supplies mutable arguments must always go through the value comparison.
type frozenTiles struct {
	terrain, corners, guilds *starlark.List
	vertices, robber         int
}

func (w *snapshotScratch) tileSource(args starlark.Tuple, vertices, robber int) frozenTiles {
	if w == nil || w.board == nil {
		return frozenTiles{}
	}
	terrain, _ := args[2].(*starlark.List)
	corners, _ := args[3].(*starlark.List)
	guilds, _ := args[4].(*starlark.List)
	if terrain == nil || corners == nil || field(w.board, "terrain") != terrain || field(w.board, "tiles") != corners ||
		(args[4] != starlark.None && (guilds == nil || field(w.board, "guilds") != guilds)) {
		return frozenTiles{}
	}
	return frozenTiles{terrain, corners, guilds, vertices, robber}
}

// Cache entries are immutable after construction. A fork copies the cache
// slots, so replacing an entry cannot change the other session's projection.
type publicIncome struct {
	tiles    []incomeTile
	vertices []*starlark.List
}

type incomeTile struct {
	kind, number   int
	guild, blocked bool
	corners        [16]int
	count          int
}

func readIncomeTiles(args starlark.Tuple, vertices, robber int) []incomeTile {
	terrain, terrainOK := args[2].(starlark.Indexable)
	corners, cornersOK := args[3].(starlark.Indexable)
	guilds, guildsOK := args[4].(starlark.Indexable)
	if !terrainOK || !cornersOK || terrain.Len() != corners.Len() || terrain.Len() > 64 ||
		(args[4] != starlark.None && (!guildsOK || guilds.Len() != terrain.Len())) {
		return nil
	}
	tiles := make([]incomeTile, terrain.Len())
	for i := range tiles {
		ground, groundOK := terrain.Index(i).(starlark.Indexable)
		points, pointsOK := corners.Index(i).(starlark.Indexable)
		tile := &tiles[i]
		if !groundOK || ground.Len() != 2 || !pointsOK || points.Len() > len(tile.corners) ||
			starlark.AsInt(ground.Index(0), &tile.kind) != nil || starlark.AsInt(ground.Index(1), &tile.number) != nil {
			return nil
		}
		tile.blocked, tile.count = i == robber, points.Len()
		if guildsOK {
			var guild int
			if starlark.AsInt(guilds.Index(i), &guild) != nil {
				return nil
			}
			tile.guild = guild >= 0
		}
		for j := 0; j < tile.count; j++ {
			corner := &tile.corners[j]
			if starlark.AsInt(points.Index(j), corner) != nil || *corner < 0 || *corner >= vertices {
				return nil
			}
		}
	}
	return tiles
}

func updatePublicIncome(prior *publicIncome, vertices int, tiles []incomeTile) *publicIncome {
	compatible := prior != nil && len(prior.vertices) == vertices && len(prior.tiles) == len(tiles)
	if compatible && slices.Equal(prior.tiles, tiles) {
		return prior
	}
	income := make([]*starlark.List, vertices)
	dirty := make([]bool, vertices)
	if compatible {
		copy(income, prior.vertices)
		for i, tile := range tiles {
			previous := prior.tiles[i]
			if tile != previous {
				for _, v := range previous.corners[:previous.count] {
					dirty[v] = true
				}
				for _, v := range tile.corners[:tile.count] {
					dirty[v] = true
				}
			}
		}
	}
	for v := range income {
		if !compatible || dirty[v] {
			income[v] = starlark.NewList(nil)
		}
	}
	for _, tile := range tiles {
		if tile.kind < 0 || tile.blocked {
			continue
		}
		yield := starlark.Tuple{starlark.MakeInt(tile.kind), starlark.MakeInt(tile.number), starlark.Bool(tile.guild)}
		for _, v := range tile.corners[:tile.count] {
			if !compatible || dirty[v] {
				_ = income[v].Append(yield)
			}
		}
	}
	for v, row := range income {
		if !compatible || dirty[v] {
			row.Freeze()
		}
	}
	return &publicIncome{tiles, income}
}

// Only the adapter calls this builtin, supplying the public site count and
// tile data. The Starlark projection remains available for other layouts.
// specscore:implements feature/bots#req:map-projection
var mapIncome = starlark.NewBuiltin("map_income", func(t *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if len(args) != 6 || len(kwargs) != 0 {
		return starlark.None, nil
	}
	var seat, vertices, robber int
	if starlark.AsInt(args[0], &seat) != nil || seat < 1 ||
		starlark.AsInt(args[1], &vertices) != nil || vertices < 0 || vertices > 128 ||
		starlark.AsInt(args[5], &robber) != nil {
		return starlark.None, nil
	}
	cache, ok := t.Local(incomeCacheKey).(*incomeCache)
	if !ok {
		cache = new(incomeCache)
	}
	slot := &cache[(seat-1)%len(cache)]
	w, _ := t.Local(workspaceKey).(*snapshotScratch)
	source := w.tileSource(args, vertices, robber)
	if slot.seat != seat || source.terrain == nil || source != slot.source {
		tiles := readIncomeTiles(args, vertices, robber)
		if tiles == nil {
			return starlark.None, nil
		}
		if slot.seat != seat {
			slot.mapFacts = nil
		}
		slot.seat, slot.source = seat, source
		slot.mapFacts = updatePublicIncome(slot.mapFacts, vertices, tiles)
	}
	// Custom bots can mutate their projection. Each call detaches its lists
	// from the cache and from earlier or later decisions.
	result, rows := w.list(vertices)
	for v, row := range slot.mapFacts.vertices {
		detached, entries := w.list(row.Len())
		for i := range entries {
			entries[i] = row.Index(i)
		}
		rows[v] = detached
	}
	return result, nil
})
