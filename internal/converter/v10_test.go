package converter

import (
	"context"
	"strings"
	"testing"
)

func TestV10StateAliases(t *testing.T) {
	cases := map[string]string{
		"map":     `var g=map[string]int{};func F(){x:=g;x["a"]=1}`,
		"slice":   `var g=[]int{1};func F(){x:=g;x[0]++}`,
		"return":  `var g=[]int{1};func get()[]int{return g};func F(){get()[0]=2}`,
		"closure": `var n int;var inc=func(){n++};func F(){inc()}`,
		"cross":   `var g=[]int{1};func change(x []int){x[0]++};func F(){change(g)}`,
		"chain":   `var g=[]int{1};func a(x []int){b(x)};func b(x []int){x[0]++};func F(){a(g)}`,
		"pointer": `var n int;func F(){p:=&n;*p=2}`,
		"delete":  `var g=map[int]int{1:2};func F(){x:=g;delete(x,1)}`,
	}
	for n, body := range cases {
		t.Run(n, func(t *testing.T) {
			for _, mode := range []string{"auto", "pure"} {
				r, e := Convert(Request{Architecture: mode, Files: []File{{"main.go", "package p;" + body}}})
				if e != nil {
					t.Fatal(e)
				}
				if mode == "auto" && (r.Architecture != "realm" || r.Errors != 0) || mode == "pure" && !hasRule(r, "GLOBAL_STATE", "error") {
					t.Fatal(r.Architecture, r.Diagnostics)
				}
			}
		})
	}
	for _, src := range []string{`var n int;func F()int{x:=n;x++;return x}`, `var a=[]int{1};func F()int{x:=a;return x[0]}`, `var a=[]int{1};func F(){x:=a;x=[]int{2};_ = x}`, `var a=[]int{1};func F()int{return read(a)};func read(v []int)int{return v[0]}`} {
		r := one(t, "package p;"+src)
		if r.Architecture != "pure" || r.Errors != 0 {
			t.Fatal(r.Diagnostics)
		}
	}
}
func TestV10JSONDifferential(t *testing.T) {
	r := one(t, `package p
import "encoding/json"
type Byte uint8
type Bytes []Byte
type Key int16
type Record struct{Raw Bytes;Map map[Key]string;Unsigned map[uint64]int;Next *Record}
func Encode(v *Record)([]byte,error){return json.Marshal(v)}
func Decode(b []byte,v **Record)error{return json.Unmarshal(b,v)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"encoding/json";"reflect";"math/rand";"bytes")
func TestJSON(t *testing.T){rng:=rand.New(rand.NewSource(1010));for i:=0;i<1000;i++{raw:=make(Bytes,rng.Intn(32));for j:=range raw{raw[j]=Byte(rng.Intn(256))};v:=&Record{Raw:raw,Map:map[Key]string{Key(i):"x",Key(-i-1):"y",10:"ten",2:"two"},Unsigned:map[uint64]int{rng.Uint64():i,2:4,10:5}};if i%3==0{v.Next=&Record{Raw:Bytes{1,2,3},Next:&Record{}}};a,e:=json.Marshal(v);b,f:=Encode(v);if e!=nil||f!=nil||!bytes.Equal(a,b){t.Fatalf("%d %s %s %v %v",i,a,b,e,f)};var x,y *Record;e=json.Unmarshal(a,&x);f=Decode(a,&y);if e!=nil||f!=nil||!reflect.DeepEqual(x,y){t.Fatalf("decode %d: %#v %#v %v %v",i,x,y,e,f)}};x:=&Record{};x.Next=x;if _,e:=Encode(x);e==nil{t.Fatal("cycle accepted")};for _,s:=range []string{"null", "{\"Raw\":\"AQID\"}","{\"Raw\":[1,2,255]}","{\"Map\":{\"-12\":\"a\",\"3\":\"b\"}}","{\"Map\":{\"99999\":\"bad\"}}"}{var a,b *Record;e:=json.Unmarshal([]byte(s),&a);f:=Decode([]byte(s),&b);if (e!=nil)!=(f!=nil)||!reflect.DeepEqual(a,b){t.Fatalf("%s: %v %v %#v %#v",s,e,f,a,b)}}}
`)
}
func TestV10ErrorWrap(t *testing.T) {
	r := one(t, `package p;import("fmt";"errors");type E struct{Text string};func(e *E)Error()string{return e.Text};type NilOK struct{};func(e *NilOK)Error()string{return "nil-safe"};func Wrap(e *E)error{return fmt.Errorf("wrap: %w",e)};func WrapSafe(e *NilOK)error{return fmt.Errorf("wrap: %w",e)};func Join(es ...error)error{return errors.Join(es...)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"fmt";"errors");func TestWrap(t *testing.T){for _,e:=range []*E{nil,&E{"x"}}{a,b:=fmt.Errorf("wrap: %w",e),Wrap(e);if a.Error()!=b.Error()||errors.Unwrap(a)!=errors.Unwrap(b){t.Fatal(a,b)}};if WrapSafe(nil).Error()!=fmt.Errorf("wrap: %w",(*NilOK)(nil)).Error(){t.Fatal("nil safe")};a,b:=errors.New("a"),errors.New("b");j:=Join(nil,a,b,nil);if j.Error()!="a\nb"||!errors.Is(j,a)||!errors.Is(j,b)||Join(nil,nil)!=nil{t.Fatal(j)}}`)
}
func TestV10Varint(t *testing.T) {
	r := one(t, `package p;import "encoding/binary";func A(b []byte,v uint64)[]byte{return binary.AppendUvarint(b,v)};func B(b []byte,v int64)[]byte{return binary.AppendVarint(b,v)};func U(b []byte)(uint64,int){return binary.Uvarint(b)};func V(b []byte)(int64,int){return binary.Varint(b)};func P(b []byte,v uint64)int{return binary.PutUvarint(b,v)};func Q(b []byte,v int64)int{return binary.PutVarint(b,v)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"encoding/binary";"math/rand";"bytes");func TestVarint(t *testing.T){rng:=rand.New(rand.NewSource(1010));for i:=0;i<4000;i++{v:=rng.Uint64();a,b:=binary.AppendUvarint([]byte{9},v),A([]byte{9},v);if !bytes.Equal(a,b){t.Fatal(i)};c,d:=binary.AppendVarint(nil,int64(v)),B(nil,int64(v));if !bytes.Equal(c,d){t.Fatal(i)};var p,q [10]byte;if P(p[:],v)!=binary.PutUvarint(q[:],v)||p!=q{t.Fatal(i)};if Q(p[:],int64(v))!=binary.PutVarint(q[:],int64(v))||p!=q{t.Fatal(i)};raw:=make([]byte,rng.Intn(16));rng.Read(raw);for _,x:=range [][]byte{raw,a[1:],c}{u,n:=U(x);w,m:=binary.Uvarint(x);if u!=w||n!=m{t.Fatal(i)};s,k:=V(x);z,l:=binary.Varint(x);if s!=z||k!=l{t.Fatal(i)}}}}`)
}
func TestV10Dot(t *testing.T) {
	r := one(t, `package p;import . "strings";func F(s string)string{return TrimSpace(s)+ToUpper(s)}`)
	if r.Errors != 0 || !hasRule(r, "DOT_IMPORT_QUALIFIED", "change") || strings.Contains(get(r, "main.gno"), `import .`) {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestF(t *testing.T){if F(" a ")!="a A "{t.Fatal(F(" a "))}}`)
}
func TestV10BlockedOutputCheck(t *testing.T) {
	r := Result{Errors: 1, Files: []File{{"main.gno", "package p;func F(){missing()}"}}}
	postcheck(context.Background(), &r, map[string]string{".": "gno.land/p/demo/p"})
	if !hasRule(r, "OUTPUT_DRAFT_GO_TYPE", "warning") {
		t.Fatal(r.Diagnostics)
	}
}
func TestV10PEMMigration(t *testing.T) {
	r := one(t, `package p;import "encoding/pem";func F()bool{b:=pem.EncodeToMemory(&pem.Block{Type:"TEST",Bytes:[]byte{1,2,3},Headers:map[string]string{"Z":"1","A":"2"}});x,rest:=pem.Decode(b);return x!=nil&&len(rest)==0&&x.Type=="TEST"&&len(x.Bytes)==3&&x.Headers["A"]=="2"}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runV07Project(t, r, map[string]string{"main_test.go": `package p;import "testing";func TestF(t *testing.T){if !F(){t.Fatal("pem")}}`})
}

func TestV10QuotedJSON(t *testing.T) {
	r := one(t, "package p;import \"encoding/json\";type R struct{N int `json:\",string\"`;S string `json:\",string\"`;B bool `json:\",string\"`;F float64 `json:\",string\"`;P *int `json:\",string\"`};func E(r R)([]byte,error){return json.Marshal(r)};func D(b []byte,r *R)error{return json.Unmarshal(b,r)}")
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"encoding/json";"bytes";"reflect");func TestQuoted(t *testing.T){for i:=0;i<100;i++{v:=R{N:-i,S:"a<>&\u2028\"\\\n",B:i%2==0,F:float64(i)/3};if i%3==0{v.P=&i};a,e:=json.Marshal(v);b,f:=E(v);if e!=nil||f!=nil||!bytes.Equal(a,b){t.Fatalf("%s != %s %v %v",a,b,e,f)};var x,y R;e=json.Unmarshal(a,&x);f=D(a,&y);if e!=nil||f!=nil||!reflect.DeepEqual(x,y){t.Fatalf("decode %v %v",x,y)}}}`)
}
func TestV10CryptoMigration(t *testing.T) {
	r := one(t, `package p;import("crypto/sha256";"crypto/sha512";"crypto/hmac";"encoding/hex");func F()(string,string,string){a:=sha256.New();a.Write([]byte("abc"));b:=sha512.Sum512([]byte("abc"));h:=hmac.New(sha256.New,[]byte("key"));h.Write([]byte("abc"));return hex.EncodeToString(a.Sum(nil)),hex.EncodeToString(b[:]),hex.EncodeToString(h.Sum(nil))}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runV07Project(t, r, map[string]string{"main_test.go": `package p;import "testing";func TestF(t *testing.T){a,b,c:=F();if a!="ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"||b!="ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f"||c!="9c196e32dc0175f86f4b1cb89289d6619de6bee699e4c378e68309ed97a1a6ab"{t.Fatal(a,b,c)}}`})
}

