package projectio

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"go2gno/internal/converter"
)

const maxDependencyModules = 8
const maxDependencyArchive = 32 << 20
const maxDependencyInflated = 128 << 20
const maxDependencyInflatedTotal = 256 << 20

var modulePart = regexp.MustCompile(`^[A-Za-z0-9._~-]+(?:/[A-Za-z0-9._~-]+)+$`)
var moduleVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(?:-[A-Za-z0-9.-]+)?(?:\+incompatible)?$`)

type Dependency struct {
	Module    string `json:"module"`
	Version   string `json:"version"`
	Sum       string `json:"sum"`
	Directory string `json:"directory"`
}
type DependencyBundle struct {
	Files        []converter.File `json:"files"`
	Packages     []string         `json:"packages"`
	Dependencies []Dependency     `json:"dependencies"`
}
type moduleZipFetcher func(context.Context, string, string) ([]byte, error)

// Only download immutable versions declared by the root module and present in
// its go.sum. This is not a full Go MVS implementation. No git, compiler,
// arbitrary URLs, replace paths, build scripts or dependency tests are executed.
func BundleDependencies(ctx context.Context, files []converter.File, scope []string, skipTests bool) (DependencyBundle, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cl := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != "https" || r.URL.User != nil || (r.URL.Host != "proxy.golang.org" && r.URL.Host != "storage.googleapis.com") {
			return fmt.Errorf("blocked Go proxy redirect")
		}
		return nil
	}}
	return bundleDependencies(ctx, files, scope, skipTests, func(ctx context.Context, m, v string) ([]byte, error) {
		escape := func(s string) string {
			var b strings.Builder
			for _, r := range s {
				if r >= 'A' && r <= 'Z' {
					b.WriteByte('!')
					b.WriteRune(r + 32)
				} else {
					b.WriteRune(r)
				}
			}
			return b.String()
		}
		q, e := http.NewRequestWithContext(ctx, "GET", "https://proxy.golang.org/"+escape(m)+"/@v/"+escape(v)+".zip", nil)
		if e != nil {
			return nil, e
		}
		res, e := cl.Do(q)
		if e != nil {
			return nil, e
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("Go proxy returned %d for %s@%s", res.StatusCode, m, v)
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, maxDependencyArchive+1))
		if len(b) > maxDependencyArchive {
			return nil, fmt.Errorf("dependency ZIP exceeds limit")
		}
		return b, e
	})
}

func parseRequirements(src string) (string, map[string]string, error) {
	mod := ""
	req := map[string]string{}
	in := false
	for _, line := range strings.Split(src, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "//", 2)[0])
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if f[0] == "replace" || f[0] == "exclude" {
			return "", nil, fmt.Errorf("dependency download does not support replace/exclude directives; supply verified local modules instead")
		}
		if f[0] == "module" && len(f) == 2 {
			mod = strings.Trim(f[1], `"`)
			continue
		}
		if f[0] == "require" {
			if len(f) == 2 && f[1] == "(" {
				in = true
				continue
			}
			f = f[1:]
		} else if !in {
			continue
		}
		if len(f) == 1 && f[0] == ")" {
			in = false
			continue
		}
		if len(f) != 2 || !validDepModule(f[0]) || !moduleVersion.MatchString(f[1]) {
			return "", nil, fmt.Errorf("unsupported dependency requirement: %s", line)
		}
		if old := req[f[0]]; old != "" && old != f[1] {
			return "", nil, fmt.Errorf("conflicting module versions for %s", f[0])
		}
		req[f[0]] = f[1]
	}
	if in || mod == "" {
		return "", nil, fmt.Errorf("valid root go.mod required for dependency download")
	}
	return mod, req, nil
}
func validDepModule(m string) bool {
	if len(m) > 200 || !modulePart.MatchString(m) {
		return false
	}
	for _, p := range strings.Split(m, "/") {
		if p == "." || p == ".." || strings.HasPrefix(p, ".") {
			return false
		}
	}
	return true
}

