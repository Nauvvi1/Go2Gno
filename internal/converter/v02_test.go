package converter

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func hasRule(r Result, rule, sev string) bool {
	for _, d := range r.Diagnostics {
		if d.Rule == rule && d.Severity == sev {
			return true
		}
	}
	return false
}
func TestV02IntegerRange(t *testing.T) {
	r := one(t, `package p
func Sum(n int)int {s:=0;for i:=range n {s+=i};return s}
func Assign(n uint8)uint8{var i uint8=7;for i=range n{};return i}
func Bound()int{n:=0;next:=func()int{n++;return 5};for range next(){};return n}
func Capture()[]func()int{var fs []func()int;for i:=range 4{fs=append(fs,func()int{return i})};return fs}
func Nested()int{n:=0;for i:=range max(3,4){if i==2{continue};n+=i};return n}
`)
	if r.Errors != 0 || r.Changes != 6 {
		t.Fatalf("%+v", r.Diagnostics)
	}
	out := get(r, "main.gno")
	validGo(t, out)
	runTrusted(t, map[string]string{"main.go": out}, `package p
import "testing"
func TestBehavior(t *testing.T){if Sum(10)!=45||Sum(-3)!=0||Assign(4)!=3||Assign(0)!=7||Bound()!=1||Nested()!=4{t.Fatal("wrong loop")};for i,f:=range Capture(){if f()!=i{t.Fatal(i,f())}}}`)
}
func TestV02ActualCapture(t *testing.T) {
	r := one(t, `package p
func F(a []int)[]func()int{var fs []func()int;for _,v:=range a {fs=append(fs,func()int{return 1},func()int{return v})};return fs}`)
	n := 0
	for _, d := range r.Diagnostics {
		if d.Rule == "LOOP_CAPTURE" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%+v", r.Diagnostics)
	}
}
func TestV02SyncMap(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"a.go", `package p
import "sync"
var store = sync.Map{}
func Put(k,v string){store.Store(k,v)}`}, {"b.go", `package p
func Read(k string)(string,bool){v,ok:=store.Load(k);if !ok{return "",false};return v.(string),true}
func Remove(k string){store.Delete(k)}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "SYNC_MAP", "change") {
		t.Fatal(e, r.Diagnostics)
	}
	a, b := get(r, "a.gno"), get(r, "b.gno")
	if strings.Contains(a, `"sync"`) {
		t.Fatal(a)
	}
	runTrusted(t, map[string]string{"a.go": a, "b.go": b}, `package p
import "testing"
func TestBehavior(t *testing.T){if _,ok:=Read("x");ok{t.Fatal("missing")};Put("x","a");if v,ok:=Read("x");!ok||v!="a"{t.Fatal(v,ok)};Put("x","b");if v,_:=Read("x");v!="b"{t.Fatal(v)};Remove("x");if _,ok:=Read("x");ok{t.Fatal("delete")}}`)
	for _, src := range []string{`package p;import "sync";var m sync.Map;func F(){m.Store("x",1);m.Store("y","s")}`, `package p;import "sync";var m sync.Map;func F(){go m.Store("x",1)}`, `package p;import "sync";var m sync.Map;func F(){m.Store("x",1);m.Range(func(k,v any)bool{return true})}`} {
		r := one(t, src)
		if r.Errors == 0 || hasRule(r, "SYNC_MAP", "change") {
			t.Fatal(r.Diagnostics)
		}
	}
}
func TestV02Generic(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"a.go", `package p
func identity[T any](x T)T{return x}
func larger[T ~int|~int64](x,y T)T{return max(x,y)}`}, {"b.go", `package p
func A()int{return identity(4)}
func B()string{return identity[string]("s")}
func C()int64{return larger(int64(4),int64(9))}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "GENERIC_SPECIALIZE", "change") {
		t.Fatal(e, r.Diagnostics, get(r, "a.gno"), get(r, "b.gno"))
	}
	runTrusted(t, map[string]string{"a.go": get(r, "a.gno"), "b.go": get(r, "b.gno")}, `package p
import "testing"
func TestBehavior(t *testing.T){if A()!=4||B()!="s"||C()!=9{t.Fatal(A(),B(),C())}}`)
	for _, src := range []string{`package p;func Identity[T any](x T)T{return x};func A()int{return Identity(4)}`, `package p;func ident[T any](x T)T{return x};var f=ident[int]`, `package p;func rec[T any](x T)T{return rec(x)};func F()int{return rec(1)}`} {
		r := one(t, src)
		if r.Errors == 0 || hasRule(r, "GENERIC_SPECIALIZE", "change") {
			t.Fatal(r.Diagnostics)
		}
	}
}
func TestV02BuildMetadata(t *testing.T) {
	r, e := Convert(Request{SkipTests: true, Files: []File{{"go.mod", "module github.com/foo/Bar\ngo 1.23\n"}, {"LICENSE", "license terms"}, {"go2gno-source.json", `{"url":"https://github.com/foo/Bar","revision":"abcdef1"}`}, {"impl_linux.go", "//go:build linux\n\npackage p\nfunc Value()int{return 1}"}, {"impl_windows.go", "//go:build windows\n\npackage p\nfunc Value()int{return 2}"}, {"impl_test.go", "package p\nfunc Broken(){unknown()}"}}})
	if e != nil || r.Errors != 0 || len(r.Excluded) != 2 || r.SourceRevision != "abcdef1" || get(r, "LICENSE") != "license terms" || r.Module == DefaultModule || get(r, "impl_windows.gno") != "" || get(r, "_go2gno/excluded/impl_test.go") == "" {
		t.Fatal(e, r)
	}
	validGo(t, get(r, "impl_linux.gno"))
}
func TestV02Sorting(t *testing.T) {
	r := one(t, `package p
import "slices"
func F(a []int){slices.Sort(a)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"slices";"math/rand")
func TestBehavior(t *testing.T){r:=rand.New(rand.NewSource(42));for n:=0;n<100;n++{a:=make([]int,n);for i:=range a{a[i]=r.Intn(20)-10};b:=slices.Clone(a);slices.Sort(b);F(a);if !slices.Equal(a,b){t.Fatal(n,a,b)}}}`)
}
func TestV02Diagnostics(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"a.go", "package p\nimport \"github.com/missing/dep\"\nvar _=dep.X"}, {"a_test.go", "package p\nfunc F(){bad()}"}}})
	if e != nil || !hasRule(r, "GO_DEPENDENCY", "error") || r.TestErrors == 0 || r.SourceErrors == 0 || len(r.Groups) == 0 {
		t.Fatal(e, r)
	}
}
func TestV02Stdlib(t *testing.T) {
	r := one(t, `package p
import("fmt";"sort";"time";"errors")
func F(){fmt.Println(1);sort.Slice([]int{1},func(i,j int)bool{return false});time.Sleep(1);var e error;errors.As(e,&e)}`)
	if !hasRule(r, "STDLIB_API", "error") || !hasRule(r, "SORT_REVIEW", "error") {
		t.Fatal(r.Diagnostics)
	}
}
func runTrusted(t *testing.T, files map[string]string, test string) {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module p\ngo 1.23\n"), 0644)
	for n, s := range files {
		os.WriteFile(filepath.Join(dir, n), []byte(s), 0644)
	}
	os.WriteFile(filepath.Join(dir, "behavior_test.go"), []byte(test), 0644)
	cmd := exec.Command("go", "test", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOWORK=off")
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v\n%s\n%v", e, b, files)
	}
}

