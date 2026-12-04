package converter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
)

// A specialization can remove the last use of a type constraint. cmp has no
// initialization effects; prune only that known standard-library import and
// only if no selector remains. Do not silently drop arbitrary imports.
func pruneUnusedCmp(src string) string {
	fs := token.NewFileSet()
	f, e := parser.ParseFile(fs, "specialized.go", src, parser.ParseComments)
	if e != nil {
		return src
	}
	tf := fs.File(f.Pos())
	var edits []edit
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		for _, spec := range gd.Specs {
			imp := spec.(*ast.ImportSpec)
			ip, _ := strconv.Unquote(imp.Path.Value)
			if ip != "cmp" {
				continue
			}
			name := "cmp"
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "_" || name == "." {
				continue
			}
			used := false
			ast.Inspect(f, func(n ast.Node) bool {
				if x, ok := n.(*ast.SelectorExpr); ok {
					if id, ok := x.X.(*ast.Ident); ok && id.Name == name {
						used = true
					}
				}
				return !used
			})
			if used {
				continue
			}
			if len(gd.Specs) == 1 {
				edits = append(edits, edit{tf.Offset(gd.Pos()), tf.Offset(gd.End()), ""})
				continue
			}
			start, end := tf.Offset(imp.Pos()), tf.Offset(imp.End())
			j := end
			for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if j < len(src) && src[j] == ';' {
				end = j + 1
			} else {
				j = start - 1
				for j >= 0 && (src[j] == ' ' || src[j] == '\t') {
					j--
				}
				if j >= 0 && src[j] == ';' {
					start = j
				}
			}
			edits = append(edits, edit{start, end, ""})
		}
	}
	return patched(src, edits)
}
