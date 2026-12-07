package converter

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"sort"
	"strings"
)

// Reports direct writes and potential escapes of package-owned mutable data.
// This is intentionally conservative, not a whole-program alias analysis.
func globalWrites(g *group) []ast.Node {
	if g.pkg == nil {
		return nil
	}
	var out []ast.Node
	var global func(ast.Expr) bool
	global = func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.Ident:
			v, ok := g.info.Uses[x].(*types.Var)
			return ok && v.Pkg() == g.pkg && v.Parent() == g.pkg.Scope()
		case *ast.SelectorExpr:
			return global(x.X)
		case *ast.IndexExpr:
			return global(x.X)
		case *ast.StarExpr:
			return global(x.X)
		case *ast.ParenExpr:
			return global(x.X)
		case *ast.SliceExpr:
			return global(x.X)
		}
		return false
	}
	for _, f := range g.files {
		if g.testFiles[f] {
			continue
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == "init" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				hit := false
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, e := range x.Lhs {
						hit = hit || global(e)
					}
				case *ast.IncDecStmt:
					hit = global(x.X)
				case *ast.RangeStmt:
					if x.Tok == token.ASSIGN {
						hit = global(x.Key) || global(x.Value)
					}
				case *ast.UnaryExpr:
					hit = x.Op == token.AND && global(x.X)
				case *ast.CallExpr:
					if i, ok := x.Fun.(*ast.Ident); ok {
						if b, ok := g.info.Uses[i].(*types.Builtin); ok && (b.Name() == "delete" || b.Name() == "clear" || b.Name() == "copy" || b.Name() == "append") {
							hit = len(x.Args) > 0 && global(x.Args[0])
						}
					}
					fun := x.Fun
					switch ix := fun.(type) {
					case *ast.IndexExpr:
						fun = ix.X
					case *ast.IndexListExpr:
						fun = ix.X
					}
					if s, ok := fun.(*ast.SelectorExpr); ok {
						if global(s.X) {
							hit = true
						}
						if id, ok := s.X.(*ast.Ident); ok && len(x.Args) > 0 && global(x.Args[0]) {
							if p, ok := g.info.Uses[id].(*types.PkgName); ok {
								switch p.Imported().Path() + "." + s.Sel.Name {
								case "slices.Sort", "slices.SortFunc", "slices.SortStableFunc", "slices.Reverse", "slices.Delete", "slices.DeleteFunc", "slices.Compact", "slices.CompactFunc", "slices.Insert", "slices.Replace", "maps.Copy", "maps.DeleteFunc", "sort.Sort", "sort.Stable", "sort.Slice", "sort.SliceStable", "sort.Ints", "sort.Strings", "sort.Float64s":
									hit = true
								}
							}
						}
					}
				}
				if hit {
					out = append(out, n)
				}
				return true
			})
		}
	}
	return out
}

