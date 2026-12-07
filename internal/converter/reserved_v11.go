package converter

import (
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strconv"
)

// Only names in the target's predeclared namespace, not Go-only min/max/clear.
func targetReserved(n string) bool {
	switch n {
	case "min", "max", "clear", "comparable", "complex64", "complex128", "complex", "real", "imag", "uintptr":
		return false
	case "cur", "realm", "address", "cross", "revive":
		return true
	}
	return types.Universe.Lookup(n) != nil
}

// Rename by resolved object identity rather than spelling. Fields, methods and
// labels occupy separate namespaces. Implicit type-switch variables are handled
// as one declaration with one name shared by the separate case objects.
func prepareReserved(req Request, fs *token.FileSet, groups map[string]*group, sources map[string]string) (Request, map[string]string) {
	used := map[string]bool{}
	for _, g := range groups {
		for _, f := range g.files {
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					used[id.Name] = true
				}
				return true
			})
		}
	}
	names := map[types.Object]string{}
	edits := map[string][]edit{}
	seen := map[token.Pos]bool{}
	add := func(id *ast.Ident, n string) {
		if seen[id.Pos()] {
			return
		}
		seen[id.Pos()] = true
		tf := fs.File(id.Pos())
		if tf != nil {
			edits[tf.Name()] = append(edits[tf.Name()], edit{tf.Offset(id.Pos()), tf.Offset(id.End()), n})
		}
	}
	fresh := func(old string) string {
		base := "go2gnoReserved_" + old
		n := base
		for i := 2; used[n]; i++ {
			n = base + strconv.Itoa(i)
		}
		used[n] = true
		return n
	}
	type decl struct {
		id *ast.Ident
		o  types.Object
	}
	var ds []decl
	for _, g := range groups {
		if g.info == nil || len(g.typeErr) > 0 {
			continue
		}
		for id, o := range g.info.Defs {
			if o == nil || !targetReserved(id.Name) {
				continue
			}
			switch v := o.(type) {
			case *types.Var:
				if v.IsField() {
					continue
				}
			case *types.Func:
				if v.Type().(*types.Signature).Recv() != nil {
					continue
				}
			case *types.Label:
				continue
			case *types.PkgName: // explicit import alias is safe
			}
			ds = append(ds, decl{id, o})
		}
	}
	sort.Slice(ds, func(i, j int) bool { return ds[i].id.Pos() < ds[j].id.Pos() })
	for _, d := range ds {
		n := names[d.o]
		if n == "" {
			n = fresh(d.id.Name)
			names[d.o] = n
		}
		add(d.id, n)
	}
	// Type-switch implicit definitions have no entry in Defs for the guard.
	var switches []*ast.TypeSwitchStmt
	owner := map[*ast.TypeSwitchStmt]*group{}
	for _, g := range groups {
		if g.info == nil || len(g.typeErr) > 0 {
			continue
		}
		for _, f := range g.files {
			ast.Inspect(f, func(n ast.Node) bool {
				if sw, ok := n.(*ast.TypeSwitchStmt); ok {
					switches = append(switches, sw)
					owner[sw] = g
				}
				return true
			})
		}
	}
	sort.Slice(switches, func(i, j int) bool { return switches[i].Pos() < switches[j].Pos() })
	for _, sw := range switches {
		a, ok := sw.Assign.(*ast.AssignStmt)
		if !ok || len(a.Lhs) != 1 {
			continue
		}
		id, ok := a.Lhs[0].(*ast.Ident)
		if !ok || !targetReserved(id.Name) {
			continue
		}
		n := fresh(id.Name)
		add(id, n)
		for _, c := range sw.Body.List {
			if o := owner[sw].info.Implicits[c]; o != nil {
				names[o] = n
			}
		}
	}
	for _, g := range groups {
		if g.info == nil {
			continue
		}
		for id, o := range g.info.Uses {
			if n := names[o]; n != "" {
				add(id, n)
			}
		}
	}
	if len(edits) == 0 {
		return req, nil
	}
	originals := map[string]string{}
	files := append([]File(nil), req.Files...)
	total := 0
	for i, f := range files {
		if es := edits[f.Name]; len(es) > 0 {
			if sources[f.Name] != f.Content {
				return req, nil
			}
			originals[f.Name] = f.Content
			files[i].Content = patched(f.Content, es)
		}
		total += len(files[i].Content)
	}
	if total > MaxBytes {
		return req, nil
	}
	req.Files = files
	return req, originals
}
