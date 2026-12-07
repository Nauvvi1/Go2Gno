package converter

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

// Move initialization of simple executable-private state into its sole caller.
// This is deliberately not a cross-realm ownership bypass. The state is newly
// allocated by main. The source package remains immutable, and its imports
// and init sequence are preserved. Other uses are blocked by CROSS_PACKAGE_STATE.
func prepareOwnedState(req Request, fs *token.FileSet, groups map[string]*group, sources map[string]string) (Request, map[string]string) {
	if !req.executableScope || req.Architecture == "realm" || len(groups) < 2 {
		return req, nil
	}
	var root *group
	for _, g := range groups {
		if g.dir == "." && g.name == "main" {
			root = g
		}
	}
	if root == nil || root.pkg == nil {
		return req, nil
	}
	foreign := map[*types.Package]bool{}
	summaries := map[*types.Func]map[int]bool{}
	for _, g := range groups {
		if g.pkg == nil || len(g.typeErr) > 0 {
			return req, nil
		}
		foreign[g.pkg] = true
		aliasWritesProfile(g, nil, nil, true, summaries)
	}
	if len(aliasWritesProfile(root, summaries, foreign, false, nil)) == 0 {
		return req, nil
	}
	var main *ast.FuncDecl
	var mainFile *ast.File
	for _, f := range root.files {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "main" && fn.Body != nil {
				main = fn
				mainFile = f
			}
		}
	}
	if main == nil {
		return req, nil
	}
	// Deterministic ordering when multiple candidates exist.
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		g := groups[key]
		if g == root {
			continue
		}
		for _, f := range g.files {
			if g.testFiles[f] {
				continue
			}
			for _, decl := range f.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, spec := range gd.Specs {
					v, ok := spec.(*ast.ValueSpec)
					if !ok || len(v.Names) != 1 || len(v.Values) != 1 {
						continue
					}
					obj, ok := g.info.Defs[v.Names[0]].(*types.Var)
					if !ok || !obj.Exported() {
						continue
					}
					lit, ok := v.Values[0].(*ast.CompositeLit)
					if !ok || !simpleOwnedLiteral(g, obj.Type(), lit) {
						continue
					}
					getters := map[*types.Func]*ast.Ident{}
					for _, gf := range g.files {
						for _, d := range gf.Decls {
							fn, ok := d.(*ast.FuncDecl)
							if !ok || fn.Recv != nil || fn.Body == nil || len(fn.Body.List) != 1 {
								continue
							}
							ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
							if !ok || len(ret.Results) != 1 {
								continue
							}
							id, ok := ret.Results[0].(*ast.Ident)
							if !ok || g.info.Uses[id] != obj {
								continue
							}
							fo, ok := g.info.Defs[fn.Name].(*types.Func)
							if !ok || !fo.Exported() {
								continue
							}
							sig := fo.Type().(*types.Signature)
							if sig.Params().Len() == 0 && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), obj.Type()) {
								getters[fo] = id
							}
						}
					}
					used := map[*ast.Ident]bool{}
					for _, id := range getters {
						used[id] = true
					}
					var replace []ast.Node
					var qualifier string
					ast.Inspect(main.Body, func(n ast.Node) bool {
						switch x := n.(type) {
						case *ast.CallExpr:
							sel, ok := x.Fun.(*ast.SelectorExpr)
							if !ok || len(x.Args) != 0 {
								return true
							}
							fo, ok := root.info.Uses[sel.Sel].(*types.Func)
							if !ok || getters[fo] == nil {
								return true
							}
							id, ok := sel.X.(*ast.Ident)
							if !ok {
								return true
							}
							pn, ok := root.info.Uses[id].(*types.PkgName)
							if !ok || pn.Imported() != g.pkg {
								return true
							}
							if qualifier != "" && qualifier != id.Name {
								return true
							}
							qualifier = id.Name
							used[sel.Sel] = true
							replace = append(replace, x)
							return false
						case *ast.SelectorExpr:
							if root.info.Uses[x.Sel] != obj {
								return true
							}
							id, ok := x.X.(*ast.Ident)
							if !ok {
								return true
							}
							pn, ok := root.info.Uses[id].(*types.PkgName)
							if !ok || pn.Imported() != g.pkg {
								return true
							}
							if qualifier != "" && qualifier != id.Name {
								return true
							}
							qualifier = id.Name
							used[x.Sel] = true
							replace = append(replace, x)
							return false
						}
						return true
					})
					if len(replace) == 0 || qualifier == "" {
						continue
					}
					safe := true
					for _, other := range groups {
						for id, o := range other.info.Uses {
							fo, isFunc := o.(*types.Func)
							if (o == obj || (isFunc && getters[fo] != nil)) && !used[id] {
								safe = false
								break
							}
						}
					}
					if !safe {
						continue
					}
					// Only proceed if the identified object is actually mutated, not just read.
					// The general foreign analysis is rerun on the result; ambiguous cases
					// remain blocked rather than silently changing ownership.
					names := map[string]bool{}
					for _, other := range []*group{root, g} {
						for _, of := range other.files {
							ast.Inspect(of, func(n ast.Node) bool {
								if id, ok := n.(*ast.Ident); ok {
									names[id.Name] = true
								}
								return true
							})
						}
					}
					unique := func(base string) string {
						n := base
						for i := 2; names[n]; i++ {
							n = base + strings.Repeat("X", i-1)
						}
						names[n] = true
						return n
					}
					local := unique("go2gnoOwnedState")
					factory := unique("Go2GnoNewOwnedState")
					sourceFile := fs.File(f.Pos())
					callerFile := fs.File(mainFile.Pos())
					init := sources[sourceFile.Name()][sourceFile.Offset(lit.Pos()):sourceFile.Offset(lit.End())]
					// Use a fresh value from a factory instead of returning the package's
					// persisted object. The original package initialization is unchanged.
					typ := types.TypeString(obj.Type(), nil)
					edits := map[string][]edit{}
					for _, n := range replace {
						edits[callerFile.Name()] = append(edits[callerFile.Name()], edit{callerFile.Offset(n.Pos()), callerFile.Offset(n.End()), local})
					}
					pos := callerFile.Offset(main.Body.Lbrace) + 1
					edits[callerFile.Name()] = append(edits[callerFile.Name()], edit{pos, pos, "\n" + local + ":=" + qualifier + "." + factory + "()\n"})
					end := len(sources[sourceFile.Name()])
					edits[sourceFile.Name()] = append(edits[sourceFile.Name()], edit{end, end, "\nfunc " + factory + "() " + typ + " { return " + init + " }\n"})
					files := append([]File(nil), req.Files...)
					originals := map[string]string{}
					for i, file := range files {
						if es := edits[file.Name]; len(es) > 0 {
							originals[file.Name] = file.Content
							files[i].Content = patched(file.Content, es)
						}
					}
					if len(originals) != 2 {
						continue
					}
					req.Files = files
					return req, originals
				}
			}
		}
	}
	return req, nil
}

// Map/slice of scalar predeclared types, with compile-time constant elements.
// No calls, pointers, shared nested backing stores, named types or init effects.
func simpleOwnedLiteral(g *group, t types.Type, lit *ast.CompositeLit) bool {
	scalar := func(t types.Type) bool {
		b, ok := types.Unalias(t).(*types.Basic)
		return ok && b.Info()&(types.IsBoolean|types.IsInteger|types.IsFloat|types.IsString) != 0 && b.Kind() != types.Uintptr
	}
	switch x := types.Unalias(t).(type) {
	case *types.Map:
		if !scalar(x.Key()) || !scalar(x.Elem()) {
			return false
		}
	case *types.Slice:
		if !scalar(x.Elem()) {
			return false
		}
	default:
		return false
	}
	if !types.Identical(g.info.TypeOf(lit), t) {
		return false
	}
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			if g.info.Types[kv.Key].Value == nil || g.info.Types[kv.Value].Value == nil {
				return false
			}
		} else if g.info.Types[e].Value == nil {
			return false
		}
	}
	return true
}
