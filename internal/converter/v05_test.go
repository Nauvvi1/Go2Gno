package converter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV05RecursiveGenerics(t *testing.T) {
	r := one(t, `package p;func sum[T ~int|~int64](n T)T{if n<=0{return 0};return n+sum(n-1)};func F()int{return sum(9)};func G()int64{return sum(int64(10))}`)
	if r.Errors != 0 || !hasRule(r, "GENERIC_SPECIALIZE", "change") {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import "testing"
func TestSum(t *testing.T){if F()!=45||G()!=55{t.Fatal(F(),G())}}`)
}
func TestV05Iterators(t *testing.T) {
	r := one(t, `package p
func seq(y func(int,int)bool){for i:=0;i<10;i++{if !y(i,i*2){return}}}
func F()(sum,last int){for i,j:=range seq{if i==2{continue};if i==5{break};sum+=j};for last,_=range seq{if last==3{break}};return}
func C()[]func()int{var f []func()int;for i:=range seq{f=append(f,func()int{return i})};return f}
`)
	if r.Errors != 0 || !hasRule(r, "RANGE_FUNC_LOWERED", "change") {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import "testing"
func TestRange(t *testing.T){a,b:=F();if a!=16||b!=3{t.Fatal(a,b)};for i,f:=range C(){if f()!=i{t.Fatal(i,f())}}}`)
	for _, src := range []string{`package p;func F(s func(func(int)bool))int{for i:=range s{return i};return 0}`, `package p;func F(s func(func(int)bool)){for range s{defer F(s)}}`} {
		r = one(t, src)
		if r.Errors == 0 {
			t.Fatal("unsafe lowering", r)
		}
	}
}
func TestV05Cmp(t *testing.T) {
	r := one(t, `package p
import "cmp"
func F(a,b float64)(int,bool){return cmp.Compare(a,b),cmp.Less(a,b)}
func G(a,b string)int{return cmp.Compare(a,b)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"cmp";"math")
func TestCmp(t *testing.T){vals:=[]float64{math.NaN(),math.Inf(-1),math.Inf(1),-1,0,math.Copysign(0,-1),2};for _,a:=range vals{for _,b:=range vals{c,l:=F(a,b);if c!=cmp.Compare(a,b)||l!=cmp.Less(a,b){t.Fatal(a,b,c,l)}}};if G("b","a")!=1{t.Fatal("string")}}`)
}
func TestV05FmtWidth(t *testing.T) {
	r := one(t, `package p
import "fmt"
func F(a int64,b uint64,s string,flag bool)string{return fmt.Sprintf("%08x|%06X|%09d|%-7s|%05t|%b|%o|%05s|%v",a,b,a,s,flag,b,b,s,a)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"fmt";"math/rand")
func TestFmt(t *testing.T){r:=rand.New(rand.NewSource(42));for i:=0;i<1000;i++{a:=int64(r.Uint64());b:=r.Uint64();if i%3==0{a=int64(i)-10;b=uint64(i)};if i==0{a=-9223372036854775808};s:=[]string{"é日","x","", "\xff"}[i%4];flag:=i%2==0;want:=fmt.Sprintf("%08x|%06X|%09d|%-7s|%05t|%b|%o|%05s|%v",a,b,a,s,flag,b,b,s,a);if got:=F(a,b,s,flag);got!=want{t.Fatalf("%q != %q",got,want)}}}`)
}
func TestV05ExcludedImport(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"a.go", "package p\nfunc Value()int{return 2}"}, {"a_test.go", `package p
import("testing";"reflect";"fmt")
func TestExcluded(t *testing.T){fmt.Println(reflect.TypeOf(1))}
func TestValue(t *testing.T){if Value()!=2{t.Fatal("bad")}}`}}, ExcludeFunctions: []string{"a_test.go:TestExcluded"}})
	if e != nil || r.Errors != 0 || strings.Contains(get(r, "a_test.gno"), `"reflect"`) || !strings.Contains(get(r, "_go2gno/excluded-functions/a_test.go"), "reflect.TypeOf") {
		t.Fatal(e, r.Diagnostics, get(r, "a_test.gno"))
	}
}
func TestV05StaticTransliteration(t *testing.T) {
	fs := []File{{"go.mod", "module github.com/gosimple/unidecode\ngo 1.23"}}
	orig := map[string]string{}
	for _, n := range []string{"decode", "unidecode", "table"} {
		b, e := os.ReadFile(filepath.Join("testdata/unidecode-v1.0.1", n+".go.txt"))
		if e != nil {
			t.Fatal(e)
		}
		src := string(b)
		fs = append(fs, File{n + ".go", src})
		orig[n] = src
	}
	r, e := Convert(Request{Files: fs})
	if e != nil || r.Errors != 0 || !hasRule(r, "STATIC_DATA", "change") {
		t.Fatal(e, r.Diagnostics)
	}
	// Build known, licensed fixture and generated result together using distinct original names.
	files := map[string]string{"lookup.go": get(r, "unidecode.gno"), "data.go": get(r, "table.gno"), "orig_decode.go": strings.ReplaceAll(orig["decode"], "tableData", "originalTableData"), "orig_table.go": strings.ReplaceAll(orig["table"], "tableData", "originalTableData"), "orig_lookup.go": strings.ReplaceAll(orig["unidecode"], "func Unidecode(", "func OriginalUnidecode(")}
	runTrusted(t, files, `package unidecode
import "testing"
func TestAll(t *testing.T){for i:=0;i<65536;i++{s:=string(rune(i));a,b:=Unidecode(s),OriginalUnidecode(s);if a!=b{t.Fatalf("U+%04X: %q != %q",i,a,b)}};for _,s:=range []string{"Hello, 世界! Привет", "😃𐀀", "\xff\xfe", "", "Åé Straße"}{if Unidecode(s)!=OriginalUnidecode(s){t.Fatal(s)}}}`)
	fs[1].Content = strings.Replace(fs[1].Content, "chr++", "chr += 2", 1)
	r, e = Convert(Request{Files: fs})
	if e != nil || hasRule(r, "STATIC_DATA", "change") {
		t.Fatal("changed algorithm unexpectedly adapted", e, r.Diagnostics)
	}
}
