package converter

import (
	"context"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"path"
	"sort"
	"strings"
)

// The current converter emits a Go-compatible subset. Check its actual output
// independently, not only the input AST used by the transformations. This is
// deliberately not a replacement for official GnoVM validation.
func postcheck(ctx context.Context, r *Result, targets map[string]string) {
	blocked := r.Errors != 0
	fs := token.NewFileSet()
	checkResult := Result{}
	p := project{fs: fs, groups: map[string]*group{}, std: importer.Default(), r: &checkResult}
	for _, file := range r.Files {
		if ctx.Err() != nil {
			return
		}
		if !strings.HasSuffix(file.Name, ".gno") || strings.HasPrefix(file.Name, "_go2gno/") {
			continue
		}
		name := strings.TrimSuffix(file.Name, ".gno") + ".go"
		f, e := parser.ParseFile(fs, name, file.Content, parser.AllErrors)
		if e != nil {
			r.note(name, "error", "OUTPUT_GO_SYNTAX", e.Error())
			continue
		}
		dir := path.Dir(name)
		ip := targets[dir]
		if ip == "" {
			continue
		}
		if strings.HasSuffix(f.Name.Name, "_test") {
			ip += "_test"
		}
		g := p.groups[ip]
		if g == nil {
			g = &group{dir: dir, name: f.Name.Name, importPath: ip, testFiles: map[*ast.File]bool{}}
			p.groups[ip] = g
		}
		g.files = append(g.files, f)
		g.testFiles[f] = strings.HasSuffix(name, "_test.go")
	}
	keys := make([]string, 0, len(p.groups))
	for k := range p.groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if ctx.Err() != nil {
			return
		}
		p.check(p.groups[k])
	}
	// A package must build without its test files as well. A specialization
	// must not accidentally reference a type that exists only in a test.
	if checkResult.Errors == 0 {
		prod := project{fs: fs, groups: map[string]*group{}, std: p.std, r: &checkResult}
		for _, k := range keys {
			g := p.groups[k]
			if strings.HasSuffix(g.name, "_test") {
				continue
			}
			pg := &group{dir: g.dir, name: g.name, importPath: g.importPath, testFiles: map[*ast.File]bool{}}
			for _, f := range g.files {
				if !g.testFiles[f] {
					pg.files = append(pg.files, f)
				}
			}
			if len(pg.files) > 0 {
				prod.groups[k] = pg
			}
		}
		for _, k := range keys {
			if ctx.Err() != nil {
				return
			}
			if g := prod.groups[k]; g != nil {
				prod.check(g)
			}
		}
	}
	count := 0
	for _, d := range checkResult.Diagnostics {
		if d.Severity == "error" {
			if blocked && count >= 30 {
				continue
			}
			count++
			sev, rule := "error", "OUTPUT_"+d.Rule
			if blocked {
				sev, rule = "warning", "OUTPUT_DRAFT_"+d.Rule
			}
			r.add(token.Position{Filename: d.File, Line: d.Line, Column: d.Column}, sev, rule, "Generated output (Go subset): "+d.Message)
		}
	}
	if blocked && checkResult.Errors > count {
		r.note("go.mod", "warning", "OUTPUT_CHECK_LIMIT", "Additional generated-code type diagnostics suppressed after 30 errors in an already blocked migration.")
	}
}
