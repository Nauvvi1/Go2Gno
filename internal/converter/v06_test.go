package converter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV06CollectionsDifferential(t *testing.T) {
	r := one(t, `package p
import("slices";"maps";"cmp")
type A []int;type B []int;type M map[string]int;type N map[string]int
func Insert(a []int,i int,v []int)[]int{return slices.Insert(a,i,v...)}
func Replace(a []int,i,j int,v []int)[]int{return slices.Replace(a,i,j,v...)}
func Grow(a []int,n int)[]int{return slices.Grow(a,n)}
func Clip(a []int)[]int{return slices.Clip(a)}
func CloneNil()[]int{return slices.Clone[[]int,int](nil)}
func Compare(a,b []float64)int{return slices.Compare(a,b)}
func CompareInt(a,b []int)int{return slices.Compare(a,b)}
func Equal(a A,b B)bool{return slices.Equal([]int(a),[]int(b))}
func CompareOther(a []int,b []string,f func(int,string)int)int{return slices.CompareFunc(a,b,f)}
func EqualOther(a []int,b []string,f func(int,string)bool)bool{return slices.EqualFunc(a,b,f)}
func Select(a []int,f func(int)bool)(int,bool){return slices.IndexFunc(a,f),slices.ContainsFunc(a,f)}
func Delete(a []int,f func(int)bool)[]int{return slices.DeleteFunc(a,f)}
func Compact(a []int,f func(int,int)bool)[]int{return slices.CompactFunc(a,f)}
func Copy(a M,b N){maps.Copy(a,b)}
func MapEqual(a M,b N)bool{return maps.Equal(a,b)}
func MapEqualOther(a M,b map[string]string,f func(int,string)bool)bool{return maps.EqualFunc(a,b,f)}
func MapDelete(a M,f func(string,int)bool){maps.DeleteFunc(a,f)}
func Cmp(a,b int)int{return cmp.Compare[int](a,b)}
func ClearAny(a []any){clear(a)}
`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"slices";"maps";"math";"math/rand";"strconv")
func TestDifferential(t *testing.T){
 rng:=rand.New(rand.NewSource(42));for trial:=0;trial<3000;trial++{n:=rng.Intn(20);capn:=n+rng.Intn(20);orig:=make([]int,capn);for k:=range orig{orig[k]=rng.Intn(20)-10};a,b:=slices.Clone(orig),slices.Clone(orig);i:=rng.Intn(n+1);j:=i+rng.Intn(n-i+1);lo:=rng.Intn(capn+1);hi:=lo+rng.Intn(capn-lo+1);x,y:=Insert(a[:n:capn],i,a[lo:hi]),slices.Insert(b[:n:capn],i,b[lo:hi]...);if !slices.Equal(x,y)||!slices.Equal(a,b){t.Fatal("insert",trial,x,y,a,b)}
 a,b=slices.Clone(orig),slices.Clone(orig);x,y=Replace(a[:n:capn],i,j,a[lo:hi]),slices.Replace(b[:n:capn],i,j,b[lo:hi]...);if !slices.Equal(x,y)||!slices.Equal(a,b){t.Fatal("replace",trial,x,y,a,b)}
 a,b=slices.Clone(orig),slices.Clone(orig);a=a[:n:capn];b=b[:n:capn];g:=rng.Intn(30);x,y=Grow(a,g),slices.Grow(b,g);if !slices.Equal(x,y)||cap(x)<len(x)+g||cap(Clip(x))!=len(x){t.Fatal("grow",trial)}
 pred:=func(v int)bool{return v%3==0};a,b=slices.Clone(orig),slices.Clone(orig);x,y=Delete(a,pred),slices.DeleteFunc(b,pred);if !slices.Equal(x,y)||!slices.Equal(a,b){t.Fatal("delete",trial)}
 eq:=func(x,y int)bool{return x%3==y%3};a,b=slices.Clone(orig),slices.Clone(orig);x,y=Compact(a,eq),slices.CompactFunc(b,eq);if !slices.Equal(x,y)||!slices.Equal(a,b){t.Fatal("compact",trial)}
 k,yes:=Select(orig,pred);if k!=slices.IndexFunc(orig,pred)||yes!=slices.ContainsFunc(orig,pred){t.Fatal("predicate",trial)}
 if CompareInt(x,y)!=slices.Compare(x,y)||Equal(A(x),B(y))!=slices.Equal(x,y){t.Fatal("comparison",trial)}
 }
 for _,a:=range []float64{math.NaN(),math.Inf(-1),math.Inf(1),-2,0,2}{for _,b:=range []float64{math.NaN(),math.Inf(-1),math.Inf(1),-2,0,2}{if Compare([]float64{a},[]float64{b})!=slices.Compare([]float64{a},[]float64{b}){t.Fatal(a,b)}}}
 a,b:=M{"a":1,"b":2},N{"a":3,"c":4};Copy(a,b);if !MapEqual(a,N{"a":3,"b":2,"c":4}){t.Fatal(a)};MapDelete(a,func(k string,v int)bool{return v%2==0});if !maps.Equal(a,M{"a":3}){t.Fatal(a)}
 if !MapEqualOther(a,map[string]string{"a":"3"},func(x int,y string)bool{return strconv.Itoa(x)==y})||!EqualOther([]int{2},[]string{"2"},func(x int,y string)bool{return strconv.Itoa(x)==y})||CompareOther([]int{2},[]string{"3"},func(x int,y string)int{return x-3})!=-1||Cmp(1,2)!=-1||CloneNil()!=nil{t.Fatal("concrete types")};v:=[]any{1,"x"};ClearAny(v);if v[0]!=nil||v[1]!=nil{t.Fatal(v)}
}`)
}

func TestV06FormattingDifferential(t *testing.T) {
	r := one(t, `package p
import("fmt";s "strconv")
func F(x float64,y float32,v string,c int64)string{return fmt.Sprintf("%.3f|%010.3f|%.5e|%g|%G|%F|%v|%.3s|%.2q|%08q|%c|%v",x,x,x,x,y,y,y,v,v,v,c,s.Itoa(1))}
func G(v float64)string{return fmt.Sprintf("%08.2f",v)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"fmt";"math";"math/rand")
func TestFmt(t *testing.T){r:=rand.New(rand.NewSource(52));for i:=0;i<2000;i++{x:=math.Float64frombits(r.Uint64());y:=math.Float32frombits(r.Uint32());if i<5{x=[]float64{math.NaN(),math.Inf(1),math.Inf(-1),math.Copysign(0,-1),0}[i]};v:=[]string{"a世界", "\xff\xfe", "", "😀quote\"", "hello"}[i%5];c:=int64(r.Intn(0x120000))-100;if i==0{c=1<<40};want:=fmt.Sprintf("%.3f|%010.3f|%.5e|%g|%G|%F|%v|%.3s|%.2q|%08q|%c|%v",x,x,x,x,y,y,y,v,v,v,c,"1");if got:=F(x,y,v,c);got!=want{t.Fatalf("case %d: %q != %q",i,got,want)};if G(x)!=fmt.Sprintf("%08.2f",x){t.Fatal(x,G(x))}}}`)
	r = one(t, `package p;import "fmt";func F(x float64)string{return fmt.Sprintf("%.2f",x)}`)
	if r.Errors != 0 || !strings.Contains(get(r, "main.gno"), `"strconv"`) {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestF(t *testing.T){if F(1.25)!="1.25"{t.Fatal(F(1.25))}}`)
}

