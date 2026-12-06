package converter

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Selected packages include their active, bundled transitive imports. Unrelated
// directories are excluded; their original sources are retained.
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
	if len(selected) == 0 {
		return selected, nil
	}
	modules := map[string]string{}
	dirs := map[string]string{}
	for n, src := range sources {
		if path.Base(n) == "go.mod" {
			modules[path.Dir(n)] = moduleIdentity(src)
		}
	}
	for n := range sources {
		if strings.HasSuffix(n, ".go") {
			d := path.Dir(n)
			dirs[packageImportPath(d, modules)] = d
		}
	}
	bc := build.Context{GOOS: "linux", GOARCH: "amd64", Compiler: "gc", CgoEnabled: false, JoinPath: path.Join, BuildTags: append([]string{"purego"}, req.BuildTags...), ReleaseTags: releaseTags(), OpenFile: func(n string) (io.ReadCloser, error) {
		v, ok := sources[n]
		if !ok {
			return nil, fmt.Errorf("missing file %s", n)
		}
		return io.NopCloser(strings.NewReader(v)), nil
	}}
	excluded := map[string]bool{}
	for _, n := range req.ExcludeTests {
		excluded[n] = true
	}
	for changed := true; changed; {
		changed = false
		for n, src := range sources {
			if !strings.HasSuffix(n, ".go") || !selected[path.Dir(n)] || excluded[n] || (req.SkipTests && strings.HasSuffix(n, "_test.go")) {
				continue
			}
			ok, e := bc.MatchFile(path.Dir(n), path.Base(n))
			if e != nil || !ok {
				continue
			}
			f, e := parser.ParseFile(token.NewFileSet(), n, src, parser.ImportsOnly)
			if e != nil {
				continue
			}
			for _, imp := range f.Imports {
				ip, e := strconv.Unquote(imp.Path.Value)
				if e != nil {
					continue
				}
				if d, ok := dirs[ip]; ok && !selected[d] {
					selected[d] = true
					changed = true
				}
			}
		}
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
			// A compact file can have an explicit semicolon after a function.
			// Remove it with the declaration; a stray top-level semicolon is invalid.
			j := end
			for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
				j++
			}
			if j < len(src) && src[j] == ';' {
				end = j + 1
			}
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

// ResolvePackageScope is shared by the dependency loader and the converter.
func ResolvePackageScope(files []File, scope []string, skipTests bool) ([]string, error) {
	sources := map[string]string{}
	for _, f := range files {
		sources[f.Name] = f.Content
	}
	selected, e := packageScope(Request{IncludePackages: scope, SkipTests: skipTests}, sources)
	if e != nil {
		return nil, e
	}
	out := []string{}
	for d := range selected {
		out = append(out, d)
	}
	sort.Strings(out)
	return out, nil
}
