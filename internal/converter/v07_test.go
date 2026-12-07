package converter

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestV07CrossPackage(t *testing.T) {
	files := []File{{"go.mod", "module example.com/sample\n"}, {"main.go", `package demo
import lib "example.com/sample/lib"
func Value()int{return lib.New(7).Get()+lib.Add(2,3)}`}, {"lib/lib.go", `package lib
type Box[T any] struct{ V T }
func (b Box[T]) Get()T{return b.V}
func New[T any](v T)Box[T]{return Box[T]{v}}
func Add[T ~int|~int64](a,b T)T{return a+b}`}, {"unrelated/main.go", `package main;import "os";func main(){os.Exit(1)}`}}
	r, e := Convert(Request{Files: files, IncludePackages: []string{"."}, ClosedWorld: true})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics, get(r, "main.gno"), get(r, "lib/lib.gno"))
	}
	if !strings.Contains(get(r, "main.gno"), "lib.NewSpec") || !strings.Contains(get(r, "lib/lib.gno"), "func AddSpec(") || len(r.IncludedPackages) != 2 {
		t.Fatal(r.IncludedPackages, get(r, "main.gno"), get(r, "lib/lib.gno"))
	}
	runV07Project(t, r, map[string]string{"behavior_test.go": `package demo;import "testing";func TestValue(t *testing.T){if Value()!=12{t.Fatal(Value())}}`})
}
func TestV07ConstraintOverlap(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, PruneUnusedGenerics: true, Files: []File{{"main.go", `package p
type Clonable[T any] interface{ Clone() T }
type Item struct{ V int }
func (i Item) Clone() Item{return i}
func Fill[T Clonable[T], S ~[]T](s S,x T) S{r:=make(S,len(s));for i:=range s{r[i]=x.Clone()};return r}
func F()int{return Fill([]Item{{1}},Item{7})[0].V}`}}})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestF(t *testing.T){if F()!=7{t.Fatal(F())}}`)
}

func TestV07BigIntMigration(t *testing.T) {
	src := `package calc
import "math/big"
func Product(a,b string) string { x,ok:=new(big.Int).SetString(a,10);if !ok{panic("parse")}; y,ok:=new(big.Int).SetString(b,10);if !ok{panic("parse")};return x.Mul(x,y).String() }
`
	r, e := Convert(Request{Files: []File{{"main.go", src}}, ClosedWorld: true})
	if e != nil || r.Errors != 0 || !hasRule(r, "BIGINT_RUNTIME", "change") {
		t.Fatal(e, r.Diagnostics, get(r, "main.gno"))
	}
	if strings.Contains(get(r, "main.gno"), `"math/big"`) || get(r, "go2gno_compat/big/int.gno") == "" {
		t.Fatal(r.Files)
	}
	runV07Project(t, r, map[string]string{"behavior_test.go": `package calc;import "testing";func TestProduct(t *testing.T){if Product("123456789012345678901234567890","-98765432109876543210")!="-12193263113702179522496570642237463801111263526900"{t.Fatal(Product("123456789012345678901234567890","-98765432109876543210"))}}`})
	bad := `package calc;import "math/big";func F()*big.Float{return big.NewFloat(1.3).SetMode(big.ToPositiveInf)}`
	r, e = Convert(Request{Files: []File{{"main.go", bad}}, ClosedWorld: true})
	if e != nil || r.Errors == 0 || hasRule(r, "BIGINT_RUNTIME", "change") {
		t.Fatal(e, r.Diagnostics)
	}
}

func runV07Project(t *testing.T, r Result, extra map[string]string) {
	t.Helper()
	dir := t.TempDir()
	if e := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module "+r.Module+"\ngo 1.23\n"), 0644); e != nil {
		t.Fatal(e)
	}
	for _, f := range r.Files {
		if !strings.HasSuffix(f.Name, ".gno") || strings.HasPrefix(f.Name, "_go2gno/") {
			continue
		}
		name := filepath.Join(dir, strings.TrimSuffix(f.Name, ".gno")+".go")
		if e := os.MkdirAll(filepath.Dir(name), 0755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(name, []byte(f.Content), 0644); e != nil {
			t.Fatal(e)
		}
	}
	for n, s := range extra {
		if e := os.WriteFile(filepath.Join(dir, n), []byte(s), 0644); e != nil {
			t.Fatal(e)
		}
	}
	c := exec.Command("go", "test", "./...")
	c.Dir = dir
	c.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOWORK=off")
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("%v: %s", e, b)
	}
}