// Each fixture is a trusted, checked-in program with independent assertions.
// A Go pass is not equivalent to GnoVM validation; scripts/qa-matrix.sh does that.
func TestV06Matrix(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "matrix")
	dirs, e := os.ReadDir(root)
	if e != nil {
		t.Fatal(e)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		t.Run(d.Name(), func(t *testing.T) {
			var files []File
			entries, e := os.ReadDir(filepath.Join(root, d.Name()))
			if e != nil {
				t.Fatal(e)
			}
			for _, f := range entries {
				if !strings.HasSuffix(f.Name(), ".go") {
					continue
				}
				b, e := os.ReadFile(filepath.Join(root, d.Name(), f.Name()))
				if e != nil {
					t.Fatal(e)
				}
				files = append(files, File{f.Name(), string(b)})
			}
			r, e := Convert(Request{Files: files, ClosedWorld: true})
			if e != nil || r.Errors != 0 {
				t.Fatal(e, r.Diagnostics)
			}
			out := map[string]string{}
			for _, f := range r.Files {
				if strings.HasSuffix(f.Name, ".gno") {
					out[strings.TrimSuffix(f.Name, ".gno")+".go"] = f.Content
				}
			}
			runTrusted(t, out, "package matrix")
		})
	}
}

func TestV06StateMutations(t *testing.T) {
	for _, src := range []string{
		`package p;import "slices";var data=[]int{2,1};func F(){slices.Sort(data)}`,
		`package p;import "slices";var data=[]int{2,1};func F(){slices.Reverse[[]int,int](data)}`,
		`package p;import "maps";var data=map[string]int{};func F(){maps.Copy(data,map[string]int{"x":1})}`,
		`package p;var data=make([]int,0,2);func F(){_ = append(data,1)}`,
		`package p;var i int;func F(){for i=range 4{}}`,
	} {
		t.Run(src, func(t *testing.T) {
			r := one(t, src)
			if r.Architecture != "realm" || r.Errors != 0 {
				t.Fatal(r.Diagnostics, r.Architecture)
			}
			r, e := Convert(Request{Architecture: "pure", Files: []File{{"main.go", src}}})
			if e != nil || !hasRule(r, "GLOBAL_STATE", "error") {
				t.Fatal(e, r.Diagnostics)
			}
		})
	}
}
func TestV06NegativeMatrix(t *testing.T) {
	cases := map[string]string{
		"dynamic-format":          `import "fmt";func F(s string,n int)string{return fmt.Sprintf(s,n)}`,
		"wrap-error":              `import "fmt";func F(e,error2 error)error{return fmt.Errorf("%w %w",e,error2)}`,
		"channel":                 `func F()chan int{return make(chan int)}`,
		"go":                      `func F(){go F()}`,
		"network":                 `import "net/http";var F=http.Get`,
		"os":                      `import "os";var F=os.Open`,
		"reflect":                 `import "reflect";var F=reflect.TypeOf`,
		"big-int":                 `import "math/big";func F()*big.Int{return big.NewInt(2)}`,
		"float-map-clear":         `func F(m map[float64]int){clear(m)}`,
		"unresolved-generic":      `func F[T any](x T)T{return x}`,
		"iterator-return":         `func F(s func(func(int)bool))int{for x:=range s{return x};return 0}`,
		"iterator-defer":          `func F(s func(func(int)bool)){for range s{defer F(s)}}`,
		"complex":                 `var F complex128`,
		"unsupported-json-result": `import "encoding/json";func F(b []byte)(interface{},error){var s interface{};e:=json.Unmarshal(b,&s);return s,e}`,
		"dynamic-slices-value":    `import "slices";var F=slices.All[[]int,int]`,
		"unsupported-binary":      `import "encoding/binary";var F=binary.Read`,
		"unsupported-allocs":      `import "testing";var F=testing.AllocsPerRun`,
		"sleep":                   `import "time";func F(){time.Sleep(1)}`,
	}
	for n, src := range cases {
		t.Run(n, func(t *testing.T) {
			r := one(t, "package p\n"+src)
			if r.Errors == 0 {
				t.Fatal("unsupported code unexpectedly accepted", get(r, "main.gno"), r.Diagnostics)
			}
		})
	}
}

