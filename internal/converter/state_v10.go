package converter

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Track package-owned reference values across local assignments, return values,
// and calls to functions in the same package. This is a conservative may-alias
// analysis, not a proof of safety: it deliberately ignores assignment ordering.
func aliasWrites(g *group) []ast.Node {
	return aliasWritesProfile(g, nil, nil, true, nil)
}

// A separate foreign-state pass uses package-owned return summaries from the
// other packages. It does not confuse freshly allocated return values with
// references into persistent package storage.
func aliasWritesProfile(g *group, seeds map[*types.Func]map[int]bool, foreign map[*types.Package]bool, own bool, summary map[*types.Func]map[int]bool) []ast.Node {
	if g.pkg == nil || g.info == nil {
		return nil
	}
	var bodies []ast.Node
	funcs := map[*types.Func]*ast.FuncDecl{}
	for _, f := range g.files {
		if g.testFiles[f] {
			continue
		}
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				if x.Body != nil && x.Name.Name != "init" {
					bodies = append(bodies, x)
					if o, ok := g.info.Defs[x.Name].(*types.Func); ok {
						funcs[o] = x
					}
				}
			case *ast.GenDecl:
				if x.Tok == token.VAR {
					ast.Inspect(x, func(n ast.Node) bool {
						if l, ok := n.(*ast.FuncLit); ok {
							bodies = append(bodies, l)
							return false
						}
						return true
					})
				}
			}
		}
	}
	if len(bodies) == 0 {
		return nil
	}
	vars := map[types.Object]bool{}
	returns := map[*types.Func]map[int]bool{}
	for f, indexes := range seeds {
		if f.Pkg() == g.pkg || !foreign[f.Pkg()] {
			continue
		}
		copyIndexes := map[int]bool{}
		for i, yes := range indexes {
			copyIndexes[i] = yes
		}
		returns[f] = copyIndexes
	}
	functionValues := map[types.Object]map[*types.Func]bool{}
	obj := func(id *ast.Ident) types.Object {
		if id == nil {
			return nil
		}
		if o := g.info.Defs[id]; o != nil {
			return o
		}
		return g.info.Uses[id]
	}
	isGlobal := func(o types.Object) bool {
		v, ok := o.(*types.Var)
		return ok && v.Pkg() != nil && ((own && v.Pkg() == g.pkg) || (v.Pkg() != g.pkg && foreign[v.Pkg()])) && v.Parent() == v.Pkg().Scope()
	}
	refs := func(t types.Type, _ map[types.Type]bool) bool {
		if t == nil {
			return false
		}
		switch t.Underlying().(type) {
		case *types.Pointer, *types.Map, *types.Slice, *types.Interface, *types.Chan, *types.Signature:
			return true
		}
		return false
	}
	// Distinguish an object containing a reference to package state from a
	// reference to package state itself. A local wrapper's own fields remain
	// local; only accesses through an aliased field/element are shared.
	contained := map[types.Object]map[string]bool{}
	var location func(ast.Expr) (types.Object, string)
	location = func(e ast.Expr) (types.Object, string) {
		switch x := e.(type) {
		case *ast.Ident:
			return obj(x), ""
		case *ast.SelectorExpr:
			o, p := location(x.X)
			return o, p + "." + x.Sel.Name
		case *ast.IndexExpr:
			o, p := location(x.X)
			return o, p + "[]"
		case *ast.StarExpr:
			return location(x.X)
		case *ast.ParenExpr:
			return location(x.X)
		}
		return nil, ""
	}
	fieldAlias := func(e ast.Expr) bool {
		o, p := location(e)
		if p == "" {
			return false
		}
		for q := range contained[o] {
			if p == q || strings.HasPrefix(p, q+".") || strings.HasPrefix(p, q+"[") {
				return true
			}
		}
		return false
	}
	var callable func(ast.Expr) *types.Func
	callable = func(e ast.Expr) *types.Func {
		switch x := e.(type) {
		case *ast.Ident:
			f, _ := obj(x).(*types.Func)
			if f == nil && len(functionValues[obj(x)]) == 1 {
				for candidate := range functionValues[obj(x)] {
					return candidate
				}
			}
			return f
		case *ast.SelectorExpr:
			f, _ := obj(x.Sel).(*types.Func)
			return f
		case *ast.ParenExpr:
			return callable(x.X)
		case *ast.IndexExpr:
			return callable(x.X)
		case *ast.IndexListExpr:
			return callable(x.X)
		}
		return nil
	}
	var owned func(ast.Expr) bool
	owned = func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.Ident:
			return isGlobal(obj(x)) || vars[obj(x)]
		case *ast.SelectorExpr:
			return isGlobal(obj(x.Sel)) || owned(x.X) || fieldAlias(e)
		case *ast.IndexExpr:
			return owned(x.X) || fieldAlias(e)
		case *ast.StarExpr:
			return owned(x.X)
		case *ast.SliceExpr:
			return owned(x.X)
		case *ast.ParenExpr:
			return owned(x.X)
		case *ast.UnaryExpr:
			return x.Op == token.AND && owned(x.X)
		case *ast.TypeAssertExpr:
			return owned(x.X)
		case *ast.CallExpr:
			if tv, ok := g.info.Types[x.Fun]; ok && tv.IsType() && len(x.Args) == 1 {
				return owned(x.Args[0])
			}
			return returns[callable(x.Fun)][0]
		}
		return false
	}
	alias := func(e ast.Expr) bool { return e != nil && owned(e) && refs(g.info.TypeOf(e), map[types.Type]bool{}) }
	// Collect only reference-bearing paths, not the whole aggregate value.
	var nestedPaths func(ast.Expr, int) []string
	nestedPaths = func(e ast.Expr, depth int) []string {
		if e == nil || depth > 8 {
			return nil
		}
		var paths []string
		if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
			return nestedPaths(u.X, depth+1)
		}
		if c, ok := e.(*ast.CompositeLit); ok {
			t := g.info.TypeOf(c)
			var st *types.Struct
			if t != nil {
				st, _ = t.Underlying().(*types.Struct)
			}
			for i, el := range c.Elts {
				prefix := "[]"
				if st != nil && i < st.NumFields() {
					prefix = "." + st.Field(i).Name()
				}
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if st != nil {
						if id, ok := kv.Key.(*ast.Ident); ok {
							prefix = "." + id.Name
						}
					}
					el = kv.Value
				}
				if alias(el) {
					paths = append(paths, prefix)
				} else {
					for _, p := range nestedPaths(el, depth+1) {
						paths = append(paths, prefix+p)
					}
				}
			}
			return paths
		}
		o, p := location(e)
		for q := range contained[o] {
			if strings.HasPrefix(q, p) && len(q) > len(p) {
				tail := q[len(p):]
				if p == "" || strings.HasPrefix(tail, ".") || strings.HasPrefix(tail, "[") {
					paths = append(paths, tail)
				}
			}
		}
		return paths
	}
	tupleAlias := func(e ast.Expr, i int) bool {
		if call, ok := e.(*ast.CallExpr); ok {
			return returns[callable(call.Fun)][i]
		}
		if a, ok := e.(*ast.TypeAssertExpr); ok {
			return i == 0 && alias(a.X)
		}
		if ix, ok := e.(*ast.IndexExpr); ok {
			return i == 0 && owned(ix.X)
		}
		return false
	}
	// Fixed point across all function bodies, with bounded passes for large inputs.
	for pass := 0; pass < 24; pass++ {
		changed := false
		mark := func(o types.Object) {
			if o != nil && !isGlobal(o) && !vars[o] {
				vars[o] = true
				changed = true
			}
		}
		addPath := func(o types.Object, p string) {
			if o == nil || isGlobal(o) || p == "" || len(p) > 160 {
				return
			}
			if contained[o] == nil {
				contained[o] = map[string]bool{}
			}
			if !contained[o][p] {
				contained[o][p] = true
				changed = true
			}
		}
		bind := func(o types.Object, e ast.Expr) {
			if o == nil || e == nil {
				return
			}
			if alias(e) {
				mark(o)
			}
			for _, p := range nestedPaths(e, 0) {
				addPath(o, p)
			}
			if f := callable(e); f != nil {
				if functionValues[o] == nil {
					functionValues[o] = map[*types.Func]bool{}
				}
				if !functionValues[o][f] {
					functionValues[o][f] = true
					changed = true
				}
				if sel, ok := e.(*ast.SelectorExpr); ok && alias(sel.X) {
					if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() != nil {
						mark(sig.Recv())
					}
				}
			}
		}
		for _, body := range bodies {
			var current *types.Func
			if f, ok := body.(*ast.FuncDecl); ok {
				current, _ = obj(f.Name).(*types.Func)
			}
			// Return statements in a nested function literal do not belong to
			// the enclosing function. Track nested depth explicitly.
			var stack []ast.Node
			ast.Inspect(body, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				stack = append(stack, n)
				switch x := n.(type) {
				case *ast.AssignStmt:
					if len(x.Lhs) == len(x.Rhs) {
						for i, l := range x.Lhs {
							if id, ok := l.(*ast.Ident); ok {
								bind(obj(id), x.Rhs[i])
							} else {
								o, p := location(l)
								if alias(x.Rhs[i]) {
									addPath(o, p)
								}
								for _, q := range nestedPaths(x.Rhs[i], 0) {
									addPath(o, p+q)
								}
							}
						}
					}
					if len(x.Rhs) == 1 && len(x.Lhs) > 1 {
						for i, l := range x.Lhs {
							if tupleAlias(x.Rhs[0], i) {
								if id, ok := l.(*ast.Ident); ok {
									mark(obj(id))
								}
							}
						}
					}
				case *ast.ValueSpec:
					if len(x.Names) == len(x.Values) {
						for i, id := range x.Names {
							bind(obj(id), x.Values[i])
						}
					}
					if len(x.Values) == 1 && len(x.Names) > 1 {
						for i, id := range x.Names {
							if tupleAlias(x.Values[0], i) {
								mark(obj(id))
							}
						}
					}
				case *ast.RangeStmt:
					if alias(x.X) {
						if id, ok := x.Value.(*ast.Ident); ok && refs(g.info.TypeOf(id), map[types.Type]bool{}) {
							mark(obj(id))
						}
					}
				case *ast.ReturnStmt:
					if current == nil {
						break
					}
					nested := false
					for _, p := range stack[1:] {
						if _, ok := p.(*ast.FuncLit); ok {
							nested = true
							break
						}
					}
					if nested {
						break
					}
					sig := current.Type().(*types.Signature)
					for i := 0; i < sig.Results().Len(); i++ {
						hit := false
						if len(x.Results) == sig.Results().Len() {
							hit = alias(x.Results[i])
						} else if len(x.Results) == 1 {
							hit = tupleAlias(x.Results[0], i)
						} else if len(x.Results) == 0 {
							hit = vars[sig.Results().At(i)]
						}
						if hit && !returns[current][i] {
							if returns[current] == nil {
								returns[current] = map[int]bool{}
							}
							returns[current][i] = true
							changed = true
						}
					}
				case *ast.CallExpr:
					f := callable(x.Fun)
					var sig *types.Signature
					if funcs[f] != nil {
						sig, _ = f.Type().(*types.Signature)
					} else if lit, ok := x.Fun.(*ast.FuncLit); ok {
						sig, _ = g.info.TypeOf(lit).(*types.Signature)
					}
					if sig != nil {
						for i, a := range x.Args {
							j := i
							if sig.Variadic() && j >= sig.Params().Len()-1 {
								j = sig.Params().Len() - 1
							}
							if j >= 0 && j < sig.Params().Len() {
								if alias(a) {
									mark(sig.Params().At(j))
								}
								for _, p := range nestedPaths(a, 0) {
									addPath(sig.Params().At(j), p)
								}
							}
						}
						if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sig.Recv() != nil {
							if owned(sel.X) {
								mark(sig.Recv())
							}
							for _, p := range nestedPaths(sel.X, 0) {
								addPath(sig.Recv(), p)
							}
						}
					}
				}
				return true
			})
		}
		if !changed {
			break
		}
	}
	if summary != nil {
		for f, indexes := range returns {
			if f.Pkg() != g.pkg {
				continue
			}
			if summary[f] == nil {
				summary[f] = map[int]bool{}
			}
			for i, yes := range indexes {
				if yes {
					summary[f][i] = true
				}
			}
		}
	}
	// Bare assignment to a local alias changes the reference, not its backing
	// object. Indexed/field/deref writes and mutating builtins change the object.
	write := func(e ast.Expr) bool {
		if id, ok := e.(*ast.Ident); ok {
			return isGlobal(obj(id))
		}
		switch x := e.(type) {
		case *ast.SelectorExpr:
			return isGlobal(obj(x.Sel)) || owned(x.X)
		case *ast.IndexExpr:
			return owned(x.X)
		case *ast.StarExpr:
			return owned(x.X)
		}
		return owned(e)
	}
	var out []ast.Node
	seen := map[token.Pos]bool{}
	for _, body := range bodies {
		ast.Inspect(body, func(n ast.Node) bool {
			hit := false
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, e := range x.Lhs {
					if write(e) {
						hit = true
					}
				}
			case *ast.IncDecStmt:
				hit = write(x.X)
			case *ast.RangeStmt:
				if x.Tok == token.ASSIGN {
					hit = write(x.Key) || write(x.Value)
				}
			case *ast.CallExpr:
				if id, ok := x.Fun.(*ast.Ident); ok {
					if b, ok := obj(id).(*types.Builtin); ok && len(x.Args) > 0 && alias(x.Args[0]) {
						switch b.Name() {
						case "delete", "clear", "copy", "append":
							hit = true
						}
					}
				}
				if sel, ok := x.Fun.(*ast.SelectorExpr); own && ok && alias(sel.X) {
					if f := callable(sel); f != nil && funcs[f] == nil {
						sig, _ := f.Type().(*types.Signature)
						if sig != nil && sig.Recv() != nil {
							hit = true
						}
					}
				}
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok && len(x.Args) > 0 && alias(x.Args[0]) {
					if id, ok := sel.X.(*ast.Ident); ok {
						if p, ok := obj(id).(*types.PkgName); ok {
							switch p.Imported().Path() + "." + sel.Sel.Name {
							case "slices.Sort", "slices.SortFunc", "slices.SortStableFunc", "slices.Reverse", "slices.Delete", "slices.DeleteFunc", "slices.Compact", "slices.CompactFunc", "slices.Insert", "slices.Replace", "maps.Copy", "maps.DeleteFunc", "sort.Sort", "sort.Stable", "sort.Slice", "sort.SliceStable", "sort.Ints", "sort.Strings", "sort.Float64s":
								hit = true
							}
						}
					}
				}
			}
			if hit && !seen[n.Pos()] {
				seen[n.Pos()] = true
				out = append(out, n)
			}
			return true
		})
	}
	return out
}
