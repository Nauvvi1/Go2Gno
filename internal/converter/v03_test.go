package converter

import (
	"strings"
	"testing"
)

func TestV03Architecture(t *testing.T) {
	src := `package strcase
var m=map[string]string{}
func Configure(k,v string){m[k]=v}
func Read(k string)string{return m[k]}`
	for _, mode := range []string{"auto", "realm", "pure"} {
		r, e := Convert(Request{Architecture: mode, Files: []File{{"go.mod", "module github.com/foo/strcase\ngo 1.23"}, {"a.go", src}}})
		if e != nil || !strings.HasSuffix(r.Module, "/strcase") {
			t.Fatal(e, r)
		}
		if mode == "pure" {
			if r.Errors == 0 || r.Architecture != "pure" {
				t.Fatal(r)
			}
		} else if r.Errors != 0 || !strings.HasPrefix(r.Module, "gno.land/r/") {
			t.Fatal(r)
		}
	}
	r := one(t, `package collections
func F(x int)int{return x}`)
	if !strings.HasSuffix(r.Module, "/collections") || r.Architecture != "pure" {
		t.Fatal(r)
	}
	r = one(t, `package collections
var m=map[string]string{}
func init(){m["k"]="v"}
func F()string{return m["k"]}`)
	if r.Architecture != "pure" {
		t.Fatal(r)
	}
}
func TestV03TestingTB(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"a.go", "package p\nfunc Value()int{return 2}"}, {"a_test.go", `package p
import "testing"
func helper(t testing.TB){if Value()!=2{t.Errorf("bad %d",Value())}}
func TestValue(t *testing.T){helper(t)}
func BenchmarkValue(b *testing.B){helper(b)}
func benchmark(b *testing.B,f func(testing.TB)){f(b)}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "TESTING_TB", "change") || strings.Contains(get(r, "a_test.gno"), "testing.TB") {
		t.Fatal(e, r.Diagnostics, get(r, "a_test.gno"))
	}
	runTrusted(t, map[string]string{"a.go": get(r, "a.gno"), "a_test.go": get(r, "a_test.gno")}, "package p\nimport \"testing\"\nfunc TestOther(t *testing.T){helper(t)}")
}
func TestV03TestingTBUnsupported(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"a.go", "package p"}, {"a_test.go", `package p
import "testing"
func helper(t testing.TB){t.Fatal("bad")}
func TestValue(t *testing.T){helper(t)}`}}})
	if e != nil || !hasRule(r, "TESTING_TB_UNSUPPORTED", "error") {
		t.Fatal(e, r.Diagnostics)
	}
}
func TestV03GenericPair(t *testing.T) {
	r := one(t, `package collections
type Pair[K comparable,V any] struct{Key K;Value V}
func(p Pair[K,V]) GetValue()V{return p.Value}
func(p *Pair[K,V]) SetValue(v V){p.Value=v}
func NewPair[K comparable,V any](key K,value V)Pair[K,V]{return Pair[K,V]{Key:key,Value:value}}
func SelfTest()bool{a:=NewPair("BTC",100);b:=NewPair(1,"Bitcoin");c:=NewPair("ETH",250.5);a.SetValue(101);return a.GetValue()==101&&b.GetValue()=="Bitcoin"&&c.GetValue()==250.5}`)
	if r.Errors != 0 || !hasRule(r, "GENERIC_SPECIALIZE", "change") {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package collections
import "testing"
func TestBehavior(t *testing.T){if !SelfTest(){t.Fatal("bad specialization")}}`)
}

func TestV03NestedGenerics(t *testing.T) {
	r := one(t, `package p
func pair[T any,U any](a T,b U)(T,U){return a,b}
func wrap[T any](x T)(T,int){return pair(x,7)}
func Value()(string,int){return wrap("gno")}`)
	if r.Errors != 0 || !hasRule(r, "GENERIC_SPECIALIZE", "change") {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import "testing"
func TestBehavior(t *testing.T){a,b:=Value();if a!="gno"||b!=7{t.Fatal(a,b)}}`)
}
func TestV03GenericConservative(t *testing.T) {
	for _, src := range []string{`package p;type Box[T any]struct{V T};func F()Box[int]{return Box[int]{1}};func Unused[T any](t T)T{return t}`, `package p;type Box[T any]struct{V T};func F()Box[Box[int]]{return Box[Box[int]]{}}`, `package p;func a[T any](x T)T{return b(x)};func b[T any](x T)T{return a(x)};func F()int{return a(1)}`} {
		r := one(t, src)
		if r.Errors == 0 {
			t.Fatal("unsupported profile claimed success", r)
		}
	}
}

func TestV03PortableBuildTags(t *testing.T) {
	files := []File{{"fast.go", `//go:build !appengine

package p
import "unsafe"
func Size()uintptr{return unsafe.Sizeof(1)}`}, {"safe.go", `//go:build appengine

package p
func Size()int{return 8}`}}
	before, e := Convert(Request{Files: files})
	if e != nil || before.Errors == 0 {
		t.Fatal(e, before.Diagnostics)
	}
	after, e := Convert(Request{Files: files, BuildTags: []string{"appengine"}})
	if e != nil || after.Errors != 0 || get(after, "safe.gno") == "" || get(after, "fast.gno") != "" || get(after, "_go2gno/excluded/fast.go") == "" {
		t.Fatal(e, after.Diagnostics)
	}
	if _, e = Convert(Request{Files: files, BuildTags: []string{"windows"}}); e == nil {
		t.Fatal("unsafe platform tag override accepted")
	}
}
