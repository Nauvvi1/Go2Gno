package converter

import (
	"go/ast"
	"go/token"
	"sort"
	"strconv"
)

func prepareDotImports(req Request, fs *token.FileSet, groups map[string]*group, sources map[string]string) (Request, map[string]string) {
	edits := map[string][]edit{}
	for _, g := range groups {
		if g.pkg == nil || len(g.typeErr) > 0 {
			continue
		}
		used := map[string]bool{}
		for _, f := range g.files {
			ast.Inspect(f, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					used[id.Name] = true
				}
				return true
			})
		}
		for _, f := range g.files {
			tf := fs.File(f.Pos())
			aliases := map[string]string{}
			for _, imp := range f.Imports {
				if imp.Name == nil || imp.Name.Name != "." {
					continue
				}
				ip, e := strconv.Unquote(imp.Path.Value)
				if e != nil {
					continue
				}
				alias := "go2gnoImport"
				for i := 2; used[alias]; i++ {
					alias = "go2gnoImport" + strconv.Itoa(i)
				}
				used[alias] = true
				aliases[ip] = alias
				edits[tf.Name()] = append(edits[tf.Name()], edit{tf.Offset(imp.Name.Pos()), tf.Offset(imp.Name.End()), alias})
			}
			if len(aliases) == 0 {
				continue
			}
			for id, o := range g.info.Uses {
				if id.Pos() < f.Pos() || id.Pos() >= f.End() || o == nil || o.Pkg() == nil || o.Parent() != o.Pkg().Scope() {
					continue
				}
				if alias := aliases[o.Pkg().Path()]; alias != "" {
					edits[tf.Name()] = append(edits[tf.Name()], edit{tf.Offset(id.Pos()), tf.Offset(id.Pos()), alias + "."})
				}
			}
		}
	}
	if len(edits) == 0 {
		return req, nil
	}
	files := append([]File(nil), req.Files...)
	originals := map[string]string{}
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
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	req.Files = files
	return req, originals
}
