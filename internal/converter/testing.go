package converter

import (
	"go/ast"
	"go/types"
)

// Adapt the subset of testing.TB used as a parameter in test helpers. Go's
// sealed interface is not available in Gno. The structural replacement exposes
// only Errorf, verified by the official toolchain on the strcase fixture.
// Other method sets and uses remain explicit blockers.
func testingTBPlans(g *group) map[*ast.File][]*ast.SelectorExpr {
	out := map[*ast.File][]*ast.SelectorExpr{}
	if g.pkg == nil || len(g.typeErr) > 0 {
		return out
	}
	isTB := func(t types.Type) bool {
		if t == nil {
			return false
		}
		n, ok := types.Unalias(t).(*types.Named)
		return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "testing" && n.Obj().Name() == "TB"
	}
	valid := true
	for _, f := range g.files {
		if !g.testFiles[f] {
			continue
		}
		parents := map[ast.Node]ast.Node{}
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if len(stack) > 0 {
				parents[n] = stack[len(stack)-1]
			}
			stack = append(stack, n)
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					if pn, ok := g.info.Uses[id].(*types.PkgName); ok && pn.Imported().Path() == "testing" && x.Sel.Name == "TB" {
						field, ok := parents[x].(*ast.Field)
						if !ok || field.Type != x {
							valid = false
							return false
						}
						fl, ok := parents[field].(*ast.FieldList)
						if !ok {
							valid = false
							return false
						}
						ft, ok := parents[fl].(*ast.FuncType)
						if !ok || ft.Params != fl {
							valid = false
							return false
						}
						out[f] = append(out[f], x)
					}
				}
			case *ast.Ident:
				if v, ok := g.info.Uses[x].(*types.Var); ok && isTB(v.Type()) {
					s, ok := parents[x].(*ast.SelectorExpr)
					if !ok || s.X != x || s.Sel.Name != "Errorf" {
						valid = false
						return false
					}
				}
			}
			return valid
		})
	}
	if !valid {
		return nil
	}
	return out
}

func (s *state) adaptTestingTB(nodes []*ast.SelectorExpr, name string, declare bool) {
	if len(nodes) == 0 {
		return
	}
	if declare {
		s.helpers[name] = "type " + name + " interface { Errorf(format string, args ...interface{}) }"
	}
	for _, n := range nodes {
		s.replace(n, name)
		s.diag(n, "change", "TESTING_TB", "Replaced testing.TB parameter with its used Errorf-only structural interface; validate migrated tests.")
	}
}

// If a test file uses testing.TB and no other testing identifiers, removing the
// import would be necessary. Refuse that case instead of generating an unused import.
func testingTBImportSafe(g *group, f *ast.File, nodes []*ast.SelectorExpr) bool {
	if len(nodes) == 0 {
		return false
	}
	count := 0
	for id, obj := range g.info.Uses {
		if id.Pos() < f.Pos() || id.Pos() >= f.End() {
			continue
		}
		if p, ok := obj.(*types.PkgName); ok && p.Imported().Path() == "testing" {
			count++
		}
	}
	return count > len(nodes)
}