// Hash the complete ZIP using the Go h1 directory-hash convention. Do not
// trust ZIP names or advertised uncompressed lengths without reading them.
func checkedModuleZip(data []byte, m, v, sum string) (map[string]string, error) {
	return checkedModuleZipBudget(data, m, v, sum, new(int64))
}
func checkedModuleZipBudget(data []byte, m, v, sum string, aggregate *int64) (map[string]string, error) {
	return verifyModuleZip(data, m, v, sum, aggregate, true)
}
func verifyModuleZip(data []byte, m, v, sum string, aggregate *int64, retain bool) (map[string]string, error) {
	if len(data) > maxDependencyArchive {
		return nil, fmt.Errorf("dependency ZIP too large")
	}
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return nil, e
	}
	if len(z.File) > 10000 {
		return nil, fmt.Errorf("too many dependency archive entries")
	}
	prefix := m + "@" + v + "/"
	names := map[string]string{}
	contents := map[string]string{}
	total := int64(0)
	retained := int64(0)
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, prefix) || strings.ContainsAny(f.Name, "\r\n\\\x00") {
			return nil, fmt.Errorf("invalid module ZIP entry")
		}
		rel := strings.TrimPrefix(f.Name, prefix)
		if f.FileInfo().IsDir() {
			if rel != "" && !converter.SafePath(strings.TrimSuffix(rel, "/")) {
				return nil, fmt.Errorf("invalid module ZIP directory")
			}
		} else if !converter.SafePath(rel) || !f.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid module ZIP file")
		}
		if _, ok := names[f.Name]; ok {
			return nil, fmt.Errorf("duplicate module ZIP entry")
		}
		limit := min(int64(maxDependencyInflated)-total, int64(maxDependencyInflatedTotal)-*aggregate)
		if limit < 0 || f.UncompressedSize64 > uint64(limit) {
			return nil, fmt.Errorf("dependency decompressed size limit")
		}
		rd, e := f.Open()
		if e != nil {
			return nil, e
		}
		h := sha256.New()
		keep := retain && !f.FileInfo().IsDir() && converter.AllowedName(rel) && !strings.HasSuffix(rel, "_test.go")
		var buf bytes.Buffer
		var w io.Writer = h
		if keep {
			remaining := int64(maxDependencyArchive) - retained
			if f.UncompressedSize64 > uint64(remaining) {
				rd.Close()
				return nil, fmt.Errorf("dependency source cache limit")
			}
			limit = min(limit, remaining)
			w = io.MultiWriter(h, &buf)
		}
		n, e := io.Copy(w, io.LimitReader(rd, limit+1))
		rd.Close()
		if e != nil {
			return nil, e
		}
		if n > limit || uint64(n) != f.UncompressedSize64 {
			return nil, fmt.Errorf("dependency decompressed size limit or inconsistent entry size")
		}
		total += n
		*aggregate += n
		names[f.Name] = fmt.Sprintf("%x", h.Sum(nil))
		if keep {
			contents[rel] = buf.String()
			retained += n
		}
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(h, "%s  %s\n", names[k], k)
	}
	if "h1:"+base64.StdEncoding.EncodeToString(h.Sum(nil)) != sum {
		return nil, fmt.Errorf("go.sum checksum mismatch for %s@%s", m, v)
	}
	return contents, nil
}
func bundleDependencies(ctx context.Context, files []converter.File, scope []string, skipTests bool, fetch moduleZipFetcher) (DependencyBundle, error) {
	b := DependencyBundle{Files: append([]converter.File(nil), files...), Packages: append([]string(nil), scope...)}
	rootMod, rootSum := "", ""
	known := map[string]bool{}
	used := 0
	localMods := map[string]bool{}
	for _, f := range files {
		if !converter.SafePath(f.Name) || !converter.AllowedName(f.Name) || known[f.Name] {
			return b, fmt.Errorf("invalid input file %s", f.Name)
		}
		known[f.Name] = true
		used += len(f.Content)
		if f.Name == "go.mod" {
			rootMod = f.Content
		}
		if f.Name == "go.sum" {
			rootSum = f.Content
		}
		if path.Base(f.Name) == "go.mod" && f.Name != "go.mod" {
			for _, line := range strings.Split(f.Content, "\n") {
				p := strings.Fields(line)
				if len(p) == 2 && p[0] == "module" {
					localMods[strings.Trim(p[1], `"`)] = true
				}
			}
		}
	}
	if len(files) > converter.MaxFiles || used > converter.MaxBytes {
		return b, fmt.Errorf("input exceeds project limits")
	}
	if rootMod == "" {
		return b, fmt.Errorf("go.mod required for dependency download")
	}
	root, req, e := parseRequirements(rootMod)
	if e != nil {
		return b, e
	}
	localMods[root] = true
	sums := map[string]string{}
	for _, line := range strings.Split(rootSum, "\n") {
		p := strings.Fields(line)
		if len(p) == 3 && strings.HasPrefix(p[2], "h1:") && !strings.HasSuffix(p[1], "/go.mod") {
			sums[p[0]+"@"+p[1]] = p[2]
		}
	}
	add := func(n, s string) error {
		if known[n] {
			return fmt.Errorf("dependency file collision: %s", n)
		}
		if !converter.SafePath(n) || len(b.Files) >= converter.MaxFiles || len(s) > converter.MaxBytes-used {
			return fmt.Errorf("bundled dependencies exceed project limits (500 files / 10 MiB)")
		}
		known[n] = true
		used += len(s)
		b.Files = append(b.Files, converter.File{Name: n, Content: s})
		return nil
	}
	expanded, e := converter.ResolvePackageScope(files, scope, skipTests)
	if e != nil {
		return b, e
	}
	scope = expanded
	b.Packages = append([]string(nil), scope...)
	selected := map[string]bool{}
	for _, d := range scope {
		selected[d] = true
	}
	var imports []string
	scan := func(n, s string) error {
		f, e := parser.ParseFile(token.NewFileSet(), n, s, parser.ImportsOnly)
		if e != nil {
			return e
		}
		for _, i := range f.Imports {
			p, e := strconv.Unquote(i.Path.Value)
			if e != nil {
				return e
			}
			if strings.Contains(strings.Split(p, "/")[0], ".") {
				imports = append(imports, p)
			}
		}
		return nil
	}
	for _, f := range files {
		if !strings.HasSuffix(f.Name, ".go") || (skipTests && strings.HasSuffix(f.Name, "_test.go")) || (len(selected) > 0 && !selected[path.Dir(f.Name)]) {
			continue
		}
		if e = scan(f.Name, f.Content); e != nil {
			return b, e
		}
	}
	fetched := map[string]*zip.Reader{}
	dirs := map[string]string{}
	processed := map[string]bool{}
	scopeSeen := map[string]bool{}
	for _, d := range scope {
		scopeSeen[d] = true
	}
	compressed := 0
	var inflated int64
	for idx := 0; idx < len(imports); idx++ {
		if e = ctx.Err(); e != nil {
			return b, e
		}
		ip := imports[idx]
		if processed[ip] {
			continue
		}
		processed[ip] = true
		if len(processed) > 1000 {
			return b, fmt.Errorf("dependency import graph too large")
		}
		local := false
		for m := range localMods {
			if ip == m || strings.HasPrefix(ip, m+"/") {
				local = true
				break
			}
		}
		if local {
			continue
		}
		m := ""
		for candidate := range req {
			if (ip == candidate || strings.HasPrefix(ip, candidate+"/")) && len(candidate) > len(m) {
				m = candidate
			}
		}
		if m == "" {
			return b, fmt.Errorf("no pinned root requirement for %s", ip)
		}
		v := req[m]
		sum := sums[m+"@"+v]
		if sum == "" {
			return b, fmt.Errorf("missing go.sum content checksum for %s@%s", m, v)
		}
		if fetched[m] == nil {
			if len(fetched) >= maxDependencyModules {
				return b, fmt.Errorf("dependency module limit (%d)", maxDependencyModules)
			}
			data, e := fetch(ctx, m, v)
			if e != nil {
				return b, e
			}
			compressed += len(data)
			if compressed > maxDependencyArchive {
				return b, fmt.Errorf("aggregate dependency download limit")
			}
			if _, e = verifyModuleZip(data, m, v, sum, &inflated, false); e != nil {
				return b, e
			}
			zr, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			if e != nil {
				return b, e
			}
			fetched[m] = zr
			contents := map[string]string{}
			prefix := m + "@" + v + "/"
			for _, entry := range zr.File {
				n := strings.TrimPrefix(entry.Name, prefix)
				if path.Dir(n) != "." || !converter.MetadataName(n) || entry.FileInfo().IsDir() {
					continue
				}
				if strings.EqualFold(n, "go.sum") || strings.EqualFold(n, "go2gno-source.json") {
					continue
				}
				src, e := readVerifiedEntry(entry, converter.MaxBytes-used)
				if e != nil {
					return b, e
				}
				contents[n] = src
			}
			h := sha256.Sum256([]byte(m + "@" + v))
			dir := fmt.Sprintf("deps/dep_%x", h[:6])
			dirs[m] = dir
			gm := contents["go.mod"]
			if gm == "" {
				gm = "module " + m + "\n"
			}
			identity := ""
			for _, line := range strings.Split(gm, "\n") {
				p := strings.Fields(line)
				if len(p) == 2 && p[0] == "module" {
					identity = strings.Trim(p[1], `"`)
					break
				}
			}
			if identity != m {
				return b, fmt.Errorf("dependency module identity mismatch")
			}
			if e = add(dir+"/go.mod", gm); e != nil {
				return b, e
			}
			for n, s := range contents {
				if path.Dir(n) == "." && converter.MetadataName(n) && !strings.EqualFold(n, "go.sum") && !strings.EqualFold(n, "go2gno-source.json") {
					if e = add(dir+"/"+n, s); e != nil {
						return b, e
					}
				}
			}
			b.Dependencies = append(b.Dependencies, Dependency{m, v, sum, dir})
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(ip, m), "/")
		dir := dirs[m]
		if rel != "" {
			dir += "/" + rel
		}
		found := false
		// Limit bundled code to the referenced package. Never bundle dependency tests.
		for _, entry := range fetched[m].File {
			n := strings.TrimPrefix(entry.Name, m+"@"+v+"/")
			want := rel
			if want == "" {
				want = "."
			}
			if path.Dir(n) != want || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
				continue
			}
			found = true
			s, e := readVerifiedEntry(entry, converter.MaxBytes-used)
			if e != nil {
				return b, e
			}
			dest := dirs[m] + "/" + n
			if e = add(dest, s); e != nil {
				return b, e
			}
			if e = scan(dest, s); e != nil {
				return b, e
			}
		}
		if !found {
			return b, fmt.Errorf("dependency package not found: %s", ip)
		}
		if len(scope) > 0 && !scopeSeen[dir] {
			b.Packages = append(b.Packages, dir)
			scopeSeen[dir] = true
		}
	}
	if len(b.Dependencies) > 0 {
		meta, _ := json.MarshalIndent(b.Dependencies, "", "  ")
		if e = add("go2gno-dependencies.json", string(meta)); e != nil {
			return b, e
		}
	}
	sort.Slice(b.Files, func(i, j int) bool { return b.Files[i].Name < b.Files[j].Name })
	sort.Strings(b.Packages)
	return b, nil
}

// Archives are fully hashed before this function is used. Retain compressed
// archives only; inflate requested source files under the final project budget.
func readVerifiedEntry(f *zip.File, remaining int) (string, error) {
	if remaining < 0 || f.UncompressedSize64 > uint64(remaining) {
		return "", fmt.Errorf("selected dependency source exceeds project limit")
	}
	rd, e := f.Open()
	if e != nil {
		return "", e
	}
	defer rd.Close()
	b, e := io.ReadAll(io.LimitReader(rd, int64(remaining)+1))
	if e != nil {
		return "", e
	}
	if len(b) > remaining || uint64(len(b)) != f.UncompressedSize64 {
		return "", fmt.Errorf("invalid selected dependency source size")
	}
	return string(b), nil
}
