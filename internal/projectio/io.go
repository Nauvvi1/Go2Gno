package projectio

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"go2gno/internal/converter"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
)

const MaxArchive = 32 << 20
const MaxOutputFiles = 2*converter.MaxFiles + 2
const MaxOutputBytes = 32 << 20

var repoPart = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

func RepoURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://github.com/" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("enter a public GitHub repository URL or owner/repository")
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(p) != 2 || !repoPart.MatchString(p[0]) || !repoPart.MatchString(p[1]) || p[0] == "." || p[0] == ".." || p[1] == "." || p[1] == ".." {
		return "", fmt.Errorf("expected github.com/owner/repository")
	}
	p[1] = strings.TrimSuffix(p[1], ".git")
	if p[1] == "" || p[1] == "." || p[1] == ".." {
		return "", fmt.Errorf("invalid repository")
	}
	return "https://api.github.com/repos/" + p[0] + "/" + p[1] + "/zipball", nil
}
func FetchGitHub(ctx context.Context, raw string) ([]converter.File, error) {
	link, e := RepoURL(raw)
	if e != nil {
		return nil, e
	}
	cl := http.Client{Timeout: 60 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.URL.Scheme != "https" || (r.URL.Host != "codeload.github.com" && r.URL.Host != "api.github.com") || r.URL.User != nil {
			return fmt.Errorf("blocked repository redirect")
		}
		return nil
	}}
	q, e := http.NewRequestWithContext(ctx, "GET", link, nil)
	if e != nil {
		return nil, e
	}
	q.Header.Set("User-Agent", "Go2Gno/0.1.1")
	res, e := cl.Do(q)
	if e != nil {
		return nil, fmt.Errorf("GitHub import: %w", e)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub returned %d (repository must be public; API rate limits may apply)", res.StatusCode)
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, MaxArchive+1))
	if e != nil {
		return nil, e
	}
	return ReadZip(data, true)
}
func ReadZip(data []byte, stripRoot bool) ([]converter.File, error) {
	if len(data) > MaxArchive {
		return nil, fmt.Errorf("ZIP exceeds 32 MiB")
	}
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return nil, e
	}
	if len(z.File) > 10000 {
		return nil, fmt.Errorf("too many archive entries")
	}
	// ZIPs made by desktop archivers commonly wrap the entire project in one directory.
	if !stripRoot {
		root := ""
		nested := true
		hasSource := false
		for _, f := range z.File {
			if f.FileInfo().IsDir() {
				continue
			}
			if !converter.SafePath(f.Name) {
				return nil, fmt.Errorf("unsafe ZIP entry: %q", f.Name)
			}
			if !strings.HasSuffix(f.Name, ".go") && path.Base(f.Name) != "go.mod" {
				continue
			}
			first, _, ok := strings.Cut(f.Name, "/")
			if !ok {
				nested = false
				break
			}
			hasSource = true
			if root == "" {
				root = first
			} else if root != first {
				nested = false
				break
			}
		}
		if nested && hasSource {
			stripRoot = true
		}
	}
	out := []converter.File{}
	total := 0
	seen := map[string]bool{}
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		n := f.Name
		if !converter.SafePath(n) || !f.Mode().IsRegular() {
			return nil, fmt.Errorf("unsafe ZIP entry: %q", n)
		}
		if stripRoot {
			_, rest, ok := strings.Cut(n, "/")
			if !ok {
				continue
			}
			n = rest
		}
		if !converter.SafePath(n) {
			return nil, fmt.Errorf("unsafe ZIP path")
		}
		skip := false
		for _, part := range strings.Split(n, "/") {
			if strings.HasPrefix(part, ".") || part == "vendor" || part == "node_modules" || part == "testdata" {
				skip = true
			}
		}
		if skip || (!strings.HasSuffix(n, ".go") && path.Base(n) != "go.mod") {
			continue
		}
		if seen[n] {
			return nil, fmt.Errorf("duplicate ZIP file: %q", n)
		}
		seen[n] = true
		if f.UncompressedSize64 > uint64(converter.MaxBytes-total) || len(out) >= converter.MaxFiles {
			return nil, fmt.Errorf("project exceeds 500 source files or 10 MiB")
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(r, int64(converter.MaxBytes-total+1)))
		r.Close()
		if e != nil {
			return nil, e
		}
		total += len(b)
		if total > converter.MaxBytes {
			return nil, fmt.Errorf("project too large")
		}
		out = append(out, converter.File{Name: n, Content: string(b)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no Go files found")
	}
	return out, nil
}
func WriteZip(files []converter.File) ([]byte, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	seen := map[string]bool{}
	total := 0
	if len(files) > MaxOutputFiles {
		return nil, fmt.Errorf("too many output files")
	}
	for _, f := range files {
		if !converter.SafePath(f.Name) || seen[f.Name] {
			return nil, fmt.Errorf("invalid output file")
		}
		seen[f.Name] = true
		total += len(f.Content)
		if total > MaxOutputBytes {
			return nil, fmt.Errorf("output too large")
		}
		w, e := z.Create(f.Name)
		if e != nil {
			return nil, e
		}
		if _, e = w.Write([]byte(f.Content)); e != nil {
			return nil, e
		}
	}
	if e := z.Close(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
