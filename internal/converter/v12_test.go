package converter

import (
	"strings"
	"testing"
)

func TestV12ArrayConversions(t *testing.T) {
	r := one(t, `package p;type A [3]int;func F(a []int)A{return A(a)}`)
	if r.Errors != 0 || !hasRule(r, "SLICE_ARRAY_VALUE", "change") {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestCopy(t *testing.T){s:=[]int{1,2,3};a:=F(s);s[0]=4;if a[0]!=1{t.Fatal(a)};defer func(){if recover()==nil{t.Fatal("expected panic")}}();F(s[:2])}`)
	r = one(t, `package p;func F(a []int)*[2]int{return (*[2]int)(a)}`)
	if !hasRule(r, "SLICE_ARRAY_POINTER", "error") {
		t.Fatal(r.Diagnostics)
	}
}
func TestV12ExecutableScope(t *testing.T) {
	r := one(t, `package main;import("fmt";"math/big");func Sum[T ~int|~int64](a,b T)T{return a+b};func main(){fmt.Println(Sum(2,3),big.NewInt(2).Int64())}`)
	if r.Errors != 0 || !hasRule(r, "EXECUTABLE_SCOPE", "warning") || strings.Contains(get(r, "main.gno"), `"fmt"`) {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	r = one(t, `package p;func Sum[T ~int|~int64](a,b T)T{return a+b};func F()int{return Sum(2,3)}`)
	if r.Errors == 0 {
		t.Fatal("public library generic silently specialized", r.Diagnostics)
	}
}
func TestV12FmtDifferential(t *testing.T) {
	r := one(t, `package p
import("fmt";"errors")
type Child struct{N int;S string};type Row struct{Child Child;Values []int};type E struct{Text string};func(e *E)Error()string{return e.Text};type Number int;func(n Number)String()string{return fmt.Sprintf("n=%d",int(n))}
func F(v Row,n int,s string)(string,string,string,string){return fmt.Sprintf("%+v",v),fmt.Sprint(v,n,s,nil),fmt.Sprintln(v,n,s,nil),fmt.Sprintf("%v/%+v",Number(n),nil)}
func W(n int,e error)error{return fmt.Errorf("code %d: %w",n,e)}
func W2(n int,a,b error)error{return fmt.Errorf("%d: %w / %w",n,a,b)}
func S(e error)string{return fmt.Sprint(e)}
func P(){fmt.Println("hi", []int{1,2});fmt.Printf("%+v\n",Row{});fmt.Print("x");fmt.Println()}
var _=errors.New`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"fmt";"errors");func TestDiff(t *testing.T){for i:=-100;i<100;i++{v:=Row{Child{N:i,S:"世界"},[]int{i,-i}};a,b,c,d:=F(v,i,"x");if a!=fmt.Sprintf("%+v",v)||b!=fmt.Sprint(v,i,"x",nil)||c!=fmt.Sprintln(v,i,"x",nil)||d!=fmt.Sprintf("%v/%+v",Number(i),nil){t.Fatal(a,b,c,d)};for _,e:=range []error{nil,errors.New("bad"),(*E)(nil),&E{"ok"}}{x,y:=fmt.Errorf("code %d: %w",i,e),W(i,e);if x.Error()!=y.Error()||errors.Is(x,e)!=errors.Is(y,e)||S(e)!=fmt.Sprint(e){t.Fatal(x,y,S(e))}};x,y:=errors.New("a"),errors.New("b");z:=W2(i,x,y);if z.Error()!=fmt.Errorf("%d: %w / %w",i,x,y).Error()||!errors.Is(z,x)||!errors.Is(z,y){t.Fatal(z)}};P()}`)
}
func TestV12DynamicJSON(t *testing.T) {
	r := one(t, `package p;import "encoding/json";func E(m map[string]interface{})([]byte,error){return json.Marshal(m)};func D(b []byte,v *interface{})error{return json.Unmarshal(b,v)};type T struct{N int}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"encoding/json";"reflect";"math");func TestDiff(t *testing.T){for i:=0;i<500;i++{m:=map[string]interface{}{"int":i,"nested":[]interface{}{nil,true,float64(i)/3,map[string]interface{}{"a":"世界"}},"bytes":[]byte{0,255,byte(i)},"strings":[]string{"a","b"},"ints":[]int{i,-i}};a,e:=json.Marshal(m);b,f:=E(m);if e!=nil||f!=nil||string(a)!=string(b){t.Fatal(string(a),string(b),e,f)};var x,y interface{};e=json.Unmarshal(a,&x);f=D(a,&y);if e!=nil||f!=nil||!reflect.DeepEqual(x,y){t.Fatal(x,y,e,f)}};for _,v:=range []interface{}{T{1},math.NaN(),make(chan int)}{if _,e:=E(map[string]interface{}{"v":v});e==nil{t.Fatal("unsupported value accepted",v)}};m:=map[string]interface{}{};m["cycle"]=m;if _,e:=E(m);e==nil{t.Fatal("cycle accepted")}}`)
}

func TestV12ImmediateArrayCopy(t *testing.T) {
	r := one(t, `package p;func F(a []int)[2]int{return *(*[2]int)(a)};func Z(a []int)[0]int{return *(*[0]int)(a)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestCopy(t *testing.T){a:=[]int{1,2};b:=F(a);a[0]=3;if b[0]!=1{t.Fatal(b)};_ = Z([]int{});defer func(){if recover()==nil{t.Fatal("nil pointer expected")}}();Z(nil)}`)
}

func TestV12CompactImportGroups(t *testing.T) {
	r := one(t, `package main;import("fmt";"sort";"slices";"maps");func main(){a:=[]int{3,1};b:=slices.Clone(a);sort.Ints(b);fmt.Println(b,maps.Clone(map[string]int{"a":1}))}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	validGo(t, get(r, "main.gno"))
	for _, p := range []string{`"fmt"`, `"slices"`, `"maps"`} {
		if strings.Contains(get(r, "main.gno"), p) {
			t.Fatal("retained import", p)
		}
	}
}
func TestV12ArrayNoEvaluation(t *testing.T) {
	r := one(t, `package p;func F(a []int)int{return len([3]int(a))}`)
	if !hasRule(r, "ARRAY_CONST_CONTEXT", "error") {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
}
func TestV12PrintReturnValues(t *testing.T) {
	r := one(t, `package p;import "fmt";func F()(int,error){return fmt.Println("x")}`)
	if r.Errors == 0 {
		t.Fatal("print return ABI silently changed")
	}
}
