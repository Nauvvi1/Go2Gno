// Package converter performs conservative, type-aware Go to Gno source migration.
package converter

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/build"
	"go/constant"
	"go/format"
	"go/importer"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"go/version"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const MaxFiles = 500
const MaxBytes = 10 << 20
const DefaultModule = "gno.land/p/demo/go2gno_migrated"

type File struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}
type Request struct {
	Files               []File   `json:"files"`
	Module              string   `json:"module"`
	Validate            bool     `json:"validate"`
	Architecture        string   `json:"architecture,omitempty"`
	BuildTags           []string `json:"buildTags,omitempty"`
	SkipTests           bool     `json:"skipTests,omitempty"`
	ExcludeTests        []string `json:"excludeTests,omitempty"`
	IncludePackages     []string `json:"includePackages,omitempty"`
	ExcludeFunctions    []string `json:"excludeFunctions,omitempty"`
	ClosedWorld         bool     `json:"closedWorld,omitempty"`
	PruneUnusedGenerics bool     `json:"pruneUnusedGenerics,omitempty"`
	SourceURL           string   `json:"sourceUrl,omitempty"`
	SourceRevision      string   `json:"sourceRevision,omitempty"`
	specialized         bool
	specializationPass  int
	executableScope     bool
}
type Diagnostic struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
}
type GasSample struct {
	Package string `json:"package"`
	Test    string `json:"test"`
	Gas     uint64 `json:"gas"`
}
type Validation struct {
	Status          string      `json:"status"`
	Output          string      `json:"output"`
	Packages        int         `json:"packages"`
	TestsPassed     int         `json:"testsPassed"`
	TestsFailed     int         `json:"testsFailed"`
	TestsSkipped    int         `json:"testsSkipped"`
	OutputTruncated bool        `json:"outputTruncated,omitempty"`
	GasSamples      []GasSample `json:"gasSamples,omitempty"`
}
type Result struct {
	Files             []File            `json:"files"`
	Diagnostics       []Diagnostic      `json:"diagnostics"`
	Changes           int               `json:"changes"`
	Errors            int               `json:"errors"`
	Warnings          int               `json:"warnings"`
	Validation        Validation        `json:"validation"`
	Module            string            `json:"module"`
	Architecture      string            `json:"architecture"`
	BuildTags         []string          `json:"buildTags,omitempty"`
	OriginalModule    string            `json:"originalModule,omitempty"`
	SourceURL         string            `json:"sourceUrl,omitempty"`
	SourceRevision    string            `json:"sourceRevision,omitempty"`
	Excluded          []string          `json:"excluded,omitempty"`
	IncludedPackages  []string          `json:"includedPackages,omitempty"`
	ExcludedFunctions []string          `json:"excludedFunctions,omitempty"`
	Groups            []DiagnosticGroup `json:"diagnosticGroups,omitempty"`
	SourceErrors      int               `json:"sourceErrors"`
	TestErrors        int               `json:"testErrors"`
}

var moduleRE = regexp.MustCompile(`^gno\.land/[pr]/[a-z][a-z0-9_]*(/[a-z][a-z0-9_]*)+$`)

func ValidModule(s string) bool { return len(s) <= 160 && moduleRE.MatchString(s) }
func SafePath(s string) bool {
	return s != "" && len(s) <= 250 && s != "." && s == path.Clean(s) && !strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "../") && s != ".." && !strings.ContainsAny(s, "\\:\x00\r\n\t")
}
func MetadataName(s string) bool {
	if strings.HasSuffix(s, ".go") {
		return false
	}
	b := strings.ToUpper(path.Base(s))
	return b == "GO.SUM" || b == "GO2GNO-SOURCE.JSON" || b == "GO2GNO-DEPENDENCIES.JSON" || b == "LICENSE" || b == "LICENCE" || b == "COPYING" || b == "NOTICE" || strings.HasPrefix(b, "LICENSE.") || strings.HasPrefix(b, "LICENCE.") || strings.HasPrefix(b, "COPYING.") || strings.HasPrefix(b, "NOTICE.") || strings.HasPrefix(b, "LICENSE-") || strings.HasPrefix(b, "COPYING-")
}
func allowedName(s string) bool {
	return strings.HasSuffix(s, ".go") || path.Base(s) == "go.mod" || MetadataName(s)
}
func AllowedName(s string) bool { return allowedName(s) }

type DiagnosticGroup struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	Count    int    `json:"count"`
}

func (r *Result) summarize() {
	m := map[string]int{}
	for _, d := range r.Diagnostics {
		m[d.Severity+"|"+d.Rule]++
		if d.Severity == "error" {
			if strings.HasSuffix(d.File, "_test.go") {
				r.TestErrors++
			} else {
				r.SourceErrors++
			}
		}
	}
	for k, n := range m {
		a, b, _ := strings.Cut(k, "|")
		r.Groups = append(r.Groups, DiagnosticGroup{b, a, n})
	}
	sort.Slice(r.Groups, func(i, j int) bool {
		a, b := r.Groups[i], r.Groups[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return a.Severity < b.Severity
	})
}
func derivedModule(original string) string {
	parts := strings.Split(original, "/")
	if len(parts) < 2 {
		return DefaultModule
	}
	name := strings.ToLower(strings.Join(parts[1:], "_"))
	name = regexp.MustCompile(`[^a-z0-9_]+`).ReplaceAllString(name, "_")
	name = strings.Trim(name, "_")
	if name == "" {
		return DefaultModule
	}
	if name[0] < 'a' || name[0] > 'z' {
		name = "pkg_" + name
	}
	if len(name) > 100 {
		name = name[:100]
	}
	return "gno.land/p/demo/" + name + fmt.Sprintf("_%x", sha256.Sum256([]byte(original)))[:9]
}

func (r *Result) add(p token.Position, sev, rule, msg string) {
	r.Diagnostics = append(r.Diagnostics, Diagnostic{p.Filename, p.Line, p.Column, sev, rule, msg})
	switch sev {
	case "error":
		r.Errors++
	case "warning":
		r.Warnings++
	case "change":
		r.Changes++
	}
}
func (r *Result) note(file, sev, rule, msg string) {
	r.add(token.Position{Filename: file, Line: 1, Column: 1}, sev, rule, msg)
}

type group struct {
	dir, name, importPath string
	files                 []*ast.File
	info                  *types.Info
	pkg                   *types.Package
	checking, done        bool
	typeErr               []types.Error
	testFiles             map[*ast.File]bool
}
type project struct {
	fs     *token.FileSet
	groups map[string]*group
	std    types.Importer
	r      *Result
}

func (p *project) Import(s string) (*types.Package, error) {
	if g := p.groups[s]; g != nil {
		return p.check(g)
	}
	if strings.Contains(strings.Split(s, "/")[0], ".") || s == "C" {
		return nil, fmt.Errorf("external dependency %q is not available in the offline analyzer", s)
	}
	return p.std.Import(s)
}
func (p *project) check(g *group) (*types.Package, error) {
	if g.done {
		if g.pkg == nil {
			return nil, fmt.Errorf("package unavailable")
		}
		return g.pkg, nil
	}
	if g.checking {
		return nil, fmt.Errorf("import cycle: %s", g.importPath)
	}
	g.checking = true
	g.info = &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Instances: map[*ast.Ident]types.Instance{}, Implicits: map[ast.Node]types.Object{}}
	cfg := types.Config{Importer: p, GoVersion: analyzerVersion(), Error: func(e error) {
		if te, ok := e.(types.Error); ok {
			g.typeErr = append(g.typeErr, te)
			rule := "GO_TYPE"
			if strings.Contains(te.Msg, "could not import") {
				rule = "GO_DEPENDENCY"
			}
			p.r.add(p.fs.Position(te.Pos), "error", rule, te.Msg)
		}
	}}
	g.pkg, _ = cfg.Check(g.importPath, p.fs, g.files, g.info)
	g.done = true
	g.checking = false
	if g.pkg == nil {
		return nil, fmt.Errorf("package unavailable")
	}
	return g.pkg, nil
}
func Convert(req Request) (Result, error) { return ConvertContext(context.Background(), req) }

