package packs

import (
	"fmt"
	"strings"

	"go.starlark.net/syntax"
)

// CardRequirements lists the permitted reads for each local card and phase.
// specscore:implements feature/progress-cards#req:card-read-scopes
type CardRequirements map[string]map[string][]string

func inspectCardRequirements(filename, source string, m manifest) (CardRequirements, error) {
	// The pinned parser bounds bracket nesting and recursive parse calls.
	file, err := (&syntax.FileOptions{}).Parse(filename, source, 0)
	if err != nil {
		return nil, err
	}
	var literal syntax.Expr
	var effect *syntax.DefStmt
	for _, stmt := range file.Stmts {
		switch s := stmt.(type) {
		case *syntax.AssignStmt:
			if id, ok := s.LHS.(*syntax.Ident); ok && id.Name == "CARD_REQUIREMENTS" {
				if literal != nil || s.Op != syntax.EQ {
					return nil, fmt.Errorf("expected one literal CARD_REQUIREMENTS assignment")
				}
				literal = s.RHS
				continue
			}
		case *syntax.DefStmt:
			if s.Name.Name == "card_effect" {
				if effect != nil {
					return nil, fmt.Errorf("expected one card_effect function")
				}
				effect = s
			}
		}
		if referencesCardRequirements(stmt) {
			return nil, fmt.Errorf("CARD_REQUIREMENTS may only be assigned as a module literal")
		}
	}
	// Older manifests and receipts omit both parts of the scoped API.
	if literal == nil && effect == nil {
		return nil, nil
	}
	if literal == nil || !validCardEffect(effect) {
		return nil, fmt.Errorf("expected CARD_REQUIREMENTS and a card_effect function with four positional parameters")
	}
	cards, err := cardLiteralEntries(literal)
	if err != nil || len(cards) != len(m.ProgressCards) {
		return nil, fmt.Errorf("CARD_REQUIREMENTS must describe each of the pack's cards once")
	}
	out := make(CardRequirements, len(cards))
	for _, c := range m.ProgressCards {
		phases, err := cardLiteralEntries(cards[c.ID])
		if err != nil || len(phases) == 0 || len(phases) > 32 {
			return nil, fmt.Errorf("card %s needs 1–32 uniquely named read phases", c.ID)
		}
		out[c.ID] = make(map[string][]string, len(phases))
		for name, expr := range phases {
			needs, err := cardReadList(m.ID, expr)
			if err != nil {
				return nil, fmt.Errorf("card %s phase %s: %w", c.ID, name, err)
			}
			out[c.ID][name] = needs
		}
	}
	return out, nil
}

func referencesCardRequirements(stmt syntax.Stmt) bool {
	found := false
	var visit func(syntax.Node) bool
	visit = func(node syntax.Node) bool {
		switch n := node.(type) {
		case *syntax.Ident:
			found = found || n.Name == "CARD_REQUIREMENTS"
		case *syntax.DefStmt:
			// Default expressions are evaluated at module initialization.
			syntax.Walk(n.Name, visit)
			for _, param := range n.Params {
				syntax.Walk(param, visit)
			}
			return false
		}
		return !found
	}
	syntax.Walk(stmt, visit)
	return found
}

func validCardEffect(effect *syntax.DefStmt) bool {
	if effect == nil || len(effect.Params) != 4 {
		return false
	}
	names := make(map[string]bool, len(effect.Params))
	for _, param := range effect.Params {
		id, ok := param.(*syntax.Ident)
		if !ok || names[id.Name] {
			return false
		}
		names[id.Name] = true
	}
	return true
}

func cardLiteralEntries(expr syntax.Expr) (map[string]syntax.Expr, error) {
	dict, ok := expr.(*syntax.DictExpr)
	if !ok {
		return nil, fmt.Errorf("expected a literal dictionary")
	}
	out := make(map[string]syntax.Expr, len(dict.List))
	for _, expr := range dict.List {
		entry := expr.(*syntax.DictEntry) // Always a DictEntry in a parsed DictExpr.
		key := cardLiteralString(entry.Key)
		if len(key) > 64 || !actionName.MatchString(key) || out[key] != nil {
			return nil, fmt.Errorf("invalid or duplicate dictionary key %q", key)
		}
		out[key] = entry.Value
	}
	return out, nil
}

func cardLiteralString(expr syntax.Expr) string {
	if literal, ok := expr.(*syntax.Literal); ok && literal.Token == syntax.STRING {
		return literal.Value.(string)
	}
	return ""
}

func cardReadList(pack string, expr syntax.Expr) ([]string, error) {
	list, ok := expr.(*syntax.ListExpr)
	if !ok || len(list.List) > 32 {
		return nil, fmt.Errorf("expected a literal list of up to 32 read needs")
	}
	out := make([]string, 0, len(list.List))
	seen := map[string]bool{}
	for _, expr := range list.List {
		token := cardLiteralString(expr)
		if !validCardNeed(pack, token) || seen[token] {
			return nil, fmt.Errorf("unknown or duplicate read need %q", token)
		}
		seen[token] = true
		out = append(out, token)
	}
	return out, nil
}

func validCardNeed(pack, token string) bool {
	scope, domain, _ := strings.Cut(token, ":")
	switch scope {
	case "public":
		switch domain {
		case "turn", "seats", "scores", "map-geometry", "terrain", "sites", "roads", "progress-counts", "knight-readiness", "piece-stock", "rules":
			return true
		}
		fact, owned := strings.CutPrefix(domain, pack+".")
		return owned && len(fact) <= 64 && actionName.MatchString(fact)
	case "actor", "responder":
		return domain == "progress-hand" || domain == "resources" || domain == "commodities"
	case "target":
		switch domain {
		case "progress-hand", "resources", "commodities", "resource-count", "commodity-count", "blind-card":
			return true
		}
	case "server":
		switch domain {
		case "progress-choice", "progress-queue", "progress-deck", "progress-turn", "entropy", "resource-supply":
			return true
		}
	}
	return false
}
