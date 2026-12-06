package converter

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Track package-owned reference values across local assignments, return values,
// and calls to functions in the same package. This is a conservative may-alias
// analysis, not a proof of safety: it deliberately ignores assignment ordering.
func aliasWrites(g *group) []ast.Node {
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
	returns := map[*types.Func]bool{}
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
		return ok && v.Pkg() == g.pkg && v.Parent() == g.pkg.Scope()
	}
	var refs func(types.Type, map[types.Type]bool) bool
	refs = func(t types.Type, seen map[types.Type]bool) bool {
		if t == nil || seen[t] {
			return false
		}
		seen[t] = true
		switch x := t.Underlying().(type) {
		case *types.Pointer, *types.Map, *types.Slice, *types.Interface, *types.Chan, *types.Signature:
			return true
		case *types.Array:
			return refs(x.Elem(), seen)
		case *types.Struct:
			for i := 0; i < x.NumFields(); i++ {
				if refs(x.Field(i).Type(), seen) {
					return true
				}
			}
		}
		return false
	}
	callable := func(e ast.Expr) *types.Func {
		switch x := e.(type) {
		case *ast.Ident:
			f, _ := obj(x).(*types.Func)
			return f
		case *ast.SelectorExpr:
			f, _ := obj(x.Sel).(*types.Func)
			return f
		}
		return nil
	}
	var owned func(ast.Expr) bool
	owned = func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.Ident:
			return isGlobal(obj(x)) || vars[obj(x)]
		case *ast.SelectorExpr:
			return owned(x.X)
		case *ast.IndexExpr:
			return owned(x.X)
		case *ast.StarExpr:
			return owned(x.X)
		case *ast.SliceExpr:
			return owned(x.X)
		case *ast.ParenExpr:
			return owned(x.X)
		case *ast.UnaryExpr:
			return x.Op == token.AND && owned(x.X)
		case *ast.CallExpr:
			return returns[callable(x.Fun)]
		}
		return false
	}
	alias := func(e ast.Expr) bool { return e != nil && owned(e) && refs(g.info.TypeOf(e), map[types.Type]bool{}) }
	// Fixed point across all function bodies, with bounded passes for large inputs.
	for pass := 0; pass < 24; pass++ {
		changed := false
		mark := func(o types.Object) {
			if o != nil && !isGlobal(o) && !vars[o] {
				vars[o] = true
				changed = true
			}
		}
		for _, body := range bodies {
			var current *types.Func
			if f, ok := body.(*ast.FuncDecl); ok {
				current, _ = obj(f.Name).(*types.Func)
			}
			ast.Inspect(body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					if len(x.Lhs) == len(x.Rhs) {
						for i, l := range x.Lhs {
							if id, ok := l.(*ast.Ident); ok && alias(x.Rhs[i]) {
								mark(obj(id))
							}
						}
					}
				case *ast.ValueSpec:
					if len(x.Names) == len(x.Values) {
						for i, id := range x.Names {
							if alias(x.Values[i]) {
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
					if current != nil && len(x.Results) == 1 && alias(x.Results[0]) && !returns[current] {
						returns[current] = true
						changed = true
					}
				case *ast.CallExpr:
					f := callable(x.Fun)
					if d := funcs[f]; d != nil {
						sig, _ := f.Type().(*types.Signature)
						if sig != nil && !sig.Variadic() && sig.Params().Len() == len(x.Args) {
							for i, a := range x.Args {
								if alias(a) {
									mark(sig.Params().At(i))
								}
							}
						}
						if sel, ok := x.Fun.(*ast.SelectorExpr); ok && alias(sel.X) && sig != nil && sig.Recv() != nil {
							mark(sig.Recv())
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
	// Bare assignment to a local alias changes the reference, not its backing
	// object. Indexed/field/deref writes and mutating builtins change the object.
	write := func(e ast.Expr) bool {
		if id, ok := e.(*ast.Ident); ok {
			return isGlobal(obj(id))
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
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok && alias(sel.X) {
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
