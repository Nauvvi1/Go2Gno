package converter

import (
	"encoding/json"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

func TestV14JSONHostProfile(t *testing.T) {
	b, _ := json.Marshal(string([]byte{0xff}))
	if jsonLiteralReplacement != (string(b) == "\"\ufffd\"") {
		t.Fatal("wrong host quote profile")
	}
	for _, modern := range []bool{false, true} {
		s := jsonProfileWire(jsonWireV09, modern)
		if strings.Contains(s, `out=append(out,[]byte(string(rune(0xfffd)))...);i++;continue`) != modern {
			t.Fatal("quote profile not selected")
		}
	}
	p := types.NewPackage("encoding/json/jsontext", "jsontext")
	o := types.NewTypeName(token.NoPos, p, "Value", nil)
	n := types.NewNamed(o, types.NewSlice(types.Typ[types.Byte]), nil)
	if jsonNamedKind(n) != "RawMessage" {
		t.Fatal("modern alias not recognized")
	}
	r := one(t, `package main;import "encoding/json";func main(){};func Quote(s string)([]byte,error){return json.Marshal(s)};func Decode(b []byte)(any,error){var v any;e:=json.Unmarshal(b,&v);return v,e};func Raw()([]byte,error){return json.Marshal(map[string]json.RawMessage{"a":json.RawMessage("{\"x\":2}")})}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package main;import("testing";"encoding/json";"bytes";"reflect");func TestDiff(t *testing.T){for _,s:=range []string{string([]byte{255,97}),string([]byte{0xe2,0x82}),"\ufffd","hello<>&","\u2028"}{a,e:=Quote(s);b,f:=json.Marshal(s);if e!=nil||f!=nil||!bytes.Equal(a,b){t.Fatal(a,b,e,f)}};for _,s:=range []string{"1e999","-1e999","[1,1e999,3]","{\"a\":1e999,\"b\":2}","123","null","[true,null]"}{a,e:=Decode([]byte(s));var b any;f:=json.Unmarshal([]byte(s),&b);if (e==nil)!=(f==nil)||!reflect.DeepEqual(a,b){t.Fatal(s,a,b,e,f)}};a,e:=Raw();b,f:=json.Marshal(map[string]json.RawMessage{"a":json.RawMessage("{\"x\":2}")});if e!=nil||f!=nil||!bytes.Equal(a,b){t.Fatal(a,b,e,f)}}`)
}
func TestV14CrossPackageState(t *testing.T) {
	goMod := File{"go.mod", "module example.invalid/stress\n\ngo 1.23\n"}
	lib := File{"lib/lib.go", `package lib;var Values=map[string]int{"a":1};func Get()map[string]int{return Values}`}
	main := File{"main.go", `package main;import "example.invalid/stress/lib";func main(){m:=lib.Get();m["a"]=3;if lib.Values["a"]!=3{panic("state mismatch")}}`}
	r, e := Convert(Request{Files: []File{goMod, lib, main}})
	if e != nil || r.Errors != 0 || !hasRule(r, "STATE_LOCALIZED", "change") {
		t.Fatal(e, r.Diagnostics)
	}
	runV07Project(t, r, map[string]string{"behavior_test.go": `package main;import "testing";func TestMainBehavior(t *testing.T){main()}`})
	// A library with a second observer cannot be localized without an explicit
	// state/API refactor. Reject it instead of emitting a known Gno panic.
	lib.Content += `;func Other()int{return Values["a"]}`
	r, e = Convert(Request{Files: []File{goMod, lib, main}})
	if e != nil || !hasRule(r, "CROSS_PACKAGE_STATE", "error") {
		t.Fatal(e, r.Diagnostics)
	}
	read := File{"main.go", `package main;import "example.invalid/stress/lib";func main(){_ = lib.Get()["a"]}`}
	r, e = Convert(Request{Files: []File{goMod, lib, read}})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics)
	}
	fresh := File{"lib/lib.go", `package lib;func Get()map[string]int{return map[string]int{"a":1}}`}
	mutate := File{"main.go", `package main;import "example.invalid/stress/lib";func main(){m:=lib.Get();m["a"]=3}`}
	r, e = Convert(Request{Files: []File{goMod, fresh, mutate}})
	if e != nil || r.Errors != 0 || hasRule(r, "STATE_LOCALIZED", "change") {
		t.Fatal(e, r.Diagnostics)
	}
}
func TestV14NewRuntimeMigration(t *testing.T) {
	programs := []struct{ name, src string }{
		{"Float", `package main;import "math/big";func main(){x:=new(big.Float).SetPrec(100).SetInt64(2);x.Sqrt(x);if x.Text('f',20)!="1.41421356237309504880"{panic("sqrt")}}`},
		{"gzip", `package main;import("compress/gzip";"bytes";"io");func main(){var b bytes.Buffer;w:=gzip.NewWriter(&b);_,e:=w.Write([]byte("hello world"));if e!=nil||w.Close()!=nil{panic("write")};r,e:=gzip.NewReader(&b);if e!=nil{panic(e)};x,e:=io.ReadAll(r);if string(x)!="hello world"||e!=nil{panic("read")}}`},
		{"template", `package main;import("text/template";"bytes");func main(){t:=template.Must(template.New("x").Parse("{{range .}}[{{.}}]{{else}}empty{{end}}"));var b bytes.Buffer;if e:=t.Execute(&b,[]int{1,2,3});e!=nil||b.String()!="[1][2][3]"{panic("template")}}`},
	}
	for _, p := range programs {
		t.Run(p.name, func(t *testing.T) {
			r := one(t, p.src)
			if r.Errors != 0 {
				t.Fatal(r.Diagnostics)
			}
			runV07Project(t, r, map[string]string{"behavior_test.go": `package main;import "testing";func TestMainBehavior(t *testing.T){main()}`})
		})
	}
	for _, src := range []string{`package main;import "text/template";func main(){_,_=template.New("x").Parse("{{.Name}}")}`, `package main;import "math/big";func main(){_ = big.NewFloat(2).Text('g',10)}`, `package main;import "text/template";func main(){s:="{{.}}";_,_=template.New("x").Parse(s)}`} {
		r := one(t, src)
		if r.Errors == 0 {
			t.Fatal("unsupported profile accepted", src)
		}
	}
}
