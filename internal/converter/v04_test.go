package converter

import (
	"strings"
	"testing"
)

func TestV04IndependentGroups(t *testing.T) {
	r := one(t, `package p
 type Box[T any] struct{ V T }
 func (b Box[T]) Value()T{return b.V}
 func F()int{return Box[int]{7}.Value()}
 func Unused[T any](v T)T{return v}`)
	if !hasRule(r, "GENERIC_SPECIALIZE", "change") || !hasRule(r, "GENERICS", "error") || !strings.Contains(get(r, "main.gno"), "Unused[T any]") {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	if strings.Contains(get(r, "main.gno"), "Box[int]") {
		t.Fatal(get(r, "main.gno"))
	}
}
func TestV04NestedTypes(t *testing.T) {
	r := one(t, `package p
 type Box[T any] struct{ V T }
 func F()int{ b:=Box[Box[int]]{V:Box[int]{V:7}};return b.V.V }
 `)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
 import "testing"
 func TestResult(t *testing.T){if F()!=7{t.Fatal(F())}}`)
}
func TestV04ClosedWorld(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package p
 func Add[T ~int|~int64](a,b T)T{return a+b}
 func F()int{return Add(2,3)}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "GENERIC_API_CHANGED", "warning") {
		t.Fatal(e, r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
 import "testing"
 func TestResult(t *testing.T){if F()!=5{t.Fatal(F())}}`)
}
func TestV04PackageScope(t *testing.T) {
	fs := []File{{"main.go", "package p\nfunc Value()int{return 2}"}, {"cmd/main.go", "package main\nimport \"os\"\nfunc main(){os.Exit(1)}"}, {"LICENSE.txt", "license"}}
	r, e := Convert(Request{Files: fs, IncludePackages: []string{"."}})
	if e != nil || r.Errors != 0 || len(r.IncludedPackages) != 1 || get(r, "cmd/main.gno") != "" || get(r, "_go2gno/excluded/cmd/main.go") == "" || get(r, "LICENSE.txt") != "license" {
		t.Fatal(e, r)
	}
	if _, e = Convert(Request{Files: fs, IncludePackages: []string{"missing"}}); e == nil {
		t.Fatal("unknown package")
	}
}
func TestV04FunctionExclusions(t *testing.T) {
	fs := []File{{"main.go", "package p\nfunc Value()int{return 2}"}, {"a_test.go", `package p
 import "testing"
 func TestAlloc(t *testing.T){helper(t)}
 func helper(t *testing.T){testing.AllocsPerRun(1,func(){})}
 func TestValue(t *testing.T){if Value()!=2{t.Fatal("bad")}}`}}
	r, e := Convert(Request{Files: fs})
	if e != nil || !hasRule(r, "STDLIB_API", "error") {
		t.Fatal(e, r.Diagnostics)
	}
	r, e = Convert(Request{Files: fs, ExcludeFunctions: []string{"a_test.go:TestAlloc", "a_test.go:helper"}})
	if e != nil || r.Errors != 0 || len(r.ExcludedFunctions) != 2 || !strings.Contains(get(r, "_go2gno/excluded-functions/a_test.go"), "AllocsPerRun") || strings.Contains(get(r, "a_test.gno"), "AllocsPerRun") {
		t.Fatal(e, r)
	}
	if _, e = Convert(Request{Files: fs, ExcludeFunctions: []string{"main.go:Value"}}); e == nil {
		t.Fatal("production exclusion")
	}
	r, e = Convert(Request{Files: fs, ExcludeFunctions: []string{"a_test.go:helper"}})
	if e != nil || r.Errors == 0 {
		t.Fatal("dangling reference not detected", e, r)
	}
}

