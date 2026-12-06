package converter

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

type specialization struct {
	file  string
	pos   token.Position
	count int
	name  string
}

func patched(src string, edits []edit) string {
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	limit := len(src)
	for _, e := range edits {
		if e.start < 0 || e.end > limit || e.end < e.start {
			continue
		}
		src = src[:e.start] + e.text + src[e.end:]
		limit = e.start
	}
	return src
}

// Closed-world specialization deliberately handles only private, non-recursive,
// directly called functions with concrete basic type arguments. Exported generic
// APIs and function values are left visible as blockers, not silently deleted.
func specializeGroups(req Request, fs *token.FileSet, groups map[string]*group, keys []string, sources map[string]string, used map[*group]map[string]bool) (Request, []specialization) {
	changes := map[string][]edit{}
	appended := map[string]string{}
	notes := []specialization{}
	generated := 0
	for _, k := range keys {
		g := groups[k]
		if len(g.typeErr) > 0 || g.pkg == nil || len(g.info.Instances) == 0 {
			continue
		}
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
				return true
			})
		}
		for _, f := range g.files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv != nil || fn.Name.IsExported() || fn.Type.TypeParams == nil || fn.Body == nil || len(notes) >= 32 {
					continue
				}
				obj := g.info.Defs[fn.Name]
				if obj == nil {
					continue
				}
				tf := fs.File(fn.Pos())
				filename := tf.Name()
				start, end := tf.Offset(fn.Pos()), tf.Offset(fn.End())
				if end-start > 8192 {
					continue
				}
				// Avoid transformations whose dependencies or type constraints require more
				// than substitution of basic types; nested generics/recursion stay manual.
				valid := true
				var params []types.Object
				for _, field := range fn.Type.TypeParams.List {
					for _, id := range field.Names {
						params = append(params, g.info.Defs[id])
					}
					ast.Inspect(field.Type, func(n ast.Node) bool {
						if id, ok := n.(*ast.Ident); ok {
							if _, ok := g.info.Uses[id].(*types.PkgName); ok {
								valid = false
							}
						}
						return valid
					})
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if _, ok := g.info.Instances[id]; ok {
							valid = false
						}
						if g.info.Uses[id] == obj {
							valid = false
						}
					}
					return valid
				})
				if !valid || len(params) == 0 {
					continue
				}
				type instance struct {
					id    *ast.Ident
					fun   ast.Expr
					types []string
					key   string
				}
				calls := []instance{}
				variants := map[string][]string{}
				for id, o := range g.info.Uses {
					if o != obj {
						continue
					}
					in, ok := g.info.Instances[id]
					if !ok || in.TypeArgs.Len() != len(params) {
						valid = false
						break
					}
					var fun ast.Expr = id
					switch p := parents[id].(type) {
					case *ast.IndexExpr:
						if p.X == id {
							fun = p
						}
					case *ast.IndexListExpr:
						if p.X == id {
							fun = p
						}
					}
					call, ok := parents[fun].(*ast.CallExpr)
					if !ok || call.Fun != fun {
						valid = false
						break
					}
					// Do not patch a call inside another generic declaration (which could be cloned/removed).
					for node := ast.Node(call); node != nil; node = parents[node] {
						if other, ok := node.(*ast.FuncDecl); ok && other.Type.TypeParams != nil {
							valid = false
							break
						}
					}
					if !valid || fs.Position(fun.Pos()).Line != fs.Position(fun.End()).Line {
						valid = false
						break
					}
					texts := []string{}
					for i := 0; i < in.TypeArgs.Len(); i++ {
						b, ok := in.TypeArgs.At(i).(*types.Basic)
						if !ok || b.Info()&(types.IsUntyped|types.IsComplex) != 0 || b.Kind() == types.Uintptr || b.Kind() == types.UnsafePointer || b.Kind() == types.Invalid {
							valid = false
							break
						}
						txt := b.Name()
						if g.pkg.Scope().Lookup(txt) != nil {
							valid = false
							break
						}
						for ident, def := range g.info.Defs {
							if def != nil && ident.Name == txt && ident.Pos() >= fn.Pos() && ident.Pos() < fn.End() {
								valid = false
								break
							}
						}
						if !valid {
							break
						}
						texts = append(texts, txt)
					}
					if !valid {
						break
					}
					key := strings.Join(texts, ",")
					variants[key] = texts
					calls = append(calls, instance{id, fun, texts, key})
				}
				if !valid || len(calls) == 0 || len(variants) > 8 || generated+len(variants)*(end-start) > 1<<20 {
					continue
				}
				keys2 := []string{}
				for key := range variants {
					keys2 = append(keys2, key)
				}
				sort.Strings(keys2)
				names := map[string]string{}
				clones := ""
				for _, key := range keys2 {
					texts := variants[key]
					base := "go2gnoSpec" + strings.Title(fn.Name.Name)
					name := base
					for i := 2; used[g][name]; i++ {
						name = fmt.Sprintf("%s%d", base, i)
					}
					used[g][name] = true
					names[key] = name
					local := []edit{{tf.Offset(fn.Name.Pos()) - start, tf.Offset(fn.Name.End()) - start, name}, {tf.Offset(fn.Type.TypeParams.Pos()) - start, tf.Offset(fn.Type.TypeParams.End()) - start, ""}}
					for id, o := range g.info.Uses {
						if id.Pos() < fn.Type.Params.Pos() || id.Pos() >= fn.End() {
							continue
						}
						for i, param := range params {
							if o == param {
								local = append(local, edit{tf.Offset(id.Pos()) - start, tf.Offset(id.End()) - start, texts[i]})
							}
						}
					}
					clones += "\n\n" + patched(sources[filename][start:end], local)
				}
				generated += len(clones)
				appended[filename] += clones
				// Keep the original line count, so diagnostics on other source lines remain usable.
				end = declarationEnd(sources[filename], end)
				old := sources[filename][start:end]
				changes[filename] = append(changes[filename], edit{start, end, "/* Specialized by Go2Gno. */" + strings.Repeat("\n", strings.Count(old, "\n"))})
				sort.Slice(calls, func(i, j int) bool { return calls[i].id.Pos() < calls[j].id.Pos() })
				for _, c := range calls {
					cf := fs.File(c.fun.Pos())
					changes[cf.Name()] = append(changes[cf.Name()], edit{cf.Offset(c.fun.Pos()), cf.Offset(c.fun.End()), names[c.key]})
				}
				notes = append(notes, specialization{filename, fs.Position(fn.Name.Pos()), len(variants), fn.Name.Name})
			}
		}
	}
	if len(notes) == 0 {
		return req, nil
	}
	files := append([]File(nil), req.Files...)
	total := 0
	for i, f := range files {
		if len(changes[f.Name]) > 0 || appended[f.Name] != "" {
			files[i].Content = pruneUnusedCmp(patched(f.Content, changes[f.Name]) + appended[f.Name] + "\n")
		}
		total += len(files[i].Content)
	}
	if total > MaxBytes {
		return req, nil
	}
	req.Files = files
	req.specialized = true
	return req, notes
}

// Removing a declaration must also consume its optional explicit semicolon.
func declarationEnd(src string, end int) int {
	i := end
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i < len(src) && src[i] == ';' {
		return i + 1
	}
	return end
}
