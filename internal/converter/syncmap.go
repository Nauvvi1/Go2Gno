package converter

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
)

type syncMapPlan struct {
	selector         *ast.SelectorExpr
	pkg              *types.PkgName
	name, key, value string
}

// A private package variable can be adapted only when every use is a supported
// direct method call, key/value types agree, and the production package has no
// concurrency constructs. Concurrency tests remain explicitly incompatible.
func syncMapPlans(g *group, used map[string]bool) map[*ast.File][]syncMapPlan {
	result := map[*ast.File][]syncMapPlan{}
	if g.info == nil || g.pkg == nil || len(g.typeErr) > 0 {
		return result
	}
	hasSync := false
	for _, f := range g.files {
		for _, imp := range f.Imports {
			if imp.Path.Value == `"sync"` {
				hasSync = true
			}
		}
	}
	if !hasSync {
		return result
	}
	parents := map[ast.Node]ast.Node{}
	for _, f := range g.files {
		var stack []ast.Node
		concurrent := false
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if len(stack) > 0 {
				parents[n] = stack[len(stack)-1]
			}
			stack = append(stack, n)
			switch n.(type) {
			case *ast.GoStmt, *ast.ChanType, *ast.SendStmt, *ast.SelectStmt:
				concurrent = true
			}
			return true
		})
		// Tests can exercise intentionally unsupported concurrency. Production cannot.
		if concurrent && !isTestFile(f, g) {
			return result
		}
	}
	for _, f := range g.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, spec := range gd.Specs {
				v := spec.(*ast.ValueSpec)
				if len(v.Names) != 1 || v.Names[0].IsExported() {
					continue
				}
				obj := g.info.Defs[v.Names[0]]
				if obj == nil {
					continue
				}
				var sel *ast.SelectorExpr
				if len(v.Values) == 1 && v.Type == nil {
					if c, ok := v.Values[0].(*ast.CompositeLit); ok && len(c.Elts) == 0 {
						sel, _ = c.Type.(*ast.SelectorExpr)
					}
				} else if len(v.Values) == 0 {
					sel, _ = v.Type.(*ast.SelectorExpr)
				}
				if sel == nil || sel.Sel.Name != "Map" {
					continue
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok {
					continue
				}
				pn, ok := g.info.Uses[id].(*types.PkgName)
				if !ok || pn.Imported().Path() != "sync" {
					continue
				}
				var kt, vt types.Type
				valid := true
				uses := 0
				unify := func(dst *types.Type, e ast.Expr) bool {
					t := g.info.TypeOf(e)
					if t == nil {
						return false
					}
					t = types.Default(t)
					b, ok := t.(*types.Basic)
					if !ok || b.Info()&(types.IsString|types.IsInteger|types.IsBoolean) == 0 {
						return false
					}
					if *dst == nil {
						*dst = t
					}
					return types.Identical(*dst, t)
				}
				for ident, o := range g.info.Uses {
					if o != obj {
						continue
					}
					uses++
					method, ok := parents[ident].(*ast.SelectorExpr)
					if !ok || method.X != ident {
						valid = false
						break
					}
					call, ok := parents[method].(*ast.CallExpr)
					if !ok || call.Fun != method {
						valid = false
						break
					}
					switch method.Sel.Name {
					case "Store":
						valid = len(call.Args) == 2 && unify(&kt, call.Args[0]) && unify(&vt, call.Args[1])
					case "Load", "Delete":
						valid = len(call.Args) == 1 && unify(&kt, call.Args[0])
					default:
						valid = false
					}
					if !valid {
						break
					}
				}
				if !valid || uses == 0 || kt == nil || vt == nil {
					continue
				}
				name := "go2gnoSequentialMap"
				for i := 2; used[name]; i++ {
					name = fmt.Sprintf("go2gnoSequentialMap%d", i)
				}
				used[name] = true
				result[f] = append(result[f], syncMapPlan{sel, pn, name, kt.String(), vt.String()})
			}
		}
	}
	return result
}

// fileNames is set while parsing, so test detection does not depend on package name.
func isTestFile(f *ast.File, g *group) bool { return g.testFiles[f] }
func (s *state) applySync(p syncMapPlan) {
	s.replace(p.selector, p.name)
	s.removed[p.pkg]++
	s.helpers[p.name] = fmt.Sprintf(`type %[1]s struct { values map[%[2]s]%[3]s }
func (m *%[1]s) Store(k %[2]s,v %[3]s) {if m.values==nil {m.values=make(map[%[2]s]%[3]s)};m.values[k]=v}
func (m *%[1]s) Load(k %[2]s)(interface{},bool){v,ok:=m.values[k];if !ok{return nil,false};return v,true}
func (m *%[1]s) Delete(k %[2]s){delete(m.values,k)}`, p.name, p.key, p.value)
	s.diag(p.selector, "change", "SYNC_MAP", "Replaced private sync.Map with a typed sequential map wrapper; Load preserves interface result and missing-key behavior.")
	s.diag(p.selector, "warning", "SEQUENTIAL_MAP", "Synchronization removed for Gno's sequential execution. Concurrent Go behavior is not preserved.")
}
