package projectio

import (
	"archive/zip"
	"bytes"
	"fmt"
	"go2gno/internal/converter"
	"strings"
	"testing"
)

func TestRepoURL(t *testing.T) {
	for _, s := range []string{"owner/repo", "https://github.com/owner/repo", "https://github.com/owner/repo.git"} {
		u, e := RepoURL(s)
		if e != nil || u != "https://api.github.com/repos/owner/repo/zipball" {
			t.Fatal(s, u, e)
		}
	}
	for _, s := range []string{"http://github.com/a/b", "https://evil.com/a/b", "https://github.com/a/b/issues", "https://github.com@evil.com/a/b", "https://github.com/a/../b", "https://github.com/a/b?x=1"} {
		if _, e := RepoURL(s); e == nil {
			t.Fatal("accepted", s)
		}
	}
}
func TestZip(t *testing.T) {
	files := []converter.File{{Name: "a.go", Content: "package a"}, {Name: "go.mod", Content: "module foo"}}
	b, e := WriteZip(files)
	if e != nil {
		t.Fatal(e)
	}
	out, e := ReadZip(b, false)
	if e != nil || len(out) != 2 || out[0] != files[0] {
		t.Fatal(out, e)
	}
	var raw bytes.Buffer
	z := zip.NewWriter(&raw)
	w, _ := z.Create("../bad.go")
	w.Write([]byte("package p"))
	z.Close()
	if _, e := ReadZip(raw.Bytes(), false); e == nil {
		t.Fatal("zip traversal")
	}
	if _, e := WriteZip([]converter.File{{Name: "../bad.go"}}); e == nil {
		t.Fatal("export traversal")
	}
}

func TestExpandedLimits(t *testing.T) {
	files := make([]converter.File, converter.MaxFiles)
	for i := range files {
		files[i] = converter.File{Name: fmt.Sprintf("file%03d.go", i), Content: "package p\n"}
	}
	// A valid source archive with more than the old 2 MiB limit.
	files[0].Content += "//" + strings.Repeat("a", 3<<20) + "\n"
	b, e := WriteZip(files)
	if e != nil {
		t.Fatal(e)
	}
	out, e := ReadZip(b, false)
	if e != nil || len(out) != 500 {
		t.Fatal(len(out), e)
	}
	files = append(files, converter.File{Name: "extra.go", Content: "package p"})
	b, e = WriteZip(files)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ReadZip(b, false); e == nil {
		t.Fatal("accepted 501 files")
	}
	b, e = WriteZip([]converter.File{{Name: "big.go", Content: strings.Repeat("a", converter.MaxBytes+1)}})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ReadZip(b, false); e == nil {
		t.Fatal("accepted oversized source")
	}
	// 500 source files can produce 500 module files, a workspace, and a report.
	exports := make([]converter.File, MaxOutputFiles)
	for i := range exports {
		exports[i] = converter.File{Name: fmt.Sprintf("f%d.gno", i), Content: "package p"}
	}
	if _, e = WriteZip(exports); e != nil {
		t.Fatal(e)
	}
	if _, e = WriteZip(append(exports, converter.File{Name: "extra"})); e == nil {
		t.Fatal("accepted excess outputs")
	}
}

func TestV02LicenseImport(t *testing.T) {
	files := []converter.File{{Name: "p/main.go", Content: "package p"}, {Name: "p/LICENSE.md", Content: "original license"}, {Name: "p/NOTICE", Content: "notice"}, {Name: "p/go.sum", Content: "checksum"}}
	b, e := WriteZip(files)
	if e != nil {
		t.Fatal(e)
	}
	out, e := ReadZip(b, true)
	if e != nil || len(out) != 4 {
		t.Fatal(e, out)
	}
	r, e := converter.Convert(converter.Request{Files: out})
	if e != nil {
		t.Fatal(e)
	}
	for _, name := range []string{"LICENSE.md", "NOTICE", "go.sum"} {
		found := false
		for _, f := range r.Files {
			if f.Name == name {
				found = true
			}
		}
		if !found {
			t.Fatal(name)
		}
	}
}