// ConvertContext checks cancellation between expensive stages and files.
func ConvertContext(ctx context.Context, req Request) (Result, error) {
	r := Result{Files: []File{}, Diagnostics: []Diagnostic{}, Validation: Validation{Status: "not_requested"}, Module: req.Module}
	if r.Module == "" {
		r.Module = DefaultModule
	}
	if !ValidModule(r.Module) {
		return r, fmt.Errorf("module must be a Gno package path such as %s", DefaultModule)
	}
	if req.PruneUnusedGenerics && !req.ClosedWorld {
		return r, fmt.Errorf("pruning unused generic APIs requires explicit closed-world mode")
	}
	if req.Architecture != "" && req.Architecture != "auto" && req.Architecture != "pure" && req.Architecture != "realm" {
		return r, fmt.Errorf("architecture must be auto, pure or realm")
	}
	if len(req.Files) == 0 || len(req.Files) > MaxFiles {
		return r, fmt.Errorf("provide 1–%d files", MaxFiles)
	}
	sources := map[string]string{}
	total := 0
	originalModule := ""
	modules := map[string]string{}
	names := []string{}
	for _, f := range req.Files {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if !SafePath(f.Name) || !allowedName(f.Name) || strings.HasPrefix(f.Name, "_go2gno/") {
			return r, fmt.Errorf("unsupported file path: %q", f.Name)
		}
		if _, ok := sources[f.Name]; ok {
			return r, fmt.Errorf("duplicate file %q", f.Name)
		}
		total += len(f.Content)
		if total > MaxBytes {
			return r, fmt.Errorf("source exceeds 10 MiB")
		}
		sources[f.Name] = f.Content
		names = append(names, f.Name)
		if path.Base(f.Name) == "go.mod" {
			if m := moduleIdentity(f.Content); m != "" {
				modules[path.Dir(f.Name)] = m
				if f.Name == "go.mod" {
					originalModule = m
				}
			}
		}

	}
	sort.Strings(names)
	selected, err := packageScope(req, sources)
	if err != nil {
		return r, err
	}
	if next, originals := prepareStaticData(req, sources, modules, selected); len(originals) > 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		for n, src := range originals {
			out.Files = append(out.Files, File{"_go2gno/static-original/" + n, src})
			out.note(n, "change", "STATIC_DATA", "Recognized audited unidecode decoder; precomputed immutable lookup without executing input code. Original source preserved.")
		}
		sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
		sort.SliceStable(out.Diagnostics, func(i, j int) bool {
			a, b := out.Diagnostics[i], out.Diagnostics[j]
			if a.File != b.File {
				return a.File < b.File
			}
			if a.Line != b.Line {
				return a.Line < b.Line
			}
			return a.Column < b.Column
		})
		out.Groups = nil
		out.SourceErrors = 0
		out.TestErrors = 0
		out.summarize()
		return out, nil
	}
	originalTests, err := excludeTestFunctions(req, sources, selected)
	if err != nil {
		return r, err
	}
	for _, name := range names {
		if original, ok := originalTests[name]; ok {
			r.Files = append(r.Files, File{"_go2gno/excluded-functions/" + name, original})
		}
	}
	for _, item := range req.ExcludeFunctions {
		r.ExcludedFunctions = append(r.ExcludedFunctions, item)
		file, _, _ := strings.Cut(item, ":")
		r.note(file, "warning", "TEST_FUNCTION_EXCLUDED", "Explicit function exclusion: "+item+"; original file preserved, function not validated.")
	}
	excludeTests := map[string]bool{}
	if len(req.ExcludeTests) > MaxFiles {
		return r, fmt.Errorf("too many excluded tests")
	}
	for _, name := range req.ExcludeTests {
		if !SafePath(name) || !strings.HasSuffix(name, "_test.go") {
			return r, fmt.Errorf("test exclusion must name a relative _test.go file")
		}
		if _, ok := sources[name]; !ok {
			return r, fmt.Errorf("excluded test not found: %s", name)
		}
		excludeTests[name] = true
	}
	r.OriginalModule = originalModule
	for _, name := range names {
		if path.Base(name) == "go.mod" {
			if v := requiredGo(sources[name]); v != "" && version.Compare(v, analyzerVersion()) > 0 {
				r.note(name, "warning", "GO_VERSION_REVIEW", "Source requests "+v+"; analyzer was built with "+analyzerVersion()+". Rebuild Go2Gno using a sufficiently recent Go compiler for reliable type inference.")
			}
		}
	}
	r.SourceURL = req.SourceURL
	r.SourceRevision = req.SourceRevision
	if meta := sources["go2gno-source.json"]; meta != "" {
		var m struct {
			URL      string `json:"url"`
			Revision string `json:"revision"`
		}
		if json.Unmarshal([]byte(meta), &m) == nil {
			r.SourceURL = m.URL
			r.SourceRevision = m.Revision
		}
	}
	if req.Module == "" || req.Module == DefaultModule {
		identity := originalModule
		if identity == "" && strings.HasPrefix(r.SourceURL, "https://github.com/") {
			identity = strings.TrimPrefix(r.SourceURL, "https://")
		}
		r.Module = derivedModule(identity)
	}
	for _, name := range names {
		if MetadataName(name) {
			r.Files = append(r.Files, File{name, sources[name]})
		} else if path.Base(name) == "go.mod" {
			r.Files = append(r.Files, File{"_go2gno/original/" + name, sources[name]})
		}
	}
	tags := []string{"purego"}
	seenTags := map[string]bool{"purego": true}
	for _, tag := range req.BuildTags {
		switch tag {
		case "purego", "appengine", "safe", "noasm":
		default:
			return r, fmt.Errorf("unsupported migration build tag %q (allowed: purego, appengine, safe, noasm)", tag)
		}
		if !seenTags[tag] {
			tags = append(tags, tag)
			seenTags[tag] = true
		}
	}
	sort.Strings(tags)
	r.BuildTags = tags
	bc := build.Context{GOOS: "linux", GOARCH: "amd64", Compiler: "gc", CgoEnabled: false, JoinPath: path.Join, BuildTags: tags, ReleaseTags: releaseTags(), OpenFile: func(n string) (io.ReadCloser, error) {
		v, ok := sources[n]
		if !ok {
			return nil, fmt.Errorf("missing file %s", n)
		}
		return io.NopCloser(strings.NewReader(v)), nil
	}}
	fs := token.NewFileSet()
	p := project{fs: fs, groups: map[string]*group{}, std: importer.Default(), r: &r}
	byKey := map[string]*group{}
	fileGroup := map[string]*group{}
	parsed := map[string]*ast.File{}
	dirs := map[string]bool{}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if !strings.HasSuffix(name, ".go") {
			continue
		}
		src := sources[name]
		if len(selected) > 0 && !selected[path.Dir(name)] {
			r.Excluded = append(r.Excluded, name)
			r.note(name, "warning", "PACKAGE_EXCLUDED", "Package outside requested migration scope; original preserved.")
			r.Files = append(r.Files, File{"_go2gno/excluded/" + name, src})
			continue
		}
		if (req.SkipTests && strings.HasSuffix(name, "_test.go")) || excludeTests[name] {
			r.Excluded = append(r.Excluded, name)
			r.note(name, "warning", "TEST_EXCLUDED", "Test excluded by request; preserved as original source, not validated.")
			r.Files = append(r.Files, File{"_go2gno/excluded/" + name, src})
			continue
		}
		match, buildErr := bc.MatchFile(path.Dir(name), path.Base(name))
		if buildErr != nil {
			r.note(name, "error", "BUILD_CONSTRAINT", buildErr.Error())
		} else if !match {
			r.Excluded = append(r.Excluded, name)
			r.note(name, "warning", "BUILD_EXCLUDED", "File excluded for linux/amd64, cgo disabled and selected tags: "+strings.Join(tags, ", ")+"; preserved as original source.")
			r.Files = append(r.Files, File{"_go2gno/excluded/" + name, src})
			continue
		}
		f, err := parser.ParseFile(fs, name, src, parser.ParseComments|parser.AllErrors)
		if err != nil {
			if errs, ok := err.(scanner.ErrorList); ok {
				for _, e := range errs {
					r.add(e.Pos, "error", "GO_SYNTAX", e.Msg)
				}
			} else {
				r.note(name, "error", "GO_SYNTAX", err.Error())
			}
			r.Files = append(r.Files, File{strings.TrimSuffix(name, ".go") + ".gno", src})
			continue
		}
		parsed[name] = f
		dir := path.Dir(name)
		dirs[dir] = true
		key := dir + "|" + f.Name.Name
		g := byKey[key]
		if g == nil {
			ip := packageImportPath(dir, modules)
			if strings.HasSuffix(f.Name.Name, "_test") {
				ip += "_test"
			}
			g = &group{dir: dir, name: f.Name.Name, importPath: ip, testFiles: map[*ast.File]bool{}}
			byKey[key] = g
			if old := p.groups[ip]; old != nil && old != g {
				r.note(name, "error", "PACKAGE_COLLISION", "Multiple selected packages share Go import path "+ip)
			} else {
				p.groups[ip] = g
			}
		}
		g.files = append(g.files, f)
		g.testFiles[f] = strings.HasSuffix(name, "_test.go")
		fileGroup[name] = g
	}
	if len(parsed) == 0 && len(dirs) == 0 {
		hasDraft := false
		for _, f := range r.Files {
			if strings.HasSuffix(f.Name, ".gno") {
				hasDraft = true
			}
		}
		if !hasDraft {
			return r, fmt.Errorf("no active Go source files for selected build profile")
		}
	}
	keys := []string{}
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		p.check(byKey[k])
	}
	// A standalone Go executable is not an importable library. Its observed
	// generic instances can therefore be specialized by default, while ordinary
	// libraries keep the explicit closed-world opt-in and public API checks.
	if !req.ClosedWorld && len(originalTests) == 0 {
		for _, g := range byKey {
			if g.name == "main" && g.dir == "." && len(g.typeErr) == 0 && g.pkg != nil && executablePackages(byKey) {
				if fn, ok := g.pkg.Scope().Lookup("main").(*types.Func); ok {
					sig := fn.Type().(*types.Signature)
					if sig.Params().Len() == 0 && sig.Results().Len() == 0 && !sig.Variadic() {
						req.ClosedWorld = true
						req.executableScope = true
					}
				}
			}
		}
	}
	if req.executableScope {
		r.note("go.mod", "warning", "EXECUTABLE_SCOPE", "Go executable project uses observed-type specialization; exported generic names and math/big type identity can change. Review entry points before deploying as a Gno library.")
	}
	if next, originals := prepareOwnedState(req, fs, byKey, sources); len(originals) > 0 && len(originalTests) == 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		if !addsGoTypeErrors(r.Diagnostics, out.Diagnostics) && out.Errors == 0 {
			for n, src := range originals {
				out.Files = append(out.Files, File{"_go2gno/state-original/" + n, src})
				out.note(n, "change", "STATE_LOCALIZED", "Executable-private scalar collection is initialized as a fresh caller-owned value; the foreign package remains immutable.")
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			return out, nil
		}
	}
	if next, originals := prepareComplex(req, fs, byKey, sources); len(originals) > 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		if !addsGoTypeErrors(r.Diagnostics, out.Diagnostics) && out.Errors == 0 {
			for n, src := range originals {
				out.Files = append(out.Files, File{"_go2gno/complex-original/" + n, src})
				out.note(n, "change", "COMPLEX_TYPED", "Lowered supported typed complex arithmetic to concrete real/imaginary pairs; dynamic type identity and unsupported operations are not emulated.")
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			return out, nil
		}
	}
	if next, originals := prepareDotImports(req, fs, byKey, sources); len(originals) > 0 && len(originalTests) == 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		if !addsGoTypeErrors(r.Diagnostics, out.Diagnostics) {
			for n, src := range originals {
				out.Files = append(out.Files, File{"_go2gno/dot-original/" + n, src})
				out.note(n, "change", "DOT_IMPORT_QUALIFIED", "Qualified dot-imported identifiers using resolved Go symbols; original source preserved.")
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			return out, nil
		}
		r.note("", "warning", "DOT_IMPORT_ROLLBACK", "Dot-import qualification introduced type errors; original imports retained.")
	}
	if next, originals := prepareReserved(req, fs, byKey, sources); len(originals) > 0 && len(originalTests) == 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		if !addsGoTypeErrors(r.Diagnostics, out.Diagnostics) {
			for n, src := range originals {
				out.Files = append(out.Files, File{"_go2gno/reserved-original/" + n, src})
				out.note(n, "change", "RESERVED_RENAMED", "Renamed conflicting predeclared identifiers by resolved Go object identity; original source preserved.")
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			sort.SliceStable(out.Diagnostics, func(i, j int) bool {
				a, b := out.Diagnostics[i], out.Diagnostics[j]
				if a.File != b.File {
					return a.File < b.File
				}
				if a.Line != b.Line {
					return a.Line < b.Line
				}
				return a.Column < b.Column
			})
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			return out, nil
		}
		r.note("", "warning", "RESERVED_ROLLBACK", "Identifier migration introduced Go type errors; original names retained.")
	}
	if next, originals := prepareStdlib(req, fs, byKey, sources); len(originals) > 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		if !addsGoTypeErrors(r.Diagnostics, out.Diagnostics) {
			for n, src := range originals {
				out.Files = append(out.Files, File{"_go2gno/stdlib-original/" + n, src})
				out.note(n, "change", "STDLIB_PORT", "Redirected supported standard-library imports to bundled pure-Go compatibility sources; original source preserved.")
				out.note(n, "warning", "STDLIB_PORT_ABI", "Bundled port changes package/type identity and may have different performance; validate in GnoVM.")
				if strings.Contains(src, `"crypto/sha256"`) || strings.Contains(src, `"crypto/sha512"`) || strings.Contains(src, `"crypto/hmac"`) {
					out.note(n, "warning", "CRYPTO_PORT_REVIEW", "Pure-Go cryptographic compatibility sources have not been independently audited; VM timing, security and gas costs are not guaranteed.")
				}
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			sort.SliceStable(out.Diagnostics, func(i, j int) bool {
				a, b := out.Diagnostics[i], out.Diagnostics[j]
				if a.File != b.File {
					return a.File < b.File
				}
				if a.Line != b.Line {
					return a.Line < b.Line
				}
				return a.Column < b.Column
			})
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			return out, nil
		}
		r.note("", "warning", "STDLIB_PORT_ROLLBACK", "Bundled standard-library migration introduced Go type errors; original imports retained.")
	}
	if next, originals := prepareLocalTypes(req, fs, byKey, sources); len(originals) > 0 && len(originalTests) == 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		if !addsGoTypeErrors(r.Diagnostics, out.Diagnostics) {
			for n, src := range originals {
				out.Files = append(out.Files, File{"_go2gno/local-types-original/" + n, src})
				out.note(n, "change", "LOCAL_TYPE_HOIST", "Promoted function-local concrete types for closed-world specialization; original source preserved.")
				out.note(n, "warning", "LOCAL_TYPE_NAME", "Type display names change; review reflection and serialization behavior.")
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			return out, nil
		}
		r.note("", "warning", "LOCAL_TYPE_ROLLBACK", "Local type promotion introduced type errors; original declarations retained.")
	}
	if next, originals := prepareBigInt(req, fs, byKey, sources); len(originals) > 0 && len(originalTests) == 0 {
		out, e := ConvertContext(ctx, next)
		if e != nil {
			return out, e
		}
		if !addsGoTypeErrors(r.Diagnostics, out.Diagnostics) {
			for n, src := range originals {
				out.Files = append(out.Files, File{"_go2gno/big-original/" + n, src})
				out.note(n, "change", "BIGINT_RUNTIME", "Replaced supported math/big API with bundled arbitrary-precision integer/rational runtime; original source preserved.")
				out.note(n, "warning", "BIGINT_ABI", "Closed-world compatibility subset: type identity, implicit formatting/serialization interfaces, gas costs and cryptographic timing are not equivalent to full math/big. Validate explicitly.")
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			return out, nil
		}
		r.note("go.mod", "warning", "BIGINT_ROLLBACK", "Numeric compatibility adaptation introduced new Go type errors; original math/big import retained.")
	}
	// Collect names across each package so generated helpers cannot collide.
	used := map[*group]map[string]bool{}
	for _, g := range byKey {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		used[g] = map[string]bool{}
		for _, f := range g.files {
			ast.Inspect(f, func(n ast.Node) bool {
				if i, ok := n.(*ast.Ident); ok {
					used[g][i.Name] = true
				}
				return true
			})
		}
	}
	limit := 4
	if req.ClosedWorld {
		limit = 12
	}
	if req.specializationPass < limit {
		genericReq := req
		if len(originalTests) > 0 {
			genericReq.Files = append([]File(nil), req.Files...)
			for i, f := range genericReq.Files {
				if _, ok := originalTests[f.Name]; ok {
					genericReq.Files[i].Content = sources[f.Name]
				}
			}
			genericReq.ExcludeFunctions = nil
		}
		next, notes := specializeStructured(genericReq, fs, byKey, keys, sources, used)
		if len(notes) == 0 {
			next, notes = specializeGroups(genericReq, fs, byKey, keys, sources, used)
		}
		if len(notes) > 0 {
			next.specializationPass = req.specializationPass + 1
			out, err := ConvertContext(ctx, next)
			if err != nil {
				return out, err
			}
			// Roll back a specialization that breaks the original Go type check.
			rejected := addsGoTypeErrors(r.Diagnostics, out.Diagnostics)
			if rejected {
				fallback := req
				fallback.specializationPass = limit
				safe, e := ConvertContext(ctx, fallback)
				if e != nil {
					return safe, e
				}
				safe.note("", "warning", "GENERIC_ROLLBACK", "A specialization introduced new Go type errors; reverted it. Original declarations remain visible for review.")
				safe.Groups = nil
				safe.SourceErrors = 0
				safe.TestErrors = 0
				safe.summarize()
				return safe, nil
			}
			if len(originalTests) > 0 {
				for _, name := range names {
					if original, ok := originalTests[name]; ok {
						out.Files = append(out.Files, File{"_go2gno/excluded-functions/" + name, original})
					}
				}
				for _, item := range req.ExcludeFunctions {
					out.ExcludedFunctions = append(out.ExcludedFunctions, item)
					file, _, _ := strings.Cut(item, ":")
					out.note(file, "warning", "TEST_FUNCTION_EXCLUDED", "Explicit function exclusion: "+item+"; original file preserved, function not validated.")
				}
				sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			}
			pruned := map[string]bool{}
			for _, n := range notes {
				if n.count == 0 {
					out.add(n.pos, "warning", "GENERIC_API_PRUNED", "Unused generic declaration "+n.name+" omitted for this explicitly selected closed-world scope; original file preserved.")
					if !pruned[n.file] {
						pruned[n.file] = true
						name := "_go2gno/generic-original/" + n.file
						exists := false
						for _, f := range out.Files {
							if f.Name == name {
								exists = true
								break
							}
						}
						if !exists {
							out.Files = append(out.Files, File{name, sources[n.file]})
						}
					}
					continue
				}
				out.add(n.pos, "change", "GENERIC_SPECIALIZE", fmt.Sprintf("Specialized declaration %s for %d concrete type combination(s).", n.name, n.count))
			}
			for _, n := range notes {
				if n.count > 0 && ast.IsExported(n.name) {
					out.add(n.pos, "warning", "GENERIC_API_CHANGED", "Exported generic API specialized for observed concrete uses only; callers using other types must migrate explicitly.")
				}
			}
			sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			if req.PruneUnusedGenerics {
				original := map[string]string{}
				for _, f := range req.Files {
					original[f.Name] = f.Content
				}
				for _, f := range next.Files {
					if old, ok := original[f.Name]; ok && old != f.Content {
						n := "_go2gno/generic-original/" + f.Name
						found := false
						for i := range out.Files {
							if out.Files[i].Name == n {
								out.Files[i].Content = old
								found = true
								break
							}
						}
						if !found {
							out.Files = append(out.Files, File{n, old})
						}
					}
				}
				sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Name < out.Files[j].Name })
			}
			out.Groups = nil
			out.SourceErrors = 0
			out.TestErrors = 0
			out.summarize()
			sort.SliceStable(out.Diagnostics, func(i, j int) bool {
				a, b := out.Diagnostics[i], out.Diagnostics[j]
				if a.File != b.File {
					return a.File < b.File
				}
				if a.Line != b.Line {
					return a.Line < b.Line
				}
				return a.Column < b.Column
			})
			return out, nil
		}
	}
	for dir := range dirs {
		r.IncludedPackages = append(r.IncludedPackages, dir)
	}
	sort.Strings(r.IncludedPackages)
	targets := planArchitecture(req, &r, fs, byKey, keys)
	localImports := map[string]string{}
	for ip, g := range p.groups {
		if strings.HasSuffix(g.name, "_test") {
			continue
		}
		target := targets[g.dir]
		if ValidModule(target) {
			localImports[ip] = target
		}
	}
	tbPlans := map[*ast.File][]*ast.SelectorExpr{}
	tbNames := map[*group]string{}
	tbDeclare := map[*ast.File]bool{}
	for _, g := range byKey {
		plans := testingTBPlans(g)
		safe := true
		for f, n := range plans {
			if !testingTBImportSafe(g, f, n) {
				safe = false
			}
		}
		if !safe || len(plans) == 0 {
			continue
		}
		name := "go2gnoTestingTB"
		for i := 2; used[g][name]; i++ {
			name = fmt.Sprintf("go2gnoTestingTB%d", i)
		}
		used[g][name] = true
		tbNames[g] = name
		first := true
		for _, f := range g.files {
			if n := plans[f]; len(n) > 0 {
				tbPlans[f] = n
				if first {
					tbDeclare[f] = true
					first = false
				}
			}
		}
	}

	syncPlans := map[*ast.File][]syncMapPlan{}
	for _, g := range byKey {
		for f, p := range syncMapPlans(g, used[g]) {
			syncPlans[f] = p
		}
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		f := parsed[name]
		if f == nil {
			continue
		}
		g := fileGroup[name]
		tf := fs.File(f.Pos())
		st := state{r: &r, fs: fs, file: tf, src: sources[name], info: g.info, pkg: g.pkg, used: used[g], helpers: map[string]string{}, helperNames: map[string]string{}, removed: map[*types.PkgName]int{}, originalModule: originalModule, dir: g.dir, localImports: localImports, executable: req.executableScope}
		for _, plan := range syncPlans[f] {
			st.applySync(plan)
		}
		st.adaptTestingTB(tbPlans[f], tbNames[g], tbDeclare[f])
		st.run(f)
		out := st.output(f)
		r.Files = append(r.Files, File{strings.TrimSuffix(name, ".go") + ".gno", out})
	}
	for dir := range dirs {
		mod := targets[dir]
		if !ValidModule(mod) {
			r.note(dir, "error", "MODULE_PATH", "Directory name is not a valid Gno package path: "+mod)
			continue
		}
		r.Files = append(r.Files, File{path.Join(dir, "gnomod.toml"), fmt.Sprintf("module = %q\ngno = \"0.9\"\n", mod)})
	}
	if len(dirs) > 1 {
		r.Files = append(r.Files, File{"gnowork.toml", ""})
	}
	postcheck(ctx, &r, targets)
	if err := ctx.Err(); err != nil {
		return r, err
	}
	sort.Slice(r.Files, func(i, j int) bool { return r.Files[i].Name < r.Files[j].Name })
	sort.SliceStable(r.Diagnostics, func(i, j int) bool {
		a, b := r.Diagnostics[i], r.Diagnostics[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	r.summarize()
	return r, nil
}

type edit struct {
	start, end int
	text       string
}
type state struct {
	executable           bool
	astFile              *ast.File
	r                    *Result
	fs                   *token.FileSet
	file                 *token.File
	src                  string
	info                 *types.Info
	pkg                  *types.Package
	used                 map[string]bool
	helpers, helperNames map[string]string
	edits                []edit
	removed              map[*types.PkgName]int
	originalModule, dir  string
	localImports         map[string]string
	discarded            map[*ast.CallExpr]bool
	arrayCopies          map[*ast.CallExpr]*ast.StarExpr
	arrayNoEval          map[*ast.CallExpr]bool
	generatedImports     map[string]string
}

func (s *state) diag(n ast.Node, sev, rule, msg string) {
	s.r.add(s.fs.Position(n.Pos()), sev, rule, msg)
}
func (s *state) replace(n ast.Node, v string) {
	s.edits = append(s.edits, edit{s.file.Offset(n.Pos()), s.file.Offset(n.End()), v})
}
func (s *state) name(base string) string {
	n := "go2gno" + base
	for i := 2; s.used[n]; i++ {
		n = "go2gno" + base + strconv.Itoa(i)
	}
	s.used[n] = true
	return n
}
func (s *state) helper(key, base, body string) string {
	if n := s.helperNames[key]; n != "" {
		return n
	}
	n := s.name(base)
	s.helperNames[key] = n
	s.helpers[n] = strings.ReplaceAll(body, "$NAME", n)
	return n
}

// typeText permits only types that can be named from a package-level helper.
func (s *state) typeText(t types.Type) (string, bool) {
	if t == nil {
		return "", false
	}
	t = types.Unalias(t)
	switch v := t.(type) {
	case *types.Basic:
		if v.Info()&types.IsUntyped != 0 || v.Kind() == types.UnsafePointer || v.Kind() == types.Uintptr || v.Kind() == types.Invalid || v.Info()&types.IsComplex != 0 {
			return "", false
		}
		return v.Name(), true
	case *types.Named:
		if v.Obj().Pkg() != nil && v.Obj().Pkg().Path() == "reflect" && v.Obj().Name() == "Kind" {
			return s.reflectKindType()
		}
		if name, ok := s.jsonNamedType(v); ok {
			return name, true
		}
		o := v.Obj()
		if o == types.Universe.Lookup("error") {
			return "error", true
		}
		if o.Pkg() == nil || s.pkg == nil || o.Parent() != o.Pkg().Scope() || v.TypeArgs().Len() != 0 {
			return "", false
		}
		if o.Pkg() == s.pkg {
			return o.Name(), true
		}
		// Use only existing imports in this file. Adding imports while merely
		// probing a candidate helper could leave unused imports on rejection.
		if s.file == nil || s.info == nil || !o.Exported() {
			return "", false
		}
		ip := o.Pkg().Path()
		if _, ok := s.localImports[ip]; !ok && !supported[ip] {
			return "", false
		}
		for _, obj := range s.info.Implicits {
			if pn, ok := obj.(*types.PkgName); ok && pn.Imported() == o.Pkg() && pn.Pos() >= s.file.Pos(0) && pn.Pos() <= s.file.Pos(s.file.Size()) {
				return pn.Name() + "." + o.Name(), true
			}
		}
		for id, obj := range s.info.Defs {
			if pn, ok := obj.(*types.PkgName); ok && pn.Imported() == o.Pkg() && id.Pos() >= s.file.Pos(0) && id.Pos() <= s.file.Pos(s.file.Size()) && id.Name != "." && id.Name != "_" {
				return id.Name + "." + o.Name(), true
			}
		}
		return "", false
	case *types.Interface:
		if !v.IsMethodSet() {
			return "", false
		}
		var methods []string
		for i := 0; i < v.NumMethods(); i++ {
			m := v.Method(i)
			if !m.Exported() && m.Pkg() != s.pkg {
				return "", false
			}
			signature, ok := s.typeText(m.Type())
			if !ok {
				return "", false
			}
			methods = append(methods, m.Name()+strings.TrimPrefix(signature, "func"))
		}
		return "interface{" + strings.Join(methods, ";") + "}", true
	case *types.Struct:
		var fields []string
		for i := 0; i < v.NumFields(); i++ {
			f := v.Field(i)
			if !f.Exported() && f.Pkg() != s.pkg {
				return "", false
			}
			typ, ok := s.typeText(f.Type())
			if !ok {
				return "", false
			}
			if !f.Embedded() {
				typ = f.Name() + " " + typ
			}
			if v.Tag(i) != "" {
				typ += " " + strings.ReplaceAll(strconv.Quote(v.Tag(i)), "$", "\\x24")
			}
			fields = append(fields, typ)
		}
		return "struct{" + strings.Join(fields, ";") + "}", true
	case *types.Signature:
		if v.TypeParams().Len() != 0 {
			return "", false
		}
		tuple := func(a *types.Tuple, variadic bool) (string, bool) {
			var out []string
			for i := 0; i < a.Len(); i++ {
				t := a.At(i).Type()
				prefix := ""
				if variadic && i == a.Len()-1 {
					sl, ok := t.(*types.Slice)
					if !ok {
						return "", false
					}
					t = sl.Elem()
					prefix = "..."
				}
				txt, ok := s.typeText(t)
				if !ok {
					return "", false
				}
				out = append(out, prefix+txt)
			}
			return strings.Join(out, ","), true
		}
		p, ok := tuple(v.Params(), v.Variadic())
		r, ok2 := tuple(v.Results(), false)
		if !ok || !ok2 {
			return "", false
		}
		if r != "" {
			r = " (" + r + ")"
		}
		return "func(" + p + ")" + r, true
	case *types.Slice:
		x, ok := s.typeText(v.Elem())
		return "[]" + x, ok
	case *types.Map:
		k, ok := s.typeText(v.Key())
		e, ok2 := s.typeText(v.Elem())
		return "map[" + k + "]" + e, ok && ok2
	case *types.Pointer:
		x, ok := s.typeText(v.Elem())
		return "*" + x, ok
	case *types.Array:
		x, ok := s.typeText(v.Elem())
		return fmt.Sprintf("[%d]%s", v.Len(), x), ok
	default:
		return "", false
	}
}
func (s *state) call(c *ast.CallExpr) bool {
	if s.reflectKindCall(c) || s.sliceArray(c) {
		return true
	}
	if s.explicitLibrary(c) {
		return true
	}
	switch fn := c.Fun.(type) {
	case *ast.Ident:
		obj, ok := s.info.Uses[fn].(*types.Builtin)
		if !ok {
			return true
		}
		name := obj.Name()
		switch name {
		case "min", "max":
			return s.minmax(c, name)
		case "clear":
			s.clear(c)
		case "complex", "real", "imag":
			s.diag(c, "error", "COMPLEX", "Complex numbers are not supported by Gno.")
		}
	case *ast.SelectorExpr:
		id, ok := fn.X.(*ast.Ident)
		if !ok {
			return true
		}
		p, ok := s.info.Uses[id].(*types.PkgName)
		if !ok {
			return true
		}
		if p.Imported().Path() == "fmt" && !strings.HasSuffix(s.file.Name(), "_test.go") {
			if !s.fmtPlain(c, fn, p) && !s.wrapError(c, fn, p) && !s.scanV13(c, fn, p) {
				if fn.Sel.Name == "Sprintf" || fn.Sel.Name == "Errorf" || (fn.Sel.Name == "Printf" && s.discarded[c]) {
					if !s.formatString(c, fn, p) {
						s.formatExtra(c, fn, p)
					}
				} else {
					s.formatExtra(c, fn, p)
				}
			}
		} else if p.Imported().Path() == "encoding/xml" {
			s.xmlMarshalCall(c, fn, p)
		} else if p.Imported().Path() == "reflect" {
			s.reflectEqualCall(c, fn, p)
		} else if p.Imported().Path() == "encoding/json" {
			if fn.Sel.Name != "Unmarshal" || !s.jsonString(c, fn, p) {
				s.jsonStatic(c, fn, p)
			}
		} else if p.Imported().Path() == "errors" {
			if !s.errorJoin(c, fn, p) {
				s.errorAs(c, fn, p)
			}
		} else if p.Imported().Path() == "encoding/binary" {
			if !s.binaryVarint(c, fn, p) {
				s.binaryStatic(c, fn, p)
			}
		} else if p.Imported().Path() == "cmp" {
			s.compareCall(c, fn, p)
		} else if p.Imported().Path() == "slices" || p.Imported().Path() == "maps" {
			s.library(c, fn, p)
		} else if p.Imported().Path() == "sort" {
			s.sortV07(c, fn, p)
		} else if p.Imported().Path() == "time" && fn.Sel.Name == "Now" {
			s.diag(c, "warning", "TIME_REVIEW", "Gno time reflects chain context, not the original wall clock.")
		}

	}
	return true
}
func (s *state) minmax(c *ast.CallExpr, name string) bool {
	tv := s.info.Types[c]
	if tv.Type == nil || len(c.Args) == 0 {
		s.diag(c, "error", "MINMAX_TYPE", "Cannot infer min/max type.")
		return true
	}
	b, ok := types.Unalias(tv.Type).Underlying().(*types.Basic)
	if !ok || b.Info()&(types.IsInteger|types.IsString|types.IsFloat) == 0 {
		s.diag(c, "error", "MINMAX_TYPE", "Only concrete ordered types can be safely converted.")
		return true
	}
	if tv.Value != nil {
		v := tv.Value.ExactString()
		if tv.Value.Kind() == constant.String {
			v = strconv.Quote(constant.StringVal(tv.Value))
		} else if tv.Value.Kind() == constant.Float {
			parts := strings.Split(v, "/")
			if len(parts) == 2 {
				v = "(" + parts[0] + ".0/" + parts[1] + ".0)"
			} else if !strings.ContainsAny(v, ".eE") {
				v += ".0"
			}
		} else if b.Kind() == types.UntypedRune {
			v = "('\\x00' + (" + v + "))"
		}
		if b.Info()&types.IsUntyped == 0 {
			typ, ok := s.typeText(tv.Type)
			if !ok {
				s.diag(c, "error", "MINMAX_TYPE", "Constant type cannot be named safely.")
				return true
			}
			v = typ + "(" + v + ")"
		}
		s.replace(c, v)
		s.diag(c, "change", "CONST_MINMAX", "Folded constant "+name+" without losing constant-expression semantics.")
		return false
	}
	typ, ok := s.typeText(tv.Type)
	if !ok {
		s.diag(c, "error", "MINMAX_TYPE", "Type cannot be named safely in a generated helper.")
		return true
	}
	args := []string{}
	body := "result := a0\n"
	op := "<"
	if name == "max" {
		op = ">"
	}
	float := b.Info()&types.IsFloat != 0
	mathAlias := ""
	if float && len(c.Args) > 1 {
		var yes bool
		mathAlias, yes = s.helperImport("math", "Math")
		if !yes {
			s.diag(c, "error", "MINMAX_TYPE", "Cannot safely add math import for float signed-zero semantics.")
			return true
		}
	}
	for i := range c.Args {
		a := fmt.Sprintf("a%d", i)
		args = append(args, a+" "+typ)
		if i > 0 {
			if float {
				neg := mathAlias + ".Signbit(float64(" + a + "))"
				if name == "max" {
					neg = "!" + neg
				}
				body += fmt.Sprintf("if %s!=%s{return %s};if result!=result{return result};if %s %s result || (%s==0&&result==0&&%s){result=%s}\n", a, a, a, a, op, a, neg, a)
			} else {
				body += fmt.Sprintf("if %s %s result { result = %s }\n", a, op, a)
			}
		}
	}
	body += "return result"
	n := s.helper(name+typ+strconv.Itoa(len(args)), strings.Title(name), "func $NAME("+strings.Join(args, ", ")+") "+typ+" {\n"+body+"\n}")
	s.replace(c.Fun, n)
	s.diag(c, "change", "BUILTIN_"+strings.ToUpper(name), "Replaced "+name+" with a typed helper; each argument is evaluated once.")
	return true
}
func (s *state) clear(c *ast.CallExpr) {
	if len(c.Args) != 1 {
		return
	}
	t := s.info.TypeOf(c.Args[0])
	typ, ok := s.typeText(t)
	if !ok {
		s.diag(c, "error", "CLEAR_TYPE", "Cannot safely name clear operand type.")
		return
	}
	var body string
	switch v := t.Underlying().(type) {
	case *types.Map:
		if !reflexive(v.Key()) {
			s.diag(c, "error", "CLEAR_KEY", "Map keys may be non-reflexive (for example NaN); deleting by key would not preserve clear semantics.")
			return
		}
		body = "for k := range value { delete(value, k) }"
	case *types.Slice:
		e, ok := s.typeText(v.Elem())
		if !ok {
			s.diag(c, "error", "CLEAR_TYPE", "Unsupported slice element type.")
			return
		}
		body = "var zero " + e + "\nfor i := range value { value[i] = zero }"
	default:
		s.diag(c, "error", "CLEAR_TYPE", "Expected a map or slice.")
		return
	}
	n := s.helper("clear:"+typ, "Clear", "func $NAME(value "+typ+") {\n"+body+"\n}")
	s.replace(c.Fun, n)
	s.diag(c, "change", "BUILTIN_CLEAR", "Replaced clear with a typed loop; operand evaluated once.")
}
func (s *state) library(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) {
	if s.iteratorAPI(c, fn, p) || s.libraryV07(c, fn, p) || s.libraryV06(c, fn, p) {
		return
	}
	name := p.Imported().Path() + "." + fn.Sel.Name
	if len(c.Args) == 0 {
		return
	}
	t := s.info.TypeOf(c.Args[0])
	if sig, ok := s.info.TypeOf(c.Fun).(*types.Signature); ok && sig.Params().Len() > 0 {
		t = sig.Params().At(0).Type()
	}
	typ, ok := s.typeText(t)
	if !ok {
		s.diag(c, "error", "LIBRARY_TYPE", name+": unsupported concrete type.")
		return
	}
	params := "a " + typ
	result := ""
	body := ""
	isSlice := false
	var elem string
	if v, ok := t.Underlying().(*types.Slice); ok {
		isSlice = true
		elem, _ = s.typeText(v.Elem())
	}
	if isSlice && elem != "" {
		switch name {
		case "slices.Clone":
			result = typ
			body = "return append(a[:0:0], a...)"
		case "slices.Reverse":
			body = "for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 { a[i], a[j] = a[j], a[i] }"
		case "slices.Contains", "slices.Index":
			params += ", value " + elem
			result = "bool"
			yes, no := "true", "false"
			if name == "slices.Index" {
				result = "int"
				yes, no = "i", "-1"
				body = "for i, v := range a { if v == value { return " + yes + " } }\nreturn " + no
			} else {
				body = "for _, v := range a { if v == value { return true } }\nreturn false"
			}
		case "slices.Sort", "slices.IsSorted", "slices.Min", "slices.Max":
			v := t.Underlying().(*types.Slice)
			b, ordered := v.Elem().Underlying().(*types.Basic)
			if !ordered || b.Info()&(types.IsInteger|types.IsString) == 0 {
				s.diag(c, "error", "ORDERED_TYPE", "Only integer and string ordered slice operations are supported.")
				return
			}
			if name == "slices.Sort" {
				body = "sift := func(root, end int) { for root < end/2 { child := 2*root+1; if child+1 < end && a[child] < a[child+1] { child++ }; if a[root] >= a[child] { return }; a[root], a[child] = a[child], a[root]; root = child } }\nfor i:=len(a)/2; i>0; i-- { sift(i-1,len(a)) }\nfor end:=len(a); end>1; end-- { a[0],a[end-1]=a[end-1],a[0]; sift(0,end-1) }"
			} else if name == "slices.IsSorted" {
				result = "bool"
				body = "for i := 1; i < len(a); i++ { if a[i] < a[i-1] { return false } }\nreturn true"
			} else {
				result = elem
				op := "<"
				if name == "slices.Max" {
					op = ">"
				}
				body = "if len(a) == 0 { panic(\"empty slice\") }\nresult := a[0]\nfor _, v := range a[1:] { if v " + op + " result { result = v } }\nreturn result"
			}
		case "slices.Delete":
			if len(c.Args) != 3 {
				return
			}
			params += ", i, j int"
			result = typ
			body = "_ = a[i:j:len(a)]\noldLen := len(a)\nout := append(a[:i], a[j:]...)\nvar zero " + elem + "\nfor k := len(out); k < oldLen; k++ { a[k] = zero }\nreturn out"
		case "slices.Compact":
			result = typ
			body = "if len(a) < 2 { return a }\nwrite := 1\nfor i := 1; i < len(a); i++ { if a[i] != a[write-1] { a[write] = a[i]; write++ } }\nvar zero " + elem + "\nfor i := write; i < len(a); i++ { a[i] = zero }\nreturn a[:write]"
		case "slices.Equal":
			params += ", b " + typ
			result = "bool"
			body = "if len(a) != len(b) { return false }\nfor i := range a { if a[i] != b[i] { return false } }\nreturn true"
		}
	}
	if m, ok := t.Underlying().(*types.Map); ok {
		_, ok1 := s.typeText(m.Key())
		_, ok2 := s.typeText(m.Elem())
		if ok1 && ok2 {
			switch name {
			case "maps.Clone":
				result = typ
				body = "if a == nil { return nil }\nout := make(" + typ + ", len(a))\nfor k, v := range a { out[k] = v }\nreturn out"
			case "maps.Copy":
				params += ", b " + typ
				body = "for k, v := range b { a[k] = v }"
			case "maps.Equal":
				params += ", b " + typ
				result = "bool"
				body = "if len(a) != len(b) { return false }\nfor k, v := range a { other, ok := b[k]; if !ok || v != other { return false } }\nreturn true"
			}
		}
	}
	if body == "" {
		s.diag(c, "error", "GENERIC_LIBRARY", name+" has no supported automatic rewrite.")
		return
	}
	// Some stdlib functions accept different named container types. Preserve only identical signatures.
	if len(c.Args) == 2 && (name == "maps.Copy" || name == "maps.Equal" || name == "slices.Equal") && (s.info.TypeOf(c.Args[1]) == nil || !types.AssignableTo(s.info.TypeOf(c.Args[1]), t)) {
		s.diag(c, "error", "LIBRARY_TYPE", "Mixed named containers require manual adaptation.")
		return
	}
	if len(c.Args) == 2 && (name == "slices.Contains" || name == "slices.Index") {
		if s.info.TypeOf(c.Args[1]) == nil {
			s.diag(c, "error", "LIBRARY_TYPE", "Unresolved argument type.")
			return
		}
		v := t.Underlying().(*types.Slice)
		if !types.AssignableTo(s.info.TypeOf(c.Args[1]), v.Elem()) {
			s.diag(c, "error", "LIBRARY_TYPE", "Element type is incompatible.")
			return
		}
	}
	n := s.helper(name+":"+typ, strings.ReplaceAll(strings.Title(name), ".", ""), "func $NAME("+params+") "+result+" {\n"+body+"\n}")
	s.replace(c.Fun, n)
	s.removed[p]++
	s.diag(c, "change", "STDLIB_"+strings.ToUpper(strings.ReplaceAll(name, ".", "_")), "Replaced "+name+" with a specialized non-generic helper.")
}

var supported = map[string]bool{"bufio": true, "encoding": true, "encoding/base32": true, "bytes": true, "strings": true, "strconv": true, "fmt": true, "math": true, "math/bits": true, "math/rand": true, "sort": true, "unicode": true, "unicode/utf8": true, "unicode/utf16": true, "errors": true, "io": true, "encoding/csv": true, "hash/adler32": true, "path": true, "net/url": true, "regexp": true, "regexp/syntax": true, "encoding/hex": true, "encoding/base64": true, "encoding/binary": true, "hash": true, "crypto/sha256": true, "time": true, "testing": true, "html": true}

func (s *state) run(f *ast.File) {
	s.astFile = f
	s.discarded = map[*ast.CallExpr]bool{}
	s.arrayCopies = map[*ast.CallExpr]*ast.StarExpr{}
	s.arrayNoEval = map[*ast.CallExpr]bool{}
	recordCopy := func(xs []ast.Expr) {
		for _, x := range xs {
			if st, ok := ast.Unparen(x).(*ast.StarExpr); ok {
				if c, yes := ast.Unparen(st.X).(*ast.CallExpr); yes {
					s.arrayCopies[c] = st
				}
			}
		}
	}
	markNoEval := func(x ast.Expr) {
		ast.Inspect(x, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				s.arrayNoEval[c] = true
			}
			return true
		})
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if d, ok := n.(*ast.DeferStmt); ok {
			s.discarded[d.Call] = true
		}
		switch x := n.(type) {
		case *ast.ReturnStmt:
			recordCopy(x.Results)
		case *ast.AssignStmt:
			recordCopy(x.Rhs)
		case *ast.ValueSpec:
			recordCopy(x.Values)
		case *ast.CallExpr:
			if s.info.Types[x].Value != nil {
				if id, ok := x.Fun.(*ast.Ident); ok {
					if b, yes := s.info.Uses[id].(*types.Builtin); yes && (b.Name() == "len" || b.Name() == "cap") {
						for _, a := range x.Args {
							markNoEval(a)
						}
					}
				}
			}
		case *ast.RangeStmt:
			if x.Value == nil {
				if t := s.info.TypeOf(x.X); t != nil {
					if _, ok := t.Underlying().(*types.Array); ok {
						markNoEval(x.X)
					}
				}
			}
		}
		if x, ok := n.(*ast.ExprStmt); ok {
			if c, ok := x.X.(*ast.CallExpr); ok {
				s.discarded[c] = true
			}
		}
		if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
			if id, ok := a.Lhs[0].(*ast.Ident); ok && id.Name == "_" {
				if c, ok := a.Rhs[0].(*ast.CallExpr); ok {
					s.discarded[c] = true
				}
			}
		}
		return true
	})
	for _, c := range f.Comments {
		for _, v := range c.List {
			if (strings.HasPrefix(v.Text, "//go:build") || strings.HasPrefix(v.Text, "// +build")) && v.Pos() < f.Package {
				s.replace(v, "")
				s.diag(v, "warning", "BUILD_SELECTED", "Build constraint evaluated for linux/amd64 purego; review platform assumptions.")
			} else if strings.HasPrefix(v.Text, "//go:") || strings.HasPrefix(v.Text, "// +build") {
				s.diag(v, "error", "GO_DIRECTIVE", "Go compiler directive needs manual adaptation.")
			}
		}
	}
	if f.Name.Name == "main" {
		s.diag(f.Name, "warning", "MAIN_PACKAGE", "A Go executable is not automatically a deployable Gno pure package; adapt entry points.")
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CallExpr:
			return s.call(v)
		case *ast.FuncDecl:
			if v.Body == nil {
				s.diag(v, "error", "MISSING_BODY", "Bodyless declaration requires an assembly/native implementation; provide a pure-Go alternative.")
			}
		case *ast.FuncType:
			if v.TypeParams != nil && len(v.TypeParams.List) > 0 {
				s.diag(v, "error", "GENERICS", "Generic declaration is outside the safe closed-world specialization profile.")
			}
		case *ast.TypeSpec:
			if v.TypeParams != nil && len(v.TypeParams.List) > 0 {
				s.diag(v, "error", "GENERICS", "Generic types require concrete specialization.")
			}
		case *ast.InterfaceType:
			if v.Methods != nil {
				for _, field := range v.Methods.List {
					if len(field.Names) == 0 {
						ast.Inspect(field.Type, func(n ast.Node) bool {
							switch x := n.(type) {
							case *ast.UnaryExpr:
								if x.Op == token.TILDE {
									s.diag(x, "error", "GENERIC_TYPESET", "Interface type terms are unsupported.")
								}
							case *ast.BinaryExpr:
								if x.Op == token.OR {
									s.diag(x, "error", "GENERIC_TYPESET", "Interface type unions are unsupported.")
								}
							}
							return true
						})
					}
				}
			}
		case *ast.BinaryExpr:
			s.explicitShift(v)
		case *ast.SelectorExpr:
			if id, ok := v.X.(*ast.Ident); ok {
				if pn, ok := s.info.Uses[id].(*types.PkgName); ok && (s.textCompat(v, pn) || s.ioutilCompat(v, pn) || s.jsonNamedSelector(v, pn)) {
					return false
				}
			}
			if id, ok := v.X.(*ast.Ident); ok {
				if pn, ok := s.info.Uses[id].(*types.PkgName); ok && pn.Imported().Path() == "testing" && v.Sel.Name == "TB" {
					converted := false
					for _, e := range s.edits {
						if e.start == s.file.Offset(v.Pos()) && e.end == s.file.Offset(v.End()) {
							converted = true
						}
					}
					if !converted {
						s.diag(v, "error", "TESTING_TB_UNSUPPORTED", "testing.TB is not available in Gno; unsupported method set or use requires manual adaptation.")
					}
				}
			}
			if id, ok := v.X.(*ast.Ident); ok {
				if pn, ok := s.info.Uses[id].(*types.PkgName); ok && unsupportedAPI(pn.Imported().Path(), v.Sel.Name) {
					if pn.Imported().Path() == "encoding/binary" || pn.Imported().Path() == "errors" {
						for _, e := range s.edits {
							if e.start == s.file.Offset(v.Pos()) && e.end == s.file.Offset(v.End()) {
								return false
							}
						}
						s.diag(v, "error", "STDLIB_API", pn.Imported().Path()+"."+v.Sel.Name+" requires a supported statically known type.")
					} else if pn.Imported().Path() == "sort" {
						for _, e := range s.edits {
							if e.start == s.file.Offset(v.Pos()) && e.end == s.file.Offset(v.End()) {
								return false
							}
						}
						s.diag(v, "error", "SORT_REVIEW", "Gno does not implement sort callback helpers; use sort.Interface.")
					} else {
						s.diag(v, "error", "STDLIB_API", pn.Imported().Path()+"."+v.Sel.Name+" is not implemented in the documented Gno API.")
					}
				}
			}
		case *ast.IndexListExpr:
			for _, e := range s.edits {
				if e.start == s.file.Offset(v.Pos()) && e.end == s.file.Offset(v.End()) {
					return false
				}
			}
			s.diag(v, "error", "GENERIC_INSTANTIATION", "Explicit generic type arguments require migration.")
		case *ast.Ident:
			if obj := s.info.Defs[v]; obj != nil && v.Name != "_" && v.Name != "init" && v.Name != "main" && (types.Universe.Lookup(v.Name) != nil || v.Name == "cur" || v.Name == "realm" || v.Name == "address" || v.Name == "cross" || v.Name == "revive") {
				// min/max/clear are not Gno builtins but reserved names in Go2Gno's migration profile.
				s.diag(v, "warning", "RESERVED_NAME", "Review reserved Gno identifier: "+v.Name)
			}
			if obj := s.info.Uses[v]; obj == types.Universe.Lookup("complex64") || obj == types.Universe.Lookup("complex128") || obj == types.Universe.Lookup("uintptr") {
				s.diag(v, "error", "UNSUPPORTED_TYPE", "Gno does not support "+v.Name+".")
			}
			if _, ok := s.info.Instances[v]; ok { // library calls are diagnosed separately; generic declarations remain visible.
				if obj := s.info.Uses[v]; obj != nil && obj.Pkg() != nil && obj.Pkg().Path() != "maps" && obj.Pkg().Path() != "slices" && obj.Pkg().Path() != "cmp" {
					s.diag(v, "error", "GENERIC_INSTANCE", "Generic instantiation needs manual specialization.")
				}
			}
		case *ast.GoStmt:
			s.diag(v, "error", "GOROUTINE", "Gno execution is synchronous; redesign goroutines explicitly.")
		case *ast.ChanType, *ast.SendStmt, *ast.SelectStmt:
			s.diag(v, "error", "CHANNEL", "Channels and select are unsupported in Gno.")
		case *ast.UnaryExpr:
			if v.Op == token.ARROW {
				s.diag(v, "error", "CHANNEL", "Channel receive is unsupported.")
			}
		case *ast.RangeStmt:
			if t := s.info.TypeOf(v.X); t != nil {
				switch u := t.Underlying().(type) {
				case *types.Basic:
					if u.Info()&types.IsInteger != 0 {
						if !s.rangeInt(v, t) {
							s.diag(v, "error", "RANGE_INT", "Cannot safely migrate this integer range.")
						}
						break
					}
					s.loopCapture(v.Body, []ast.Expr{v.Key, v.Value})
				case *types.Signature:
					if !s.rangeIterator(v, u) {
						s.diag(v, "error", "RANGE_FUNC", "Iterator range has unsupported types or nonlocal control flow; migrate manually.")
					}
				case *types.Map:
					s.diag(v, "warning", "MAP_ORDER", "Review map iteration order when behavior depends on it.")
					s.loopCapture(v.Body, []ast.Expr{v.Key, v.Value})
				default:
					s.loopCapture(v.Body, []ast.Expr{v.Key, v.Value})
				}
			}
		case *ast.ForStmt:
			if a, ok := v.Init.(*ast.AssignStmt); ok && a.Tok == token.DEFINE {
				s.loopCapture(v.Body, a.Lhs)
			}
		case *ast.BasicLit:
			if v.Kind == token.IMAG {
				s.diag(v, "error", "COMPLEX", "Complex numbers are unsupported.")
			}
		}
		return true
	})
	for _, imp := range f.Imports {
		ip, _ := strconv.Unquote(imp.Path.Value)
		if imp.Name != nil && imp.Name.Name == "." {
			s.diag(imp, "error", "DOT_IMPORT", "Gno does not support dot imports; qualify imported identifiers.")
		}
		if ip == "maps" || ip == "slices" || ip == "sync" || ip == "cmp" {
			continue
		}
		if dest, exists := s.localImports[ip]; exists {
			s.replace(imp.Path, strconv.Quote(dest))
			if imp.Name == nil {
				if pn, ok := s.info.Implicits[imp].(*types.PkgName); ok && pn.Name() != path.Base(dest) {
					s.edits = append(s.edits, edit{s.file.Offset(imp.Path.Pos()), s.file.Offset(imp.Path.Pos()), pn.Name() + " "})
				}
			}
			s.diag(imp, "change", "LOCAL_IMPORT", "Rewrote bundled package import to "+dest)
			if s.originalModule == "" || (ip != s.originalModule && !strings.HasPrefix(ip, s.originalModule+"/")) {
				s.diag(imp, "warning", "BUNDLED_DEPENDENCY", "Resolved from supplied nested module sources; verify the dependency version before deployment.")
			}
			continue
		}
		if (ip == "encoding/json" || ip == "fmt" || ip == "io/ioutil" || ip == "reflect" || ip == "encoding/xml") && s.fullyReplaced(f, ip) {
			continue
		}
		if !supported[ip] {
			s.diag(imp, "error", "IMPORT_REVIEW", "Import "+ip+" is not in the supported migration profile; replace or verify manually.")
		} else if ip == "fmt" && !strings.HasSuffix(s.file.Name(), "_test.go") {
			s.diag(imp, "error", "STDLIB_API", "fmt is test-only in the documented Gno profile; migrate production formatting to ufmt or strings.")
		} else if ip == "fmt" || ip == "sort" || ip == "testing" || ip == "math/rand" || ip == "encoding/binary" || ip == "crypto/sha256" {
			s.diag(imp, "warning", "STDLIB_REVIEW", "Check Gno-specific API behavior for "+ip+" during validation.")
		}
	}
}
func (s *state) output(f *ast.File) string {
	// Add generated imports with collision-free aliases.
	if len(s.generatedImports) > 0 {
		keys := make([]string, 0, len(s.generatedImports))
		for p := range s.generatedImports {
			keys = append(keys, p)
		}
		sort.Strings(keys)
		var lines []string
		for _, p := range keys {
			lines = append(lines, "import "+s.generatedImports[p]+" "+strconv.Quote(p))
		}
		pos := s.file.Offset(f.Name.End())
		j := pos
		for j < len(s.src) && (s.src[j] == ' ' || s.src[j] == '\t') {
			j++
		}
		if j < len(s.src) && s.src[j] == ';' {
			pos = j + 1
		}
		s.edits = append(s.edits, edit{pos, pos, "\n" + strings.Join(lines, "\n") + "\n"})
	}
	// Remove slices/maps imports only when every referenced qualifier was converted.
	removePaths := map[string]bool{}
	for _, imp := range f.Imports {
		ip, _ := strconv.Unquote(imp.Path.Value)
		if ip == "encoding/json" || ip == "fmt" || ip == "reflect" || ip == "encoding/xml" || ip == "sort" || ip == "encoding/binary" || ip == "errors" || ip == "strings" || ip == "bytes" || ip == "io/ioutil" {
			if s.fullyReplaced(f, ip) {
				removePaths[ip] = true
			}
			continue
		}
		if ip != "slices" && ip != "maps" && ip != "sync" && ip != "cmp" {
			continue
		}
		var pn *types.PkgName
		for id, obj := range s.info.Uses {
			if p, ok := obj.(*types.PkgName); ok && p.Imported().Path() == ip && id.Pos() >= f.Pos() && id.Pos() < f.End() {
				pn = p
				break
			}
		}
		if pn == nil {
			rule := "GENERIC_IMPORT"
			if ip == "sync" {
				rule = "IMPORT_REVIEW"
			}
			s.diag(imp, "error", rule, "Unresolved library "+ip)
			continue
		}
		count := 0
		for id, obj := range s.info.Uses {
			if obj == pn && id.Pos() >= f.Pos() && id.Pos() < f.End() {
				count++
			}
		}
		if count > 0 && s.removed[pn] == count {
			removePaths[ip] = true
		} else {
			rule := "GENERIC_IMPORT"
			if ip == "sync" {
				rule = "IMPORT_REVIEW"
			}
			s.diag(imp, "error", rule, "Some references to "+ip+" were not converted.")
		}
	}
	// Delete entire import declaration if all specs are removed; otherwise delete selected specs.
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		all := true
		for _, sp := range gd.Specs {
			ip, _ := strconv.Unquote(sp.(*ast.ImportSpec).Path.Value)
			if !removePaths[ip] {
				all = false
			}
		}
		if all {
			end := s.file.Offset(gd.End())
			j := end
			for j < len(s.src) && (s.src[j] == ' ' || s.src[j] == '\t') {
				j++
			}
			if j < len(s.src) && s.src[j] == ';' {
				end = j + 1
			}
			s.edits = append(s.edits, edit{s.file.Offset(gd.Pos()), end, ""})
		} else {
			var deletions []edit
			for _, sp := range gd.Specs {
				ip, _ := strconv.Unquote(sp.(*ast.ImportSpec).Path.Value)
				if removePaths[ip] {
					start, end := s.file.Offset(sp.Pos()), s.file.Offset(sp.End())
					// Explicit semicolons are legal in grouped imports; remove an adjacent separator.
					j := end
					for j < len(s.src) && (s.src[j] == ' ' || s.src[j] == '\t') {
						j++
					}
					if j < len(s.src) && s.src[j] == ';' {
						end = j + 1
					} else {
						j = start - 1
						for j >= 0 && (s.src[j] == ' ' || s.src[j] == '\t') {
							j--
						}
						if j >= 0 && s.src[j] == ';' {
							start = j
						}
					}
					deletions = append(deletions, edit{start, end, ""})
				}
			}
			// Adjacent removed specs can share an explicit semicolon. Merge
			// ranges before applying edits or one deletion is silently skipped.
			sort.Slice(deletions, func(i, j int) bool { return deletions[i].start < deletions[j].start })
			var merged []edit
			for _, e := range deletions {
				if n := len(merged); n > 0 && e.start <= merged[n-1].end {
					if e.end > merged[n-1].end {
						merged[n-1].end = e.end
					}
				} else {
					merged = append(merged, e)
				}
			}
			s.edits = append(s.edits, merged...)
		}
	}
	sort.SliceStable(s.edits, func(i, j int) bool {
		if s.edits[i].start == s.edits[j].start {
			return s.edits[i].end > s.edits[j].end
		}
		return s.edits[i].start > s.edits[j].start
	})
	out := s.src
	limit := len(out)
	for _, e := range s.edits {
		if e.start < 0 || e.end > limit || e.start > e.end {
			continue
		}
		out = out[:e.start] + e.text + out[e.end:]
		limit = e.start
	}
	names := []string{}
	for n := range s.helpers {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) > 0 {
		out += "\n\n// Compatibility helpers generated by Go2Gno.\n"
		for _, n := range names {
			out += s.helpers[n] + "\n\n"
		}
	}
	formatted, err := format.Source([]byte(out))
	if err != nil {
		s.diag(f, "error", "FORMAT", err.Error())
		return out
	}
	return string(formatted)
}

func reflexive(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return u.Info()&(types.IsBoolean|types.IsInteger|types.IsString) != 0
	case *types.Pointer:
		return true
	case *types.Array:
		return reflexive(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !reflexive(u.Field(i).Type()) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func (s *state) fullyReplaced(f *ast.File, ip string) bool {
	var p *types.PkgName
	count := 0
	for id, obj := range s.info.Uses {
		if id.Pos() < f.Pos() || id.Pos() >= f.End() {
			continue
		}
		if pn, ok := obj.(*types.PkgName); ok && pn.Imported().Path() == ip {
			p = pn
			count++
		}
	}
	return p != nil && count > 0 && s.removed[p] == count
}
