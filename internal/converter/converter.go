// Package converter performs conservative, type-aware Go to Gno source migration.
package converter

import (
	"context"
	"fmt"
	"go/ast"
	"go/constant"
	"go/format"
	"go/importer"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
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
	Files    []File `json:"files"`
	Module   string `json:"module"`
	Validate bool   `json:"validate"`
}
type Diagnostic struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
}
type Validation struct {
	Status   string `json:"status"`
	Output   string `json:"output"`
	Packages int    `json:"packages"`
}
type Result struct {
	Files       []File       `json:"files"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Changes     int          `json:"changes"`
	Errors      int          `json:"errors"`
	Warnings    int          `json:"warnings"`
	Validation  Validation   `json:"validation"`
	Module      string       `json:"module"`
}

var moduleRE = regexp.MustCompile(`^gno\.land/p/[a-z][a-z0-9_]*(/[a-z][a-z0-9_]*)+$`)

func ValidModule(s string) bool { return len(s) <= 160 && moduleRE.MatchString(s) }
func SafePath(s string) bool {
	return s != "" && len(s) <= 250 && s != "." && s == path.Clean(s) && !strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "../") && s != ".." && !strings.ContainsAny(s, "\\:\x00\r\n\t")
}
func allowedName(s string) bool { return strings.HasSuffix(s, ".go") || path.Base(s) == "go.mod" }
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
	g.info = &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Instances: map[*ast.Ident]types.Instance{}}
	cfg := types.Config{Importer: p, GoVersion: "go1.23", Error: func(e error) {
		if te, ok := e.(types.Error); ok {
			g.typeErr = append(g.typeErr, te)
			p.r.add(p.fs.Position(te.Pos), "error", "GO_TYPE", te.Msg)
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
		return r, fmt.Errorf("module must be a pure package path such as %s", DefaultModule)
	}
	if len(req.Files) == 0 || len(req.Files) > MaxFiles {
		return r, fmt.Errorf("provide 1–%d files", MaxFiles)
	}
	sources := map[string]string{}
	total := 0
	originalModule := ""
	names := []string{}
	for _, f := range req.Files {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if !SafePath(f.Name) || !allowedName(f.Name) {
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
		if f.Name == "go.mod" {
			for _, l := range strings.Split(f.Content, "\n") {
				v := strings.Fields(l)
				if len(v) == 2 && v[0] == "module" {
					originalModule = strings.Trim(v[1], "\"")
				}
			}
		}
	}
	sort.Strings(names)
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
			ip := originalModule
			if ip == "" {
				ip = "migration.local/project"
			}
			if dir != "." {
				ip += "/" + dir
			}
			if strings.HasSuffix(f.Name.Name, "_test") {
				ip += "_test"
			}
			g = &group{dir: dir, name: f.Name.Name, importPath: ip}
			byKey[key] = g
			p.groups[ip] = g
		}
		g.files = append(g.files, f)
		fileGroup[name] = g
	}
	if len(parsed) == 0 && len(r.Files) == 0 {
		return r, fmt.Errorf("no Go source files")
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
		st := state{r: &r, fs: fs, file: tf, src: sources[name], info: g.info, pkg: g.pkg, used: used[g], helpers: map[string]string{}, helperNames: map[string]string{}, removed: map[*types.PkgName]int{}, originalModule: originalModule, dir: g.dir}
		st.run(f)
		out := st.output(f)
		r.Files = append(r.Files, File{strings.TrimSuffix(name, ".go") + ".gno", out})
	}
	for dir := range dirs {
		mod := r.Module
		if dir != "." {
			mod += "/" + dir
		}
		if !ValidModule(mod) {
			r.note(dir, "error", "MODULE_PATH", "Directory name is not a valid Gno package path: "+mod)
			continue
		}
		r.Files = append(r.Files, File{path.Join(dir, "gnomod.toml"), fmt.Sprintf("module = %q\ngno = \"0.9\"\n", mod)})
	}
	if len(dirs) > 1 {
		r.Files = append(r.Files, File{"gnowork.toml", ""})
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
	return r, nil
}

type edit struct {
	start, end int
	text       string
}
type state struct {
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
		o := v.Obj()
		if o.Pkg() != s.pkg || s.pkg == nil || o.Parent() != s.pkg.Scope() || v.TypeArgs().Len() != 0 {
			return "", false
		}
		return o.Name(), true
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
		if p.Imported().Path() == "slices" || p.Imported().Path() == "maps" {
			s.library(c, fn, p)
		} else if p.Imported().Path() == "sort" && (fn.Sel.Name == "Slice" || fn.Sel.Name == "SliceStable" || fn.Sel.Name == "SliceIsSorted") {
			s.diag(c, "warning", "SORT_REVIEW", "Review sort callback compatibility; use sort.Interface if unavailable.")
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
	if !ok || b.Info()&(types.IsInteger|types.IsString) == 0 {
		s.diag(c, "error", "MINMAX_TYPE", "Only integer and string min/max can be safely converted. Floating-point NaN and signed zero require special handling.")
		return true
	}
	if tv.Value != nil {
		v := tv.Value.ExactString()
		if tv.Value.Kind() == constant.String {
			v = strconv.Quote(constant.StringVal(tv.Value))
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
	for i := range c.Args {
		a := fmt.Sprintf("a%d", i)
		args = append(args, a+" "+typ)
		if i > 0 {
			body += fmt.Sprintf("if %s %s result { result = %s }\n", a, op, a)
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
	name := p.Imported().Path() + "." + fn.Sel.Name
	if len(c.Args) == 0 {
		return
	}
	t := s.info.TypeOf(c.Args[0])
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
		case "slices.IsSorted", "slices.Min", "slices.Max":
			v := t.Underlying().(*types.Slice)
			b, ordered := v.Elem().Underlying().(*types.Basic)
			if !ordered || b.Info()&(types.IsInteger|types.IsString) == 0 {
				s.diag(c, "error", "ORDERED_TYPE", "Only integer and string ordered slice operations are supported.")
				return
			}
			if name == "slices.IsSorted" {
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
	if len(c.Args) == 2 && (name == "maps.Copy" || name == "maps.Equal" || name == "slices.Equal") && (s.info.TypeOf(c.Args[1]) == nil || !types.Identical(t, s.info.TypeOf(c.Args[1]))) {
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

var supported = map[string]bool{"bytes": true, "strings": true, "strconv": true, "fmt": true, "math": true, "math/bits": true, "math/rand": true, "sort": true, "unicode": true, "unicode/utf8": true, "unicode/utf16": true, "errors": true, "io": true, "path": true, "net/url": true, "regexp": true, "regexp/syntax": true, "encoding/hex": true, "encoding/base64": true, "encoding/binary": true, "encoding/json": true, "hash": true, "hash/fnv": true, "crypto/sha256": true, "crypto/sha512": true, "time": true, "testing": true, "html": true}

func (s *state) run(f *ast.File) {
	for _, c := range f.Comments {
		for _, v := range c.List {
			if strings.HasPrefix(v.Text, "//go:build") || strings.HasPrefix(v.Text, "// +build") || strings.HasPrefix(v.Text, "//go:embed") || strings.HasPrefix(v.Text, "//go:linkname") {
				s.diag(v, "error", "GO_DIRECTIVE", "Go compiler/build directives need manual adaptation.")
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
		case *ast.FuncType:
			if v.TypeParams != nil && len(v.TypeParams.List) > 0 {
				s.diag(v, "error", "GENERICS", "Generic declarations require specialization; no automatic rewrite in this release.")
			}
		case *ast.TypeSpec:
			if v.TypeParams != nil && len(v.TypeParams.List) > 0 {
				s.diag(v, "error", "GENERICS", "Generic types require concrete specialization.")
			}
		case *ast.IndexListExpr:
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
				if obj := s.info.Uses[v]; obj != nil && obj.Pkg() != nil && obj.Pkg().Path() != "maps" && obj.Pkg().Path() != "slices" {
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
			ast.Inspect(v.Body, func(x ast.Node) bool {
				if _, ok := x.(*ast.FuncLit); ok {
					s.diag(x, "warning", "LOOP_CAPTURE", "Review Go 1.22 loop-variable capture semantics.")
					return false
				}
				return true
			})
			if t := s.info.TypeOf(v.X); t != nil {
				switch u := t.Underlying().(type) {
				case *types.Basic:
					if u.Info()&types.IsInteger != 0 {
						s.diag(v, "error", "RANGE_INT", "Go 1.22 integer range needs explicit loop migration.")
					}
				case *types.Signature:
					s.diag(v, "error", "RANGE_FUNC", "Go iterator range is unsupported.")
				case *types.Map:
					s.diag(v, "warning", "MAP_ORDER", "Review map iteration order when behavior depends on it.")
				}
			}
		case *ast.ForStmt:
			ast.Inspect(v.Body, func(x ast.Node) bool {
				if _, ok := x.(*ast.FuncLit); ok {
					s.diag(x, "warning", "LOOP_CAPTURE", "Review Go 1.22 loop-variable capture semantics.")
					return false
				}
				return true
			})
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
		if ip == "maps" || ip == "slices" {
			continue
		}
		if s.originalModule != "" && (ip == s.originalModule || strings.HasPrefix(ip, s.originalModule+"/")) {
			dest := s.r.Module + strings.TrimPrefix(ip, s.originalModule)
			s.replace(imp.Path, strconv.Quote(dest))
			if imp.Name == nil { // package name need not match directory; preserve implicit name as explicit alias if necessary
				if base := path.Base(ip); base != path.Base(dest) {
					s.diag(imp, "warning", "IMPORT_ALIAS", "Review package alias after migration.")
				}
			}
			s.diag(imp, "change", "LOCAL_IMPORT", "Rewrote local module import to "+dest)
			continue
		}
		if !supported[ip] {
			s.diag(imp, "error", "IMPORT_REVIEW", "Import "+ip+" is not in the supported migration profile; replace or verify manually.")
		} else if ip == "fmt" || ip == "sort" || ip == "testing" || ip == "encoding/json" || ip == "math/rand" {
			s.diag(imp, "warning", "STDLIB_REVIEW", "Check Gno-specific API behavior for "+ip+" during validation.")
		}
	}
}
func (s *state) output(f *ast.File) string {
	// Remove slices/maps imports only when every referenced qualifier was converted.
	removePaths := map[string]bool{}
	for _, imp := range f.Imports {
		ip, _ := strconv.Unquote(imp.Path.Value)
		if ip != "slices" && ip != "maps" {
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
			s.diag(imp, "error", "GENERIC_IMPORT", "Unresolved generic library "+ip)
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
			s.diag(imp, "error", "GENERIC_IMPORT", "Some references to "+ip+" were not converted.")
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
			s.replace(gd, "")
		} else {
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
					s.edits = append(s.edits, edit{start, end, ""})
				}
			}
		}
	}
	sort.SliceStable(s.edits, func(i, j int) bool { return s.edits[i].start > s.edits[j].start })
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