func TestV02BundledModule(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"go.mod", "module example.com/project\ngo 1.23\nrequire example.com/dep v1.0.0\nreplace example.com/dep => ./deps/helper"}, {"main.go", `package p
import "example.com/dep"
func F(a,b int)int{return helper.Max(a,b)}`}, {"deps/helper/go.mod", "module example.com/dep\ngo 1.23"}, {"deps/helper/helper.go", `package helper
func Max(a,b int)int{return max(a,b)}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "BUNDLED_DEPENDENCY", "warning") || !strings.Contains(get(r, "main.gno"), r.Module+"/deps/helper") || get(r, "_go2gno/original/go.mod") == "" {
		t.Fatal(e, r.Diagnostics, r.Files)
	}
}

func TestV02ExcludeSpecificTests(t *testing.T) {
	r, e := Convert(Request{ExcludeTests: []string{"concurrency_test.go"}, Files: []File{{"main.go", "package p\nfunc Value()int{return 2}"}, {"main_test.go", "package p\nimport \"testing\"\nfunc TestValue(t *testing.T){if Value()!=2{t.Fatal(\"bad\")}}"}, {"concurrency_test.go", "package p\nfunc Async(){go Value()}"}}})
	if e != nil || r.Errors != 0 || len(r.Excluded) != 1 || get(r, "main_test.gno") == "" || get(r, "_go2gno/excluded/concurrency_test.go") == "" {
		t.Fatal(e, r)
	}
	if _, e = Convert(Request{ExcludeTests: []string{"main.go"}, Files: []File{{"main.go", "package p"}}}); e == nil {
		t.Fatal("allowed hiding production code")
	}
}
