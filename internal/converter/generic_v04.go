package converter

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
)

// Split generic declarations into weakly connected components. Type-checking
// remains package-wide, but each independent component has its own planning
// budget and is committed atomically. No unresolved component is erased.
func specializeStructured(req Request, fs *token.FileSet, groups map[string]*group, keys []string, sources map[string]string, used map[*group]map[string]bool) (Request, []specialization) {
	changes := map[string][]edit{}
	appended := map[string]string{}
	var notes []specialization
	generated := 0
	attempts := 0
	for _, k := range keys {
		g := groups[k]
		if g.pkg == nil || len(g.typeErr) > 0 {
			continue
		}
		// Exported ABI rewriting across imports is deliberately blocked. Independent
		// packages can specialize private declarations without touching callers.
		imported := false
		var external []*group
		for _, key := range keys {
			other := groups[key]
			if other == g || other.pkg == nil {
				continue
			}
			for _, imp := range other.pkg.Imports() {
				if imp == g.pkg {
					imported = true
					external = append(external, other)
				}
			}
		}
		decls := map[types.Object]ast.Decl{}
		owner := map[ast.Decl]types.Object{}
		var ordered []types.Object
		for _, f := range g.files {
			for _, d := range f.Decls {
				switch x := d.(type) {
				case *ast.GenDecl:
					if x.Tok != token.TYPE {
						continue
					}
					for _, spec := range x.Specs {
						ts := spec.(*ast.TypeSpec)
						if ts.TypeParams != nil {
							o := g.info.Defs[ts.Name]
							if o != nil {
								decls[o] = d
								ordered = append(ordered, o)
								owner[d] = o
							}
						}
					}
				case *ast.FuncDecl:
					if x.Recv == nil && x.Type.TypeParams != nil {
						o := g.info.Defs[x.Name]
						if o != nil {
							decls[o] = d
							ordered = append(ordered, o)
							owner[d] = o
						}
					}
				}
			}
		}
		if len(ordered) == 0 {
			continue
		}
		// Generic methods are owned by their receiver declaration.
		for _, f := range g.files {
			for _, d := range f.Decls {
				fn, ok := d.(*ast.FuncDecl)
				if !ok || fn.Recv == nil {
					continue
				}
				obj, ok := g.info.Defs[fn.Name].(*types.Func)
				if !ok {
					continue
				}
				sig := obj.Type().(*types.Signature)
				t := sig.Recv().Type()
				if p, ok := t.(*types.Pointer); ok {
					t = p.Elem()
				}
				if n, ok := t.(*types.Named); ok {
					o := n.Origin().Obj()
					if decls[o] != nil {
						owner[d] = o
					}
				}
			}
		}
		edges := map[types.Object]map[types.Object]bool{}
		connect := func(a, b types.Object) {
			if a == nil || b == nil || a == b {
				return
			}
			if edges[a] == nil {
				edges[a] = map[types.Object]bool{}
			}
			if edges[b] == nil {
				edges[b] = map[types.Object]bool{}
			}
			edges[a][b] = true
			edges[b][a] = true
		}
		for d, o := range owner {
			ast.Inspect(d, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					if target := g.info.Uses[id]; decls[target] != nil {
						connect(o, target)
					}
				}
				return true
			})
		}
		// Multi-spec type declarations must never be split across components.
		for _, o := range ordered {
			connect(o, owner[decls[o]])
		}
		visited := map[types.Object]bool{}
		for _, root := range ordered {
			if visited[root] {
				continue
			}
			component := map[types.Object]bool{root: true}
			visited[root] = true
			q := []types.Object{root}
			for i := 0; i < len(q); i++ {
				for b := range edges[q[i]] {
					if !visited[b] {
						visited[b] = true
						component[b] = true
						q = append(q, b)
					}
				}
			}
			if len(component) > genericComponentLimit(req) || attempts >= 128 || len(notes) >= 256 {
				continue
			}
			safe := true
			for o := range component {
				if imported && o.Exported() && !req.ClosedWorld {
					safe = false
				}
				if d, ok := decls[o].(*ast.GenDecl); ok && len(d.Specs) != 1 {
					safe = false
				}
			}
			if !safe {
				continue
			}
			// Keep all non-generic declarations and only this component's declarations.
			// The underlying positions and type facts remain those of the original AST.
			copyGroup := *g
			copyGroup.files = nil
			for _, f := range g.files {
				cf := *f
				cf.Decls = nil
				for _, d := range f.Decls {
					if o := owner[d]; o == nil || component[o] {
						cf.Decls = append(cf.Decls, d)
					}
				}
				copyGroup.files = append(copyGroup.files, &cf)
			}
			attempts++
			c, a, n := planStructured(req, fs, map[string]*group{k: &copyGroup}, []string{k}, sources, map[*group]map[string]bool{&copyGroup: used[g]}, external)
			if len(n) == 0 {
				continue
			}
			extra := 0
			for _, s := range a {
				extra += len(s)
			}
			if generated+extra > 1<<20 {
				continue
			}
			generated += extra
			for file, es := range c {
				for _, e := range es {
					duplicate := false
					if e.start == e.end {
						for _, old := range changes[file] {
							if old == e {
								duplicate = true
								break
							}
						}
					}
					if !duplicate {
						changes[file] = append(changes[file], e)
					}
				}
			}
			for file, s := range a {
				appended[file] += s
			}
			notes = append(notes, n...)
		}
		if len(notes) > 0 && len(groups) > 1 {
			break
		}
	}
	if len(notes) == 0 {
		return req, nil
	}
	removable := inertGenericImports(groups)
	files := append([]File(nil), req.Files...)
	total := 0
	for i, f := range files {
		if len(changes[f.Name]) > 0 || appended[f.Name] != "" {
			files[i].Content = pruneGenericImports(f.Content, patched(f.Content, changes[f.Name])+appended[f.Name]+"\n", removable, true)
		}
		total += len(files[i].Content)
	}
	if total > MaxBytes {
		return req, nil
	}
	sort.SliceStable(notes, func(i, j int) bool {
		if notes[i].file != notes[j].file {
			return notes[i].file < notes[j].file
		}
		return notes[i].pos.Offset < notes[j].pos.Offset
	})
	req.Files = files
	req.specialized = true
	return req, notes
}

// Preserve private single-function specializations alongside structured groups.
// A second pass on fresh types is run by ConvertContext, not by reusing stale ASTs.

func genericComponentLimit(req Request) int {
	if req.ClosedWorld {
		return 96
	}
	return 24
}
