package converter

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestV08LocalTypeAndForeign(t *testing.T) {
	req := Request{ClosedWorld: true, Files: []File{{"main.go", `package demo
func identity[T any](v T)T{return v}
func twice[T ~int](v T)T{return v+v}
func F()int{type Local int;return int(twice(Local(6)))}`}, {"main_test.go", `package demo
import ("testing";"time")
func TestForeign(t *testing.T){type Local struct{ V int }; if identity(Local{7}).V!=7||identity(time.Second)!=time.Second||F()!=12{t.Fatal("wrong")}}`}}}
	r, e := Convert(req)
	if e != nil || r.Errors != 0 || !hasRule(r, "LOCAL_TYPE_HOIST", "change") {
		t.Fatal(e, r.Diagnostics)
	}
	if get(r, "go2gno_localtypes.gno") == "" {
		t.Fatal("test type not promoted", r.Files)
	}
	runV07Project(t, r, nil)
	if !strings.Contains(get(r, "main.gno"), "time") {
		t.Fatal(get(r, "main.gno"))
	}
}
func TestV08RationalMigration(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package calc
import "math/big"
func Product(a,b string)string{x,ok:=new(big.Rat).SetString(a);if !ok{panic("parse")};y,ok:=new(big.Rat).SetString(b);if !ok{panic("parse")};return x.Mul(x,y).FloatString(5)}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "BIGINT_RUNTIME", "change") {
		t.Fatal(e, r.Diagnostics)
	}
	runV07Project(t, r, map[string]string{"behavior_test.go": `package calc;import "testing";func TestProduct(t *testing.T){if Product("-1.25e1","2/3")!="-8.33333"{t.Fatal(Product("-1.25e1","2/3"))}}`})
}
func TestV08LocalDependencyRejected(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package demo
func id[T any](v T)T{return v}
func F()int{const n=2;type A [n]int;return id(A{1,2})[0]}`}}})
	if e != nil || r.Errors == 0 || hasRule(r, "LOCAL_TYPE_HOIST", "change") {
		t.Fatal(e, r.Diagnostics)
	}
}
func FuzzV08Convert(f *testing.F) {
	for _, s := range []string{"package p\nfunc F()int{return 1}", "package p; import \"slices\";func F(a []int) []int{return slices.Clone(a)}", "package p;func I[T any](v T)T{return v};func F()int{type N int;return int(I(N(7)))}", "package p;import \"fmt\";func F()string{return fmt.Sprintf(\"%d\",3)}", "package p;func F(){for i:=range 5{_ = i}}", "package p;import \"math/big\";func F()string{return big.NewRat(2,3).String()}", "package p\nfunc broken(", "package p;type T[T any]struct{V T};func F(){_ = T[int]{}}", "package p;func F(){go func(){}()}", "package p;func F(a []int){clear(a)}"} {
		f.Add(s, true)
	}
	f.Fuzz(func(t *testing.T, src string, closed bool) {
		if len(src) > 4096 {
			t.Skip()
		}
		r, e := Convert(Request{ClosedWorld: closed, Files: []File{{"main.go", src}}})
		if e != nil {
			return
		}
		r2, e2 := Convert(Request{ClosedWorld: closed, Files: []File{{"main.go", src}}})
		if e2 != nil || r.Errors != r2.Errors || r.Changes != r2.Changes {
			t.Fatal("unstable status")
		}
		a, _ := json.Marshal(r.Files)
		b, _ := json.Marshal(r2.Files)
		if string(a) != string(b) {
			t.Fatal("unstable emitted files")
		}
	})
}
