package match

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	sj "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"
)

const (
	nativeResult    = "hextlers.native-result"
	maxRuleArgBytes = 128
)

// The adapter's input token is unwrapped at json.decode, and cannot be
// constructed by rule or bot code. Other JSON operations keep their semantics.
type nativeInput struct{ starlark.Value }

var nativeJSON = &starlarkstruct.Module{Name: "json", Members: starlark.StringDict{
	"decode": starlark.NewBuiltin("json.decode", func(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if len(args) == 1 && len(kwargs) == 0 {
			if state, ok := args[0].(nativeInput); ok {
				return state.Value, nil
			}
		}
		return starlark.Call(t, sj.Module.Members["decode"], args, kwargs)
	}),
	"encode": starlark.NewBuiltin("json.encode", func(t *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if t.Local(nativeResult) != nil {
			var value starlark.Value
			if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 1, &value); err != nil {
				return nil, err
			}
			return value, nil
		}
		return starlark.Call(t, sj.Module.Members["encode"], args, kwargs)
	}),
	"encode_indent": sj.Module.Members["encode_indent"],
	"indent":        sj.Module.Members["indent"],
}}

// Retained adapters with the decode-in, encode-on-return convention can
// exchange values with the runner. Adapters using the wire string itself or
// consuming the encoded result internally keep the original JSON interface.
func acceptsNativeState(file *syntax.File) bool {
	var invoke *syntax.DefStmt
	for _, stmt := range file.Stmts {
		if def, ok := stmt.(*syntax.DefStmt); ok && def.Name.Name == "invoke" {
			invoke = def
		}
	}
	if invoke == nil || len(invoke.Params) != 3 {
		return false
	}
	raw, ok := invoke.Params[0].(*syntax.Ident)
	first, firstOK := invoke.Body[0].(*syntax.AssignStmt)
	last, lastOK := invoke.Body[len(invoke.Body)-1].(*syntax.ReturnStmt)
	if !ok || !firstOK || !lastOK || jsonMember(last.Result, "encode") == nil {
		return false
	}
	decode, ok := first.RHS.(*syntax.CallExpr)
	if !ok || jsonMember(decode, "decode") == nil || len(decode.Args) != 1 {
		return false
	}
	rawUse, ok := decode.Args[0].(*syntax.Ident)
	if !ok || rawUse.Binding != raw.Binding {
		return false
	}

	allowed := make(map[*syntax.Ident]bool)
	eligible := true
	syntax.Walk(invoke, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.DefStmt:
			if n != invoke {
				eligible = false
			}
		case *syntax.ReturnStmt:
			if member := jsonMember(n.Result, "encode"); member != nil {
				allowed[member] = true
			} else {
				eligible = false
			}
		case *syntax.CallExpr:
			if member := jsonMember(n, "decode"); member != nil {
				allowed[member] = true
			}
		case *syntax.Ident:
			if n.Binding == raw.Binding && n != raw && n != rawUse {
				eligible = false
			}
		}
		return eligible
	})
	syntax.Walk(file, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok && id.Name == "json" && !allowed[id] {
			eligible = false
		}
		return eligible
	})
	return eligible
}

func jsonMember(expr syntax.Expr, name string) *syntax.Ident {
	call, ok := expr.(*syntax.CallExpr)
	if !ok {
		return nil
	}
	dot, ok := call.Fn.(*syntax.DotExpr)
	if !ok || dot.Name.Name != name {
		return nil
	}
	receiver, ok := dot.X.(*syntax.Ident)
	if !ok || receiver.Name != "json" {
		return nil
	}
	return receiver
}

// A canonical copy sorts keys, detaches aliases and converts iterable values
// to lists, as an encode/decode round trip would.
func copySnapshot(value starlark.Value) (starlark.Value, error) {
	return snapshotAgainst(value, nil)
}

// Comparison work has a separate allowance. A mismatch near the end of
// a nested list may otherwise rescan the same prefix at every depth.
type snapshotBudget struct {
	remaining, comparisons int
}

