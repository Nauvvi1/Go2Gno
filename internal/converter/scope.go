package converter

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strings"
)

// Package scope is exact, not recursive. Explicit exclusions are never silently
// applied to production code. Excluded files and changed test originals survive.
func packageScope(req Request, sources map[string]string) (map[string]bool, error) {
	if len(req.IncludePackages) > MaxFiles {
		return nil, fmt.Errorf("too many package selections")
	}
	selected := map[string]bool{}
	for _, dir := range req.IncludePackages {
		if dir != "." && !SafePath(dir) {
			return nil, fmt.Errorf("invalid package directory %q", dir)
		}
		found := false
		for n := range sources {
			if path.Dir(n) == dir && strings.HasSuffix(n, ".go") {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("package directory not found: %s", dir)
		}
		selected[dir] = true
	}
	return selected, nil
}

// Remove explicitly named top-level test functions or private test helpers.
// A remaining reference is caught by the regular type checker, so excluding a
// helper never creates a false successful validation. Preserve entire original.
func excludeTestFunctions(req Request, sources map[string]string, selected map[string]bool) (map[string]string, error) {
	originals := map[string]string{}
	if len(req.ExcludeFunctions) > MaxFiles {
		return nil, fmt.Errorf("too many function exclusions")
	}
	byFile := map[string]map[string]bool{}
	for _, item := range req.ExcludeFunctions {
		file, name, ok := strings.Cut(item, ":")
		if !ok || !SafePath(file) || !strings.HasSuffix(file, "_test.go") || !token.IsIdentifier(name) || name == "init" || name == "TestMain" {
			return nil, fmt.Errorf("function exclusion must be relative _test.go:FunctionName (not init or TestMain): %q", item)
		}
		if _, ok := sources[file]; !ok {
			return nil, fmt.Errorf("excluded function file not found: %s", file)
		}
		if len(selected) > 0 && !selected[path.Dir(file)] {
			return nil, fmt.Errorf("excluded function outside selected package: %s", file)
		}
		if req.SkipTests {
			return nil, fmt.Errorf("cannot combine function exclusions with skip-tests")
		}
		for _, n := range req.ExcludeTests {
			if n == file {
				return nil, fmt.Errorf("function exclusion overlaps file exclusion: %s", file)
			}
		}
		if byFile[file] == nil {
			byFile[file] = map[string]bool{}
		}
		byFile[file][name] = true
	}
	for file, names := range byFile {
		src := sources[file]
		fs := token.NewFileSet()
		f, e := parser.ParseFile(fs, file, src, parser.ParseComments)
		if e != nil {
			return nil, e
		}
		tf := fs.File(f.Pos())
		var edits []edit
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !names[fn.Name.Name] {
				continue
			}
			start, end := tf.Offset(fn.Pos()), tf.Offset(fn.End())
			edits = append(edits, edit{start, end, "/* Excluded by request. */" + strings.Repeat("\n", strings.Count(src[start:end], "\n"))})
			delete(names, fn.Name.Name)
		}
		for name := range names {
			return nil, fmt.Errorf("test function not found: %s:%s", file, name)
		}
		originals[file] = src
		sources[file] = pruneExcludedTestImports(src, patched(src, edits))
	}
	return originals, nil
}