func TestV06FloatMinMax(t *testing.T) {
	r := one(t, `package p
 type Price float64
 const C=min(0.25,0.5)
 const D=max(-0.5,-0.25)
 func F(a,b,c float64)(float64,float64){return min(a,b,c),max(a,b,c)}
 func G(a,b float32)(float32,float32){return min(a,b),max(a,b)}
 func H(a,b Price)Price{return min(a,b)}
 func Single(a float64)float64{return min(a)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
 import("testing";"math")
 func TestFloat(t *testing.T){if C!=0.25||D!=-0.25||H(3,2)!=2||Single(7)!=7{t.Fatal(C,D)};xs:=[]float64{math.NaN(),math.Inf(-1),math.Inf(1),-10,0,math.Copysign(0,-1),10};eq:=func(a,b float64)bool{return math.IsNaN(a)&&math.IsNaN(b)||math.Float64bits(a)==math.Float64bits(b)};for _,a:=range xs{for _,b:=range xs{for _,c:=range xs{x,y:=F(a,b,c);if !eq(x,min(a,b,c))||!eq(y,max(a,b,c)){t.Fatal(a,b,c,x,y)};u,v:=G(float32(a),float32(b));if !eq(float64(u),float64(min(float32(a),float32(b))))||!eq(float64(v),float64(max(float32(a),float32(b)))){t.Fatal(a,b,u,v)}}}}}`)
}