func TestV10GenericAnonymousInterface(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package demo
 type Box[T any]struct{V T}
 func(b Box[T]) Get()T{return b.V}
 func id[T any](v T)T{return v}
 func extract[T any](v Box[T])T{var x interface{Get()T}=v;return id(x).Get()}
 func F()int{return extract(Box[int]{7})}`}}})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics)
	}
	runV07Project(t, r, map[string]string{"main_test.go": `package demo;import "testing";func TestF(t *testing.T){if F()!=7{t.Fatal(F())}}`})
}
func TestV10GenericEmbedded(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package demo;type A struct{N int};func id[T any](v T)T{return v};func F()int{return id(struct{A}{A{7}}).N}`}}})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics)
	}
	runV07Project(t, r, map[string]string{"main_test.go": `package demo;import "testing";func TestF(t *testing.T){if F()!=7{t.Fatal(F())}}`})
}
func TestV10GenericBundledDependency(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"go.mod", "module example.com/project\ngo 1.23"}, {"model/model.go", `package model;type Item struct{N int}`}, {"util/util.go", `package util;import "example.com/project/model";var _ model.Item;func Id[T any](v T)T{return v}`}, {"main.go", `package demo;import("example.com/project/model";"example.com/project/util");func F()int{return util.Id(model.Item{N:8}).N}`}}})
	if e != nil || r.Errors != 0 {
		t.Fatal(e, r.Diagnostics)
	}
	runV07Project(t, r, map[string]string{"main_test.go": `package demo;import "testing";func TestF(t *testing.T){if F()!=8{t.Fatal(F())}}`})
}

func TestV10MultiWrap(t *testing.T) {
	r := one(t, `package p;import "fmt";func W(a,b error)error{return fmt.Errorf("a=%w b=%w 100%%",a,b)}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"errors";"fmt");func TestMulti(t *testing.T){a,b:=errors.New("a"),errors.New("b");for _,p:=range [][2]error{{a,b},{nil,b},{a,nil},{nil,nil},{a,a}}{x,y:=fmt.Errorf("a=%w b=%w 100%%",p[0],p[1]),W(p[0],p[1]);if x.Error()!=y.Error()||errors.Is(x,a)!=errors.Is(y,a)||errors.Is(x,b)!=errors.Is(y,b){t.Fatal(x,y)};u,v:=x.(interface{Unwrap()[]error}).Unwrap(),y.(interface{Unwrap()[]error}).Unwrap();if len(u)!=len(v){t.Fatal(u,v)};for i:=range u{if u[i]!=v[i]{t.Fatal(u,v)}}}}`)
}
