package converter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

// Prune only imports that were referenced in the original file and are now
// unused, and only packages whose initialization has no observable effects.
func pruneUnusedCmp(src string) string {
	return pruneGenericImports(src, src, map[string]string{"cmp": "cmp"}, false)
}
func pruneGenericImports(original, src string, removable map[string]string, requireOriginal bool) string {
	fs := token.NewFileSet()
	f, e := parser.ParseFile(fs, "specialized.go", src, parser.ParseComments)
	if e != nil {
		return src
	}
	old, e := parser.ParseFile(token.NewFileSet(), "original.go", original, 0)
	if e != nil {
		return src
	}
	used := func(f *ast.File, name string) bool {
		found := false
		ast.Inspect(f, func(n ast.Node) bool {
			if x, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := x.X.(*ast.Ident); ok && id.Name == name {
					found = true
				}
			}
			return !found
		})
		return found
	}
	tf := fs.File(f.Pos())
	var edits []edit
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		var gone []*ast.ImportSpec
		for _, spec := range gd.Specs {
			imp := spec.(*ast.ImportSpec)
			ip, _ := strconv.Unquote(imp.Path.Value)
			name, ok := removable[ip]
			if !ok {
				continue
			}
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "_" || name == "." || used(f, name) || (requireOriginal && !used(old, name)) {
				continue
			}
			gone = append(gone, imp)
		}
		if len(gone) == 0 {
			continue
		}
		if len(gone) == len(gd.Specs) {
			end := declarationEnd(src, tf.Offset(gd.End()))
			edits = append(edits, edit{tf.Offset(gd.Pos()), end, ""})
			continue
		}
		for _, imp := range gone {
			start, end := tf.Offset(imp.Pos()), tf.Offset(imp.End())
			j := end
			for j < len(src) && strings.ContainsRune(" \t", rune(src[j])) {
				j++
			}
			if j < len(src) && src[j] == ';' {
				end = j + 1
			}
			edits = append(edits, edit{start, end, ""})
		}
	}
	return patched(src, edits)
}

// Type-only bundled packages with only type/const declarations and similarly
// inert imports can be removed from a file when the last constraint is gone.
func inertGenericImports(groups map[string]*group) map[string]string {
	out := map[string]string{"cmp": "cmp", "iter": "iter"}
	for changed := true; changed; {
		changed = false
		for _, g := range groups {
			if g.pkg == nil || len(g.typeErr) > 0 || strings.HasSuffix(g.name, "_test") {
				continue
			}
			if _, ok := out[g.importPath]; ok {
				continue
			}
			pure := true
			for _, f := range g.files {
				if g.testFiles[f] {
					continue
				}
				for _, d := range f.Decls {
					gd, ok := d.(*ast.GenDecl)
					if !ok || gd.Tok == token.VAR {
						pure = false
						break
					}
					if gd.Tok == token.IMPORT {
						for _, sp := range gd.Specs {
							ip, _ := strconv.Unquote(sp.(*ast.ImportSpec).Path.Value)
							if _, ok := out[ip]; !ok {
								pure = false
							}
						}
					}
				}
			}
			if pure {
				out[g.importPath] = g.name
				changed = true
			}
		}
	}
	return out
}
