package converter

import "testing"

func TestV13IteratorCallbacks(t *testing.T) {
	r := one(t, `package p;import("slices";"maps");func F(a []int)[]int{return slices.Collect(slices.Values(a))};func K(m map[string]int)[]string{return slices.Sorted(maps.Keys(m))};func A(a []int)int{n:=0;for i,v:=range slices.All(a){n+=i+v;if i==1{break}};return n}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"slices";"maps";"reflect");func TestDiff(t *testing.T){for n:=0;n<100;n++{a:=make([]int,n);m:=map[string]int{"b":n,"a":n};for i:=range a{a[i]=i-n};if !reflect.DeepEqual(F(a),slices.Collect(slices.Values(a)))||!reflect.DeepEqual(K(m),slices.Sorted(maps.Keys(m))){t.Fatal(n)};sum:=0;for i,v:=range slices.All(a){sum+=i+v;if i==1{break}};if A(a)!=sum{t.Fatal(n)}}}`)
}

func TestV13ObservedJSON(t *testing.T) {
	r := one(t, `package main;import("encoding/json";"bytes");type R struct{N int};func main(){};func F(b []byte)(int,bool,bool){r:=&R{1};var v any=r;err:=json.Unmarshal(b,&v);return r.N,err==nil,v==r};func G(b []byte)(any,error){var v any=R{};err:=json.Unmarshal(b,&v);return v,err};func S(r R)(R,error){var b bytes.Buffer;err:=json.NewEncoder(&b).Encode(r);if err!=nil{return R{},err};var x R;err=json.NewDecoder(&b).Decode(&x);return x,err}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics, get(r, "main.gno"))
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package main;import("testing";"encoding/json";"reflect";"fmt");func TestDiff(t *testing.T){for i:=-100;i<100;i++{b:=[]byte(fmt.Sprintf("{\"N\":%d}",i));n,ok,same:=F(b);if n!=i||!ok||!same{t.Fatal(n,ok,same)};var v any=R{};e:=json.Unmarshal(b,&v);w,f:=G(b);if e!=nil||f!=nil||!reflect.DeepEqual(v,w){t.Fatal(v,w,e,f)};r,e:=S(R{i});if e!=nil||r.N!=i{t.Fatal(r,e)}}}`)
}

func TestV13FormatFlags(t *testing.T) {
	r := one(t, `package p;import "fmt";func F(n int)string{return fmt.Sprintf("%#06x|%+08d|% 6d",n,n,n)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"fmt");func TestDiff(t *testing.T){for i:=-1000;i<=1000;i++{if a,b:=F(i),fmt.Sprintf("%#06x|%+08d|% 6d",i,i,i);a!=b{t.Fatal(i,a,b)}}}`)
}
