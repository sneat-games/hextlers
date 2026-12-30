package match

import (
	"sync"

	"go.starlark.net/starlark"
)

// A workspace is leased to one invocation. Never store it on a Session:
// copying a session forks the game and both sides may run at the same time.
// Only JSON lists are batched. Dicts retain their normal independent storage.
// The bounds fit a four-seat game, larger extensions use ordinary allocations.
type snapshotScratch struct {
	board       *starlark.Dict
	lists       [512]starlark.List
	cells       [2048]starlark.Value
	used, count int
	scans       [4]rowScan
}

var scratchPool = sync.Pool{New: func() any { return new(snapshotScratch) }}

func (w *snapshotScratch) release() {
	clear(w.lists[:w.count])
	clear(w.cells[:w.used])
	clear(w.scans[:])
	w.board = nil
	w.count, w.used = 0, 0
	scratchPool.Put(w)
}

func (w *snapshotScratch) list(n int) (*starlark.List, []starlark.Value) {
	if w == nil || n > len(w.cells)-w.used || w.count == len(w.lists) {
		items := make([]starlark.Value, n)
		return starlark.NewList(items), items
	}
	end := w.used + n
	// An append must never grow into the following list.
	items := w.cells[w.used:end:end]
	w.used = end
	p := &w.lists[w.count]
	w.count++
	*p = *starlark.NewList(items)
	return p, items
}

// The decision adapter reads these integer arrays and creates its own
// projections. The market, menu, card context and other values can expose
// nested mutable scratch to a script and must stay private to this call.
func boardArray(key starlark.Value) bool {
	switch key {
	case starlark.String("coords"), starlark.String("tiles"), starlark.String("edges"),
		starlark.String("sites"), starlark.String("roads"), starlark.String("walls"),
		starlark.String("levels"), starlark.String("terrain"), starlark.String("odds"),
		starlark.String("guilds"), starlark.String("bank"), starlark.String("goods"),
		starlark.String("score"), starlark.String("limits"):
		return true
	}
	return false
}

func (w *snapshotScratch) input(v starlark.Value, board *starlark.Dict) starlark.Value {
	switch x := v.(type) {
	case *starlark.Dict:
		d := starlark.NewDict(x.Len())
		for key, child := range x.Entries() {
			if x != board || !boardArray(key) {
				child = w.input(child, nil)
			}
			_ = d.SetKey(key, child)
		}
		return d
	case *starlark.List:
		l, a := w.list(x.Len())
		for i := range a {
			a[i] = w.input(x.Index(i), nil)
		}
		return l
	}
	return v
}

// Compare numeric arrays by shape, type and exact integer value. In
// particular JSON 1.0, true and 1 cannot substitute for one another.
// The prior tree is frozen, acyclic, and at the same depth in the snapshot.
// Charge every node, including if a script returns many aliases.
func sameArray(a, b *starlark.List, budget *int) bool {
	if a.Len() != b.Len() || a.Len() > *budget {
		return false
	}
	for i := 0; i < a.Len(); i++ {
		value := a.Index(i)
		*budget -= valueCost(value)
		if *budget < 0 {
			return false
		}
		switch child := value.(type) {
		case starlark.Int:
			// Unequal representations (e.g. distinct big integers) simply miss.
			if child != b.Index(i) {
				return false
			}
		case *starlark.List:
			previous, ok := b.Index(i).(*starlark.List)
			if !ok || !sameArray(child, previous, budget) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// A menu may scan the same sites for each candidate knight or building.
// enumerate returns a fresh, writable list. Its (index, row) tuples are
// immutable, so repeated scans can reuse them when the row identities match.
// Replacing or reordering rows misses. Changes inside a row are visible
// through the row itself. No rule result, eligibility or player data is
// retained between invocations.
const workspaceKey = "hextlers.snapshot-scratch"

type rowScan struct {
	source *starlark.List
	pairs  *starlark.List
}

func (s rowScan) matches(rows *starlark.List) bool {
	if s.source != rows || s.pairs.Len() != rows.Len() {
		return false
	}
	for i := 0; i < rows.Len(); i++ {
		row, ok := rows.Index(i).(*starlark.List)
		if !ok || s.pairs.Index(i).(starlark.Tuple)[1] != row {
			return false
		}
	}
	return true
}

var moduleGlobals = starlark.StringDict{
	"enumerate": starlark.NewBuiltin("enumerate", enumerateRows),
}

func enumerateRows(t *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	builtin := starlark.Universe["enumerate"].(*starlark.Builtin)
	w, _ := t.Local(workspaceKey).(*snapshotScratch)
	var rows *starlark.List
	if w != nil && len(args) == 1 && len(kw) == 0 {
		rows, _ = args[0].(*starlark.List)
	}
	if rows != nil && rows.Len() >= 16 && rows.Len() <= 128 {
		if _, ok := rows.Index(0).(*starlark.List); ok {
			return w.enumerateRows(t, builtin, rows, args), nil
		}
	}
	return builtin.CallInternal(t, args, kw)
}

func (w *snapshotScratch) enumerateRows(t *starlark.Thread, builtin *starlark.Builtin, rows *starlark.List, args starlark.Tuple) starlark.Value {
	slot := &w.scans[rows.Len()%len(w.scans)]
	if !slot.matches(rows) {
		// A single list and no keyword arguments always satisfy enumerate.
		pairs, _ := builtin.CallInternal(t, args, nil)
		*slot = rowScan{rows, pairs.(*starlark.List)}
	}
	result, items := w.list(rows.Len())
	for i := range items {
		items[i] = slot.pairs.Index(i)
	}
	return result
}
