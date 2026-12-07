package converter

import (
	"go/parser"
	"go/token"
	"go2gno/internal/compatstdlib"
	"path"
	"sort"
	"strconv"
	"strings"
)

// Port imports only from the fixed embedded catalogue, never from user code or
// the network. All active references to an import are redirected together.
func prepareStdlib(req Request, fs *token.FileSet, groups map[string]*group, sources map[string]string) (Request, map[string]string) {
	edits := map[string][]edit{}
	// Local seeded RNG preserves the Go sequence. Never rewrite any use of
	// package-global randomness or an unresolved rand reference.
	randSafe := true
	templateSafe := templateProfile(groups)
	sha256Needed := false
	for _, g := range groups {
		for _, f := range g.files {
			for _, imp := range f.Imports {
				ip, _ := strconv.Unquote(imp.Path.Value)
				if ip == "math/rand" && (g.pkg == nil || len(g.typeErr) > 0 || imp.Name != nil && (imp.Name.Name == "." || imp.Name.Name == "_")) {
					randSafe = false
				}
			}
		}
		if g.info == nil {
			continue
		}
		for _, obj := range g.info.Uses {
			if obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "crypto/sha256" && obj.Parent() == obj.Pkg().Scope() && unsupportedAPI("crypto/sha256", obj.Name()) {
				sha256Needed = true
			}
			if obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "math/rand" && obj.Parent() == obj.Pkg().Scope() {
				switch obj.Name() {
				case "New", "NewSource", "Rand", "Source", "Source64":
				default:
					randSafe = false
				}
			}
		}
	}
	// Resolve original offsets separately: function exclusions can change the
	// active source before its imports are analyzed.
	rewrites := map[string]map[string]string{}
	ports := map[string][]File{}
	var addPort func(string) (string, bool)
	addPort = func(ip string) (string, bool) {
		name, src, license, ok := compatstdlib.Source(ip)
		if !ok {
			return "", false
		}
		mod := "go2gno.invalid/stdlib/" + name
		if ports[name] != nil {
			return mod, true
		}
		dir := "deps/go2gno_std/" + name
		for n, old := range sources {
			if path.Dir(n) == dir || strings.HasPrefix(n, dir+"/") || (path.Base(n) == "go.mod" && moduleIdentity(old) == mod) {
				return "", false
			}
		}
		if ip == "compress/gzip" {
			for _, dep := range []string{"compress/flate", "hash/crc32"} {
				target, yes := addPort(dep)
				if !yes {
					return "", false
				}
				src = strings.ReplaceAll(src, strconv.Quote(dep), strconv.Quote(target))
			}
		}
		ports[name] = []File{{dir + "/go.mod", "module " + mod + "\n"}, {dir + "/" + name + ".go", src}, {dir + "/LICENSE", license}}
		return mod, true
	}

	for _, g := range groups {
		for _, f := range g.files {
			for _, imp := range f.Imports {
				ip, _ := strconv.Unquote(imp.Path.Value)
				if (ip == "math/rand" && !randSafe) || (ip == "crypto/sha256" && !sha256Needed) || (ip == "text/template" && !templateSafe) {
					continue
				}
				if _, _, _, ok := compatstdlib.Source(ip); !ok {
					continue
				}
				if imp.Name != nil && imp.Name.Name == "." {
					return req, nil
				}
				mod, ok := addPort(ip)
				if !ok {
					return req, nil
				}
				tf := fs.File(imp.Pos())
				if tf == nil {
					continue
				}
				if rewrites[tf.Name()] == nil {
					rewrites[tf.Name()] = map[string]string{}
				}
				rewrites[tf.Name()][ip] = mod
			}
		}
	}
	for _, f := range req.Files {
		if len(rewrites[f.Name]) == 0 {
			continue
		}
		set := token.NewFileSet()
		parsed, e := parser.ParseFile(set, f.Name, f.Content, parser.ImportsOnly)
		if e != nil {
			return req, nil
		}
		tf := set.File(parsed.Pos())
		for _, imp := range parsed.Imports {
			ip, _ := strconv.Unquote(imp.Path.Value)
			if mod := rewrites[f.Name][ip]; mod != "" {
				edits[f.Name] = append(edits[f.Name], edit{tf.Offset(imp.Path.Pos()), tf.Offset(imp.Path.End()), strconv.Quote(mod)})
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
			originals[f.Name] = f.Content
			files[i].Content = patched(f.Content, es)
		}
		total += len(files[i].Content)
	}
	for _, p := range ports {
		for _, f := range p {
			files = append(files, f)
			total += len(f.Content)
		}
	}
	if len(files) > MaxFiles || total > MaxBytes {
		return req, nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	req.Files = files
	return req, originals
}
