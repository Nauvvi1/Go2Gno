package projectio

import (
	"archive/zip"
	"bytes"
	"go2gno/internal/converter"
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
