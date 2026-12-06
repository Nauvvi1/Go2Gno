package projectio

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"go2gno/internal/converter"
	"sort"
	"strings"
	"testing"
)

func depArchive(t *testing.T, m, v string, files map[string]string) ([]byte, string) {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	var keys []string
	for n := range files {
		keys = append(keys, n)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, n := range keys {
		p := m + "@" + v + "/" + n
		w, e := z.Create(p)
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte(files[n]))
		fmt.Fprintf(h, "%x  %s\n", sha256.Sum256([]byte(files[n])), p)
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	return b.Bytes(), "h1:" + base64.StdEncoding.EncodeToString(h.Sum(nil))
}
func TestPinnedDependencyBundle(t *testing.T) {
	m, v := "example.com/helper", "v1.2.3"
	data, sum := depArchive(t, m, v, map[string]string{"go.mod": "module " + m + "\n", "helper.go": "package helper\nfunc Value()int{return 7}", "helper_test.go": "package helper\nfunc bad(){badMissing()}", "unused/unused.go": "package unused", "LICENSE.txt": "license"})
	files := []converter.File{{Name: "go.mod", Content: "module example.com/main\nrequire " + m + " " + v + "\n"}, {Name: "go.sum", Content: m + " " + v + " " + sum + "\n"}, {Name: "main.go", Content: "package p\nimport \"" + m + "\"\nfunc F()int{return helper.Value()}"}}
	fetch := func(ctx context.Context, mod, ver string) ([]byte, error) {
		if mod != m || ver != v {
			t.Fatalf("unexpected fetch %s@%s", mod, ver)
		}
		return data, nil
	}
	b, e := bundleDependencies(context.Background(), files, []string{"."}, false, fetch)
	if e != nil || len(b.Dependencies) != 1 || len(b.Packages) != 2 {
		t.Fatal(e, b)
	}
	for _, f := range b.Files {
		if strings.HasSuffix(f.Name, "helper_test.go") || strings.Contains(f.Name, "unused/") {
			t.Fatal("unneeded dependency file", f.Name)
		}
	}
	r, e := converter.Convert(converter.Request{Files: b.Files, IncludePackages: b.Packages})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics)
	}
	if _, e = checkedModuleZip(data, m, v, "h1:bad"); e == nil {
		t.Fatal("checksum bypass")
	}
	files[1].Content = ""
	if _, e = bundleDependencies(context.Background(), files, nil, false, fetch); e == nil {
		t.Fatal("missing checksum accepted")
	}
}
func TestPinnedDependencyRejectReplace(t *testing.T) {
	if _, _, e := parseRequirements("module example.com/main\nreplace example.com/x => ../x\n"); e == nil {
		t.Fatal("replace accepted")
	}
}

func TestV05StreamingDependencyArchive(t *testing.T) {
	m, v := "example.com/large", "v1.0.0"
	data, sum := depArchive(t, m, v, map[string]string{"go.mod": "module " + m + "\n", "main.go": "package large\n", "huge-testdata.bin": strings.Repeat("z", (33 << 20)), "unused_test.go": "package large\n"})
	files, e := checkedModuleZip(data, m, v, sum)
	if e != nil || len(files) != 2 {
		t.Fatal(e, len(files))
	}
	used := int64(maxDependencyInflatedTotal - (1 << 20))
	if _, e = checkedModuleZipBudget(data, m, v, sum, &used); e == nil {
		t.Fatal("aggregate cap ignored")
	}
	if _, e = checkedModuleZip(data, m, v, "h1:bad"); e == nil {
		t.Fatal("checksum bypass")
	}
}

func TestV06SelectiveLargeSource(t *testing.T) {
	m, v := "example.com/huge", "v1.0.0"
	data, sum := depArchive(t, m, v, map[string]string{"go.mod": "module " + m + "\n", "main.go": "package huge\nfunc Value()int{return 7}", "unused/large.go": "package unused\n//" + strings.Repeat("z", 33<<20)})
	files := []converter.File{{Name: "go.mod", Content: "module example.com/main\nrequire " + m + " " + v + "\n"}, {Name: "go.sum", Content: m + " " + v + " " + sum + "\n"}, {Name: "main.go", Content: "package p\nimport \"" + m + "\"\nfunc F()int{return huge.Value()}"}}
	b, e := bundleDependencies(context.Background(), files, []string{"."}, false, func(context.Context, string, string) ([]byte, error) { return data, nil })
	if e != nil {
		t.Fatal(e)
	}
	for _, f := range b.Files {
		if strings.Contains(f.Name, "unused/") {
			t.Fatal(f.Name)
		}
	}
	r, e := converter.Convert(converter.Request{Files: b.Files, IncludePackages: b.Packages})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics)
	}
	files[2].Content = "package p\nimport _ \"" + m + "/unused\""
	if _, e = bundleDependencies(context.Background(), files, nil, false, func(context.Context, string, string) ([]byte, error) { return data, nil }); e == nil {
		t.Fatal("selected source limit bypassed")
	}
}
