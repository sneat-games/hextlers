package match

import (
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

const unscopedCardEffect = "card effect requires the scoped runner"

func loadMatchModule(name, source string, scopedAuthority bool) (starlark.StringDict, error) {
	options := &syntax.FileOptions{}
	if !scopedAuthority {
		return starlark.ExecFileOptions(options, thread(100000), name, source, nil)
	}
	file, err := options.Parse(name, source, 0)
	if err != nil {
		return nil, err
	}
	for _, statement := range file.Stmts {
		if fn, ok := statement.(*syntax.DefStmt); ok && fn.Name.Name == "card_effect" {
			// Change only the authority instance, keeping the declaration and
			// all other helpers. CardPolicy compiles the original pinned source.
			pos := fn.Name.NamePos
			fn.Body = []syntax.Stmt{&syntax.ExprStmt{X: &syntax.CallExpr{
				Fn: &syntax.Ident{Name: "fail", NamePos: pos}, Lparen: pos, Rparen: pos,
				Args: []syntax.Expr{&syntax.Literal{Token: syntax.STRING, Value: unscopedCardEffect, TokenPos: pos}},
			}}}
		}
	}
	var noGlobals starlark.StringDict
	program, err := starlark.FileProgram(file, noGlobals.Has)
	if err != nil {
		return nil, err
	}
	globals, err := program.Init(thread(100000), nil)
	globals.Freeze()
	return globals, err
}