func TestV04JSONString(t *testing.T) {
	r := one(t, `package p
 import "encoding/json"
 func Decode(data []byte)string{s:="unchanged";json.Unmarshal(data,&s);return s}`)
	if r.Errors != 0 || !hasRule(r, "JSON_STRING", "change") || strings.Contains(get(r, "main.gno"), `"encoding/json"`) {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
 import("testing";"encoding/json";"math/rand")
 func TestResult(t *testing.T){
 cases:=[]string{"null", "  \"hello\"  ", "\"\\uD83D\\uDE00\"", "\"\\uD800\"", "\"\\uDC00\"", "\"\\uD800\\u0041\"", "\"\\uZZZZ\"", "\"\\t\\n\\b\\r\\f\\/\\\\\\\"\"", "\"a\"b\"", "\"a\x01\"", "\"\xff\"", "\"\"", "{}", "null 1"}
 rng:=rand.New(rand.NewSource(42));for i:=0;i<500;i++{raw:=make([]byte,rng.Intn(80));rng.Read(raw);j,_:=json.Marshal(string(raw));cases=append(cases,string(j),string(raw))}
 for _,input:=range cases{expected:="unchanged";json.Unmarshal([]byte(input),&expected);if got:=Decode([]byte(input));got!=expected{t.Fatalf("%q: %q != %q",input,got,expected)}}
 }`)
	r = one(t, `package p;import "encoding/json";func Decode(data []byte)(string,error){var s string;e:=json.Unmarshal(data,&s);return s,e}`)
	if r.Errors != 0 || !hasRule(r, "JSON_ERROR_ABI", "warning") {
		t.Fatal("expected static decoder and explicit error ABI warning", r.Diagnostics)
	}
}

func TestV04FormatLiteral(t *testing.T) {
	r := one(t, `package p
 import "fmt"
 func Format(s string,i int64,u uint64,b bool)string{return fmt.Sprintf("%s %d %d %v %%",s,i,u,b)}
 func Error(s string)error{return fmt.Errorf("bad: %v",s)}
 func Constant()string{return fmt.Sprintf("100%%")}`)
	if r.Errors != 0 || !hasRule(r, "FMT_LITERAL", "change") {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
 import("testing";"fmt";"math")
 func TestResult(t *testing.T){if Format("a",math.MinInt64,math.MaxUint64,true)!=fmt.Sprintf("%s %d %d %v %%","a",int64(math.MinInt64),uint64(math.MaxUint64),true)||Error("x").Error()!="bad: x"||Constant()!="100%"{t.Fatal("bad format")}}`)
	r = one(t, `package p;import "fmt";func F(x float64)string{return fmt.Sprintf("%.*f",2,x)}`)
	if r.Errors != 0 || !hasRule(r, "FMT_LITERAL", "change") {
		t.Fatal("literal format with runtime precision should migrate", r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import ("testing";"fmt");func TestResult(t *testing.T){for _,x:=range []float64{1.25,-0.25,1234.567}{if F(x)!=fmt.Sprintf("%.*f",2,x){t.Fatal(F(x))}}}`)
	r = one(t, `package p;import "fmt";func F(pattern string,x float64)string{return fmt.Sprintf(pattern,x)}`)
	if r.Errors == 0 {
		t.Fatal("unsupported nonliteral fmt hidden", r.Diagnostics)
	}
}
func TestV04GenericPrune(t *testing.T) {
	src := `package p
 type Bag[T comparable] map[T]int
 func(b Bag[T]) Count(x T)int{return b[x]}
 func New[T comparable](x T) Bag[T]{return Bag[T]{x:7}}
 func Unused[T comparable](x T) Bag[T]{return New(x)}
 func F()int{return New("a").Count("a")}`
	r, e := Convert(Request{ClosedWorld: true, PruneUnusedGenerics: true, Files: []File{{"main.go", src}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "GENERIC_API_PRUNED", "warning") || get(r, "_go2gno/generic-original/main.go") != src {
		t.Fatal(e, r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestResult(t *testing.T){if F()!=7{t.Fatal(F())}}`)
}

func TestV04ConstraintImport(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package p
 import "cmp"
 func Larger[T cmp.Ordered](a,b T)T{if a>b{return a};return b}
 func F()int{return Larger(2,7)}`}}})
	if e != nil || r.Errors != 0 || strings.Contains(get(r, "main.gno"), `"cmp"`) {
		t.Fatal(e, r.Diagnostics, get(r, "main.gno"))
	}
}
func TestV04FunctionValue(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package p
 func Identity[T any](x T)T{return x}
 var fn=Identity[int]
 func F()int{return fn(7)}`}}})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestResult(t *testing.T){if F()!=7{t.Fatal(F())}}`)
}