func snapshotAgainst(value, previous starlark.Value) (starlark.Value, error) {
	// Bound host-side work on malformed structures such as deeply nested
	// values or a small graph with exponentially many aliases.
	const limit = MaxStateBytes * 16
	budget := snapshotBudget{remaining: limit, comparisons: limit}
	var ancestors [256]starlark.Value
	return copyValue(value, previous, ancestors[:0], 0, &budget)
}

func copyValue(value, previous starlark.Value, path []starlark.Value, depth int, budget *snapshotBudget) (starlark.Value, error) {
	budget.remaining -= valueCost(value)
	if budget.remaining < 0 || depth >= cap(path) {
		return nil, fmt.Errorf("JSON structure is too large")
	}
	switch v := value.(type) {
	case *starlark.Dict:
		if slices.Contains(path, value) {
			return nil, fmt.Errorf("cycle in JSON structure")
		}
		path = append(path, value)
		ordered := true
		var previousKey starlark.String
		for key := range v.Entries() {
			key, ok := key.(starlark.String)
			if !ok {
				return nil, fmt.Errorf("JSON object key must be a string")
			}
			budget.remaining -= len(key)
			if budget.remaining < 0 {
				return nil, fmt.Errorf("JSON structure is too large")
			}
			ordered = ordered && previousKey <= key
			previousKey = key
		}
		entries := v.Entries()
		if !ordered {
			items := v.Items()
			slices.SortFunc(items, func(a, b starlark.Tuple) int {
				return strings.Compare(string(a[0].(starlark.String)), string(b[0].(starlark.String)))
			})
			entries = func(yield func(starlark.Value, starlark.Value) bool) {
				for _, item := range items {
					if !yield(item[0], item[1]) {
						return
					}
				}
			}
		}
		prior, _ := previous.(*starlark.Dict)
		next := starlark.NewDict(v.Len())
		for key, item := range entries {
			var old starlark.Value
			if prior != nil {
				old, _, _ = prior.Get(key)
			}
			child, err := copyValue(item, old, path, depth+1, budget)
			if err != nil {
				return nil, err
			}
			_ = next.SetKey(jsonString(key), child)
		}
		return next, nil
	case *starlark.List:
		if slices.Contains(path, value) {
			return nil, fmt.Errorf("cycle in JSON structure")
		}
		prior, _ := previous.(*starlark.List)
		if prior != nil && budget.comparisons > 0 {
			limit := min(budget.remaining, budget.comparisons)
			left := limit
			matched := sameArray(v, prior, &left)
			cost := limit - left
			budget.comparisons -= cost
			if matched {
				budget.remaining -= cost
				return prior, nil
			}
		}
		return copySequence(v, prior, append(path, value), depth, budget)
	case starlark.Tuple:
		return copySequence(v, nil, path, depth, budget)
	case starlark.Sequence:
		iter := v.Iterate()
		defer iter.Done()
		var items []starlark.Value
		var item starlark.Value
		for iter.Next(&item) {
			child, err := copyValue(item, nil, path, depth+1, budget)
			if err != nil {
				return nil, err
			}
			items = append(items, child)
		}
		return starlark.NewList(items), nil
	case starlark.NoneType, starlark.Int, starlark.Bool:
		return v, nil
	case starlark.String:
		return jsonString(value), nil
	case starlark.Float:
		if math.Abs(float64(v)) <= math.MaxFloat64 {
			return v, nil
		}
	}
	return nil, fmt.Errorf("cannot encode %s as JSON", value.Type())
}

func copySequence(value starlark.Indexable, prior *starlark.List, path []starlark.Value, depth int, budget *snapshotBudget) (*starlark.List, error) {
	if value.Len() > budget.remaining {
		return nil, fmt.Errorf("JSON structure is too large")
	}
	items := make([]starlark.Value, value.Len())
	for i := range items {
		var old starlark.Value
		if prior != nil && i < prior.Len() {
			old = prior.Index(i)
		}
		item, err := copyValue(value.Index(i), old, path, depth+1, budget)
		if err != nil {
			return nil, err
		}
		items[i] = item
	}
	return starlark.NewList(items), nil
}