func planArchitecture(req Request, r *Result, fs *token.FileSet, groups map[string]*group, keys []string) map[string]string {
	names := map[string]string{}
	writes := map[string][]ast.Node{}
	// Gather package-local reference-return summaries for inter-package writes.
	summaries := map[*types.Func]map[int]bool{}
	foreign := map[*types.Package]bool{}
	if len(groups) > 1 {
		for _, k := range keys {
			g := groups[k]
			if g.pkg != nil && !strings.HasSuffix(g.name, "_test") {
				foreign[g.pkg] = true
			}
		}
	}
	for _, k := range keys {
		g := groups[k]
		if strings.HasSuffix(g.name, "_test") {
			continue
		}
		if old := names[g.dir]; old != "" && old != g.name {
			r.note(g.dir, "error", "PACKAGE_COLLISION", "Multiple package names in one output directory.")
		}
		names[g.dir] = g.name
		direct := globalWrites(g)
		seen := map[token.Pos]bool{}
		for _, n := range direct {
			seen[n.Pos()] = true
		}
		for _, n := range aliasWritesProfile(g, nil, nil, true, summaries) {
			if !seen[n.Pos()] {
				direct = append(direct, n)
				seen[n.Pos()] = true
			}
		}
		writes[g.dir] = append(writes[g.dir], direct...)
	}
	// Propagate summaries through forwarding functions. The analysis is a bounded
	// may-alias analysis, not a proof of absence of foreign state mutations.
	if len(foreign) > 1 {
		for pass := 0; pass < 3; pass++ {
			for _, k := range keys {
				g := groups[k]
				if hasLocalImport(g, foreign) {
					aliasWritesProfile(g, summaries, foreign, true, summaries)
				}
			}
		}
		for _, k := range keys {
			g := groups[k]
			if !hasLocalImport(g, foreign) {
				continue
			}
			for _, n := range aliasWritesProfile(g, summaries, foreign, false, nil) {
				r.add(fs.Position(n.Pos()), "error", "CROSS_PACKAGE_STATE", "Mutation may target storage owned by another package. Move the state into a caller-owned value or use an authorized crossing API; copying or changing the module path alone is unsafe.")
			}
		}
	}
	arch := req.Architecture
	if arch == "" {
		arch = "auto"
	}
	if arch == "auto" && strings.HasPrefix(r.Module, "gno.land/r/") {
		arch = "realm"
	}
	stateful := false
	for _, w := range writes {
		stateful = stateful || len(w) > 0
	}
	mixed := false
	if arch == "auto" {
		arch = "pure"
		if stateful && len(names) == 1 {
			arch = "realm"
		} else if len(writes["."]) > 0 && len(names) > 1 {
			// Only a stateful root with immutable bundled dependencies is eligible.
			mixed = true
			for d := range names {
				if d != "." && (!strings.HasPrefix(d, "deps/") || len(writes[d]) > 0) {
					mixed = false
				}
			}
			if mixed {
				arch = "realm"
			}
		}
	}
	if arch == "realm" {
		r.Module = strings.Replace(r.Module, "gno.land/p/", "gno.land/r/", 1)
	} else {
		r.Module = strings.Replace(r.Module, "gno.land/r/", "gno.land/p/", 1)
	}
	r.Architecture = arch
	if name := names["."]; name != "" && path.Base(r.Module) != name {
		r.Module += "/" + name
		r.note("go.mod", "info", "MODULE_NAME", "Adjusted module path to match declared package name: "+r.Module)
	}
	targets := map[string]string{}
	dirs := []string{}
	for d := range names {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		mod := r.Module
		if d != "." {
			if mixed {
				mod = strings.Replace(mod, "gno.land/r/", "gno.land/p/", 1)
			}
			mod += "/" + d
			if path.Base(mod) != names[d] {
				mod += "/" + names[d]
			}
		}
		targets[d] = mod
		if !ValidModule(mod) {
			r.note(d, "error", "MODULE_PATH", "Invalid Gno package path: "+mod)
		}
		for _, n := range writes[d] {
			sev := "warning"
			msg := "Possible package-owned state mutation: realm draft selected; review state ownership, crossing APIs and authorization before deployment."
			if arch == "pure" {
				sev = "error"
				msg = "Pure packages cannot mutate package-owned state after init. Use explicit state objects or review migration to a realm."
			}
			r.add(fs.Position(n.Pos()), sev, "GLOBAL_STATE", msg)
		}
	}
	if mixed {
		r.note("go.mod", "warning", "MIXED_ARCHITECTURE", "Stateful root selected as realm with immutable bundled dependencies as pure packages; verify cross-package calls and state ownership.")
	} else if arch == "realm" && len(names) > 1 {
		r.note("go.mod", "warning", "REALM_IMPORT_REVIEW", "Multi-package realm migration requires manual review of cross-realm calls and shared state.")
	}
	return targets
}

func hasLocalImport(g *group, packages map[*types.Package]bool) bool {
	if g.pkg == nil || strings.HasSuffix(g.name, "_test") {
		return false
	}
	for _, p := range g.pkg.Imports() {
		if packages[p] {
			return true
		}
	}
	return false
}
