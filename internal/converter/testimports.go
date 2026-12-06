package converter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"strings"
)

// Prune known standard-library imports whose final qualified reference was
// removed by explicit test exclusion. Never prune blank/dot or third-party
// imports, and don't mask an import that was already unused in the original.
func pruneExcludedTestImports(original, src string) string {
	fs := token.NewFileSet()
	a, e := parser.ParseFile(fs, "original.go", original, 0)
	if e != nil {
		return src
	}
	b, e := parser.ParseFile(fs, "selected.go", src, 0)
	if e != nil {
		return src
	}
	tf := fs.File(b.Pos())
	count := func(f *ast.File, name string) int {
		n := 0
		ast.Inspect(f, func(node ast.Node) bool {
			if sel, ok := node.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
					n++
				}
			}
			return true
		})
		return n
	}
	removable := map[string]bool{"bytes": true, "encoding/json": true, "reflect": true, "math/rand": true, "time": true, "fmt": true, "strconv": true, "strings": true, "sort": true, "testing": true, "runtime": true, "sync": true, "math": true, "math/big": true, "container/heap": true, "container/list": true, "container/ring": true, "hash/crc32": true, "hash/crc64": true, "hash/fnv": true, "encoding/ascii85": true, "encoding/binary": true, "errors": true}
	var edits []edit
	for _, d := range b.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		var gone []*ast.ImportSpec
		for _, sp := range gd.Specs {
			imp := sp.(*ast.ImportSpec)
			ip, _ := strconv.Unquote(imp.Path.Value)
			if !removable[ip] {
				continue
			}
			name := path.Base(ip)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == "_" || name == "." || count(a, name) == 0 || count(b, name) != 0 {
				continue
			}
			gone = append(gone, imp)
		}
		if len(gone) == len(gd.Specs) {
			end := tf.Offset(gd.End())
			j := end
			for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if j < len(src) && src[j] == ';' {
				end = j + 1
			}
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
