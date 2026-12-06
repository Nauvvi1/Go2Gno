package converter

import (
	"go/ast"
	"go/token"
	"go/types"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Hoist concrete function-local named types observed as type arguments in a
// closed world. This preserves static Go type identity and method semantics,
// but deliberately changes their display names. Generic function bodies,
// embedded fields, local dependencies and aliases are not rewritten.
func prepareLocalTypes(req Request, fs *token.FileSet, groups map[string]*group, sources map[string]string) (Request, map[string]string) {
	if !req.ClosedWorld {
		return req, nil
	}
	edits := map[string][]edit{}
	appended := map[string]string{}
	generated := map[string]string{}
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		g := groups[k]
		if g.pkg == nil || len(g.typeErr) > 0 {
			continue
		}
		wanted := map[types.Object]bool{}
		seen := map[types.Type]bool{}
		var scan func(types.Type)
		scan = func(t types.Type) {
			if t == nil || seen[t] {
				return
			}
			seen[t] = true
			switch x := types.Unalias(t).(type) {
			case *types.Named:
				if x.Obj().Pkg() == g.pkg && x.TypeArgs().Len() == 0 {
					local := x.Obj().Parent() != g.pkg.Scope()
					testOnly := strings.HasSuffix(fs.Position(x.Obj().Pos()).Filename, "_test.go") && x.NumMethods() == 0 && !strings.HasSuffix(g.name, "_test")
					if local || testOnly {
						wanted[x.Obj()] = true
					}
				}
				for i := 0; i < x.TypeArgs().Len(); i++ {
					scan(x.TypeArgs().At(i))
				}
			case *types.Pointer:
				scan(x.Elem())
			case *types.Slice:
				scan(x.Elem())
			case *types.Array:
				scan(x.Elem())
			case *types.Map:
				scan(x.Key())
				scan(x.Elem())
			case *types.Chan:
				scan(x.Elem())
			case *types.Struct:
				for i := 0; i < x.NumFields(); i++ {
					scan(x.Field(i).Type())
				}
			case *types.Signature:
				for i := 0; i < x.Params().Len(); i++ {
					scan(x.Params().At(i).Type())
				}
				for i := 0; i < x.Results().Len(); i++ {
					scan(x.Results().At(i).Type())
				}
			case *types.Interface:
				for i := 0; i < x.NumMethods(); i++ {
					scan(x.Method(i).Type())
				}
			}
		}
		for _, in := range g.info.Instances {
			for i := 0; i < in.TypeArgs.Len(); i++ {
				scan(in.TypeArgs.At(i))
			}
		}
		if len(wanted) == 0 {
			continue
		}
		used := map[string]bool{}
		parents := map[ast.Node]ast.Node{}
		for _, f := range g.files {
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
				if id, ok := n.(*ast.Ident); ok {
					used[id.Name] = true
				}
				return true
			})
		}
		var candidates []*ast.TypeSpec
		for id, obj := range g.info.Defs {
			if !wanted[obj] {
				continue
			}
			if ts, ok := parents[id].(*ast.TypeSpec); ok && ts.Name == id {
				candidates = append(candidates, ts)
			}
		}
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].Pos() < candidates[j].Pos() })
		for _, ts := range candidates {
			obj := g.info.Defs[ts.Name]
			gd, ok := parents[ts].(*ast.GenDecl)
			if !ok || len(gd.Specs) != 1 || ts.Assign.IsValid() || ts.TypeParams != nil {
				continue
			}
			_, localDecl := parents[gd].(*ast.DeclStmt)
			tf := fs.File(gd.Pos())
			file := tf.Name()
			promote := strings.HasSuffix(file, "_test.go") && !strings.HasSuffix(g.name, "_test")
			if !localDecl && !promote {
				continue
			}
			// Production specializations cannot name a type defined only in a test.
			// Move only self-contained declarations (no package imports or constants).
			safe := true
			if promote {
				ast.Inspect(ts.Type, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if v := g.info.Uses[id]; v != nil && v != obj && v.Pkg() != nil {
							safe = false
						}
					}
					return safe
				})
			}

			for n := ast.Node(gd); n != nil; n = parents[n] {
				if fn, ok := n.(*ast.FuncDecl); ok && (fn.Type.TypeParams != nil || fn.Recv != nil) {
					safe = false
					break
				}
			}
			ast.Inspect(ts.Type, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					if v := g.info.Uses[id]; v != nil && v != obj && v.Pkg() == g.pkg && v.Parent() != g.pkg.Scope() {
						if _, ok := v.(*types.PkgName); !ok {
							safe = false
						}
					}
				}
				return safe
			})
			if !safe {
				continue
			}
			var uses []*ast.Ident
			for id, v := range g.info.Uses {
				if v != obj {
					continue
				}
				uses = append(uses, id)
				for n := ast.Node(id); n != nil; n = parents[n] {
					if f, ok := n.(*ast.Field); ok {
						if len(f.Names) == 0 && localDecl {
							safe = false
						}
						break
					}
					if _, ok := n.(ast.Stmt); ok {
						break
					}
				}
			}
			if !safe {
				continue
			}
			name := ts.Name.Name
			if localDecl {
				name = "go2gnoLocal" + name
				for i := 2; used[name]; i++ {
					name = "go2gnoLocal" + ts.Name.Name + strconv.Itoa(i)
				}
				used[name] = true
			}
			start, end := tf.Offset(gd.Pos()), tf.Offset(gd.End())
			local := []edit{{tf.Offset(ts.Name.Pos()) - start, tf.Offset(ts.Name.End()) - start, name}}
			for _, id := range uses {
				f := fs.File(id.Pos())
				a, b := f.Offset(id.Pos()), f.Offset(id.End())
				if f == tf && a >= start && b <= end {
					local = append(local, edit{a - start, b - start, name})
				} else {
					edits[f.Name()] = append(edits[f.Name()], edit{a, b, name})
				}
			}
			clone := patched(sources[file][start:end], local)
			if promote {
				dest := path.Join(g.dir, "go2gno_localtypes.go")
				for i := 2; sources[dest] != ""; i++ {
					dest = path.Join(g.dir, "go2gno_localtypes"+strconv.Itoa(i)+".go")
				}
				if generated[dest] == "" {
					generated[dest] = "package " + g.name + "\n"
				}
				generated[dest] += "\n" + clone + "\n"
			} else {
				appended[file] += "\n\n" + clone + "\n"
			}
			edits[file] = append(edits[file], edit{start, end, "/* local type specialized at package scope */" + strings.Repeat("\n", strings.Count(sources[file][start:end], "\n"))})
		}
	}
	if len(edits) == 0 {
		return req, nil
	}
	files := append([]File(nil), req.Files...)
	originals := map[string]string{}
	total := 0
	for i, f := range files {
		if len(edits[f.Name]) != 0 || appended[f.Name] != "" {
			originals[f.Name] = f.Content
			files[i].Content = patched(f.Content, edits[f.Name]) + appended[f.Name]
		}
		total += len(files[i].Content)
	}
	for n, src := range generated {
		files = append(files, File{n, src})
		total += len(src)
	}
	if total > MaxBytes || len(files) > MaxFiles {
		return req, nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	req.Files = files
	return req, originals
}
