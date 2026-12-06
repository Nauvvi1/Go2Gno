package converter

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Restricted synchronous range-over-function lowering. Nonlocal exits and defer are not supported.
func (s *state) rangeIterator(v *ast.RangeStmt, sig *types.Signature) bool {
	if sig.Params().Len() != 1 || sig.Results().Len() != 0 || sig.Variadic() {
		return false
	}
	y, ok := sig.Params().At(0).Type().Underlying().(*types.Signature)
	if !ok || y.Variadic() || y.Params().Len() > 2 || y.Results().Len() != 1 || !types.Identical(y.Results().At(0).Type(), types.Typ[types.Bool]) {
		return false
	}
	vars := []ast.Expr{v.Key, v.Value}
	var params, names, values []string
	for i := 0; i < y.Params().Len(); i++ {
		typ, ok := s.typeText(y.Params().At(i).Type())
		if !ok {
			return false
		}
		name := s.name("Yield")
		params = append(params, name+" "+typ)
		if vars[i] != nil {
			id, ok := vars[i].(*ast.Ident)
			if !ok {
				return false
			}
			if id.Name != "_" {
				names = append(names, id.Name)
				values = append(values, name)
			}
		}
	}
	if v.Key != nil && y.Params().Len() == 0 || v.Value != nil && y.Params().Len() < 2 {
		return false
	}
	assign := ""
	if len(names) > 0 {
		op := " := "
		if v.Tok == token.ASSIGN {
			op = " = "
		} else if v.Tok != token.DEFINE {
			return false
		}
		assign = strings.Join(names, ", ") + op + strings.Join(values, ", ") + "\n"
	}
	var branches []*ast.BranchStmt
	safe, nested := true, false
	ast.Inspect(v.Body, func(n ast.Node) bool {
		if !safe {
			return false
		}
		switch b := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.CallExpr:
			if id, ok := b.Fun.(*ast.Ident); ok && s.info.Uses[id] == types.Universe.Lookup("recover") {
				safe = false
			}
		case *ast.ReturnStmt, *ast.DeferStmt, *ast.LabeledStmt:
			safe = false
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			nested = true
		case *ast.BranchStmt:
			if b.Label != nil || (b.Tok != token.BREAK && b.Tok != token.CONTINUE) {
				safe = false
			} else {
				branches = append(branches, b)
			}
		}
		return safe
	})
	if !safe || nested && len(branches) > 0 {
		return false
	}
	it, active, stopped, yielding := s.name("Iterator"), s.name("Active"), s.name("Stopped"), s.name("Yielding")
	prefix := "{\n" + it + " := "
	suffix := "\n" + active + " := true\n" + stopped + " := false\n" + yielding + " := false\n" + it + "(func(" + strings.Join(params, ", ") + ") bool {\nif !" + active + " || " + stopped + " || " + yielding + " { panic(\"invalid iterator yield\") }\n" + yielding + " = true\n" + assign
	s.edits = append(s.edits, edit{s.file.Offset(v.For), s.file.Offset(v.X.Pos()), prefix}, edit{s.file.Offset(v.X.End()), s.file.Offset(v.Body.Lbrace) + 1, suffix}, edit{s.file.Offset(v.Body.Rbrace), s.file.Offset(v.Body.Rbrace) + 1, "\n" + yielding + " = false\nreturn true\n})\n" + active + " = false\nif " + yielding + " {panic(\"iterator recovered body panic\")}\n}"})
	for _, b := range branches {
		if b.Tok == token.BREAK {
			s.replace(b, yielding+" = false; "+stopped+" = true; return false")
		} else {
			s.replace(b, yielding+" = false; return true")
		}
	}
	s.diag(v, "change", "RANGE_FUNC_LOWERED", "Lowered synchronous iterator range to a guarded callback; verify iterator does not escape, run concurrently or recover body panics.")
	return true
}