func valueCost(value starlark.Value) int {
	switch value := value.(type) {
	case starlark.String:
		return 1 + len(value)
	case starlark.Int:
		// Avoid converting or formatting large integers only to count them.
		if _, ok := value.Int64(); !ok {
			return 1 + value.BigInt().BitLen()
		}
	}
	return 1
}

// Callers already checked the type. Keep the original boxed string for
// valid UTF-8 so copying a snapshot doesn't re-box every key and value.
func jsonString(value starlark.Value) starlark.Value {
	text := string(value.(starlark.String))
	if !utf8.ValidString(text) {
		return starlark.String(string([]rune(text)))
	}
	return value
}

func encodeValue(t *starlark.Thread, value starlark.Value) (string, error) {
	out, err := starlark.Call(t, sj.Module.Members["encode"], starlark.Tuple{value}, nil)
	if err != nil {
		return "", err
	}
	return string(out.(starlark.String)), nil
}

func decodeValue(value starlark.String) (starlark.Value, error) {
	return starlark.Call(thread(transitionSteps), sj.Module.Members["decode"], starlark.Tuple{value}, nil)
}

// specscore:implements feature/bots#req:shared-runtime
func (s *Session) Run(op, data string) (string, error) {
	return s.run(op, data, true)
}

func (s *Session) run(op, data string, wire bool) (string, error) {
	maxArgBytes := maxRuleArgBytes
	if op == "start" && (s.progress || s.development || s.robber) {
		maxArgBytes = maxStartBytes
	}
	if len(data) > maxArgBytes {
		return "", fmt.Errorf("oversize argument")
	}
	limit := uint64(transitionSteps)
	botDecision := op == "bot" || op == "decide" || op == "bankbot"
	readonly := botDecision || op == "progress-catalog" || op == "progress-number-tiles"
	if readonly {
		limit = decisionSteps
	}
	commit := !readonly && op != "quote"
	worker := thread(limit)
	var income *incomeCache
	if botDecision {
		income = new(incomeCache)
		*income = s.income
		worker.SetLocal(incomeCacheKey, income)
	}
	var input starlark.Value = s.state
	var prior starlark.Value
	if s.nativeAdapter {
		worker.SetLocal(nativeResult, true)
		if s.native != nil && s.state == s.nativeText {
			// Keep the authoritative snapshot immutable. A rules call and a
			// custom adapter may use any branch as private working memory.
			scratch := scratchPool.Get().(*snapshotScratch)
			defer scratch.release()
			worker.SetLocal(workspaceKey, scratch)
			if botDecision && s.readBoard {
				scratch.board, _ = s.native.(*starlark.Dict)
			}
			input = nativeInput{scratch.input(s.native, scratch.board)}
			if commit && op != "start" && s.canonical {
				prior = s.native
			}
		}
	}
	out, err := starlark.Call(worker, s.runner, starlark.Tuple{input, starlark.String(op), starlark.String(data)}, nil)
	if err != nil {
		return "", err
	}

	var next starlark.Value
	var result string
	if s.nativeAdapter {
		normalized, err := snapshotAgainst(out, prior)
		if err != nil {
			return "", err
		}
		if commit {
			next = normalized
			next.Freeze()
		}
		if wire || op == "start" || !commit {
			result, err = encodeValue(worker, out)
			if err != nil {
				return "", err
			}
		}
	} else {
		value, ok := out.(starlark.String)
		if !ok {
			return "", fmt.Errorf("adapter.invoke did not return JSON text")
		}
		result = string(value)
	}
	if op == "start" && (s.progress || s.development || s.robber) && !s.matchesProgressOpening(data, result) {
		return "", fmt.Errorf("progress opening stacks do not match the committed permutations")
	}
	if income != nil {
		s.income = *income
	} else if op == "start" {
		s.income = incomeCache{}
	}
	if commit {
		s.state = starlark.String(result)
		s.native, s.nativeText = next, s.state
		s.canonical = next != nil
	}
	return result, nil
}

func (s Session) CommittedState() string {
	if s.native != nil && s.state == "" {
		// A native commit is normalized and usable by the JSON encoder.
		text, _ := encodeValue(thread(transitionSteps), s.native)
		return text
	}
	return string(s.state)
}
