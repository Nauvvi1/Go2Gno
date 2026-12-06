package converter

import (
	"strings"
	"testing"
)

func TestV09JSONDifferential(t *testing.T) {
	r := one(t, `package p
import "encoding/json"
type Key string
type Child struct{ A int; Text string `+"`json:\"$NAME\"`"+` }
type Record struct{ Name string `+"`json:\"name\"`"+`; Active bool; Age int8; U uint64; Rate float64; Small float32; Values []int; Fixed [3]int; Nested *Child; Map map[Key][]Child; Data []byte; Optional string `+"`json:\"optional,omitempty\"`"+`; Skip string `+"`json:\"-\"`"+` }
func Encode(v Record)([]byte,error){return json.Marshal(v)}
func Decode(raw []byte,v *Record)error{return json.Unmarshal(raw,v)}
func Valid(raw []byte)bool{return json.Valid(raw)}
`)
	if r.Errors != 0 || !hasRule(r, "JSON_STATIC", "change") || strings.Contains(get(r, "main.gno"), `"encoding/json"`) {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"encoding/json";"math/rand";"math";"reflect";"bytes")
func TestDifferential(t *testing.T){rng:=rand.New(rand.NewSource(909));for i:=0;i<1000;i++{raw:=make([]byte,rng.Intn(80));rng.Read(raw);v:=Record{Name:string(raw)+"<>&\u2028\u2029\ufffd",Active:i%2==0,Age:int8(i),U:rng.Uint64(),Rate:math.Float64frombits(rng.Uint64()),Small:math.Float32frombits(rng.Uint32()),Fixed:[3]int{1,i,-i},Data:raw,Optional:"",Skip:"ignored"};if i%3==0{v.Nested=&Child{i,"<x>"};v.Values=[]int{i,-i};v.Map=map[Key][]Child{"z":{{i,"x"}},"a":nil,"ю":{}}};a,e:=json.Marshal(v);b,f:=Encode(v);if (e!=nil)!=(f!=nil)||!bytes.Equal(a,b){t.Fatalf("marshal %d: %s vs %s (%v %v)",i,a,b,e,f)};if e==nil{var x,y Record;e=json.Unmarshal(a,&x);f=Decode(a,&y);if e!=nil||f!=nil||!reflect.DeepEqual(x,y){t.Fatalf("decode %d: %#v %#v %v %v",i,x,y,e,f)}}};cases:=[]string{"", "null", "{}", "{\"NAME\":\"A\",\"Age\":12,\"age\":15}", "{\"Age\":300,\"name\":\"ok\"}","{\"Values\":[1,null,3],\"Fixed\":[5],\"Data\":[1,2,255]}","{\"Nested\":{\"A\":4},\"Nested\":{\"$NAME\":\"x\"}}","{\"name\":\"\\uD800\\u0041\"}","{\"name\":\"\\uD83D\\uDE00\"}","{\"Data\":\"%%%\"}","{\"Map\":{\"a\":null}}","{\"name\":\"changed\",}","01","[1,]","1e+","true false"};for _,s:=range cases{b:=[]byte(s);if Valid(b)!=json.Valid(b){t.Fatal("valid",s)};x:=Record{Values:[]int{8,9,10,11},Fixed:[3]int{7,8,9},Name:"old"};y:=Record{Values:[]int{8,9,10,11},Fixed:[3]int{7,8,9},Name:"old"};e:=json.Unmarshal(b,&x);f:=Decode(b,&y);if (e!=nil)!=(f!=nil)||!reflect.DeepEqual(x,y){t.Fatalf("case %q: %#v %#v %v %v",s,x,y,e,f)}};for i:=0;i<5000;i++{b:=make([]byte,rng.Intn(80));rng.Read(b);if Valid(b)!=json.Valid(b){t.Fatalf("valid %q",b)}}}
`)
}
func TestV09JSONUnsupported(t *testing.T) {
	for name, src := range map[string]string{
		"dynamic":   `func F(v interface{})([]byte,error){return json.Marshal(v)}`,
		"number":    `func F(v json.Number)([]byte,error){return json.Marshal(v)}`,
		"custom":    `type X int;func(X)MarshalJSON()([]byte,error){return nil,nil};func F(v X)([]byte,error){return json.Marshal(v)}`,
		"recursive": `type X struct{P *X};func F(v X)([]byte,error){return json.Marshal(v)}`,
		"embedded":  `type A struct{N int};type X struct{A};func F(v X)([]byte,error){return json.Marshal(v)}`,
		"ambiguous": "type X struct{A int `json:\"x\"`;B int `json:\"x\"`};func F(v X)([]byte,error){return json.Marshal(v)}",
		"stringtag": "type X struct{A int `json:\",string\"`};func F(v X)([]byte,error){return json.Marshal(v)}",
	} {
		t.Run(name, func(t *testing.T) {
			r := one(t, "package p;import \"encoding/json\";"+src)
			if r.Errors == 0 {
				t.Fatal(r.Diagnostics)
			}
		})
	}
}
func TestV09StdPorts(t *testing.T) {
	r, e := Convert(Request{Files: []File{{"main.go", `package demo
import("container/list";"container/ring";"container/heap";"encoding/ascii85";"hash/fnv";"hash/crc32";"hash/crc64")
func Hash()uint32{return crc32.ChecksumIEEE([]byte("123456789"))}
func F()bool{l:=list.New();l.PushBack(1);l.PushFront(2);r:=ring.New(2);r.Value=4;r.Next().Value=5;h:=fnv.New64a();h.Write([]byte("hello"));a:=make([]byte,20);n:=ascii85.Encode(a,[]byte("abc"));var x heap.Interface;_ = x;return Hash()==0xcbf43926&&crc64.Checksum([]byte("123456789"),crc64.MakeTable(crc64.ECMA))==0x995dc9bbdf1939fa&&l.Front().Value.(int)==2&&r.Move(1).Value.(int)==5&&h.Sum64()==0xa430d84680aabd0b&&string(a[:n])=="@:E^"}`}, {"main_test.go", `package demo;import "testing";func TestF(t *testing.T){if !F(){t.Fatal("wrong")}}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "STDLIB_PORT", "change") {
		t.Fatal(e, r.Diagnostics)
	}
	runV07Project(t, r, nil)
}
func TestV09WrappedError(t *testing.T) {
	r := one(t, `package p;import "fmt";func Wrap(e error)error{return fmt.Errorf("100%%: %w!",e)}`)
	if r.Errors != 0 || !hasRule(r, "FMT_WRAP", "change") {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"errors";"fmt");func TestWrap(t *testing.T){e:=errors.New("bad");for _,x:=range []error{e,nil,fmt.Errorf("inner: %w",e)}{a,b:=fmt.Errorf("100%%: %w!",x),Wrap(x);if a.Error()!=b.Error()||errors.Unwrap(a)!=errors.Unwrap(b)||errors.Is(a,e)!=errors.Is(b,e){t.Fatal(a,b)}}}`)
}
func TestV09BinaryDifferential(t *testing.T) {
	r := one(t, `package p
import("encoding/binary";"io")
type Code uint16
type Part struct{A int8;B float32;C bool}
type R struct{A Code;_ [3]byte;B [2]int32;C float64;D [2]Part;E uint64}
func W(w io.Writer,o binary.ByteOrder,v R)error{return binary.Write(w,o,v)}
func Rr(r io.Reader,o binary.ByteOrder,v *R)error{return binary.Read(r,o,v)}
func Size(v R)int{return binary.Size(v)}
func WS(w io.Writer,o binary.ByteOrder,v []Part)error{return binary.Write(w,o,v)}
func RS(r io.Reader,o binary.ByteOrder,v []Part)error{return binary.Read(r,o,v)}
func SS(v []Part)int{return binary.Size(v)}
`)
	if r.Errors != 0 || !hasRule(r, "BINARY_STATIC", "change") {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p
import("testing";"encoding/binary";"math/rand";"math";"bytes";"io")
func TestB(t *testing.T){rng:=rand.New(rand.NewSource(909));for i:=0;i<1000;i++{v:=R{A:Code(i),B:[2]int32{int32(rng.Uint32()),int32(rng.Uint32())},C:math.Float64frombits(rng.Uint64()),D:[2]Part{{int8(i),math.Float32frombits(rng.Uint32()),i%2==0},{int8(-i),math.Float32frombits(rng.Uint32()),i%3==0}},E:rng.Uint64()};for _,o:=range []binary.ByteOrder{binary.LittleEndian,binary.BigEndian}{var a,b bytes.Buffer;e:=binary.Write(&a,o,v);f:=W(&b,o,v);if e!=nil||f!=nil||!bytes.Equal(a.Bytes(),b.Bytes())||Size(v)!=binary.Size(v){t.Fatal(i,e,f)};raw:=append([]byte(nil),a.Bytes()...);var x R;if e=Rr(&b,o,&x);e!=nil{t.Fatal(e)};b.Reset();W(&b,o,x);if !bytes.Equal(raw,b.Bytes()){t.Fatal("roundtrip",i)};var y R;y.A=999;e=Rr(bytes.NewReader(raw[:len(raw)-1]),o,&y);if e!=io.ErrUnexpectedEOF||y.A!=999{t.Fatal("short read",e,y.A)};a.Reset();b.Reset();sl:=v.D[:];binary.Write(&a,o,sl);WS(&b,o,sl);if SS(sl)!=binary.Size(sl)||!bytes.Equal(a.Bytes(),b.Bytes()){t.Fatal("slice",i)};out:=make([]Part,2);if e:=RS(&b,o,out);e!=nil{t.Fatal(e)};b.Reset();WS(&b,o,out);if !bytes.Equal(a.Bytes(),b.Bytes()){t.Fatal("slice roundtrip",i)}}}}
`)
}
func TestV09ErrorsAs(t *testing.T) {
	r := one(t, `package p;import "errors";type E struct{N int};func(e *E)Error()string{return "bad"};func Find(e error)(*E,bool){var x *E;ok:=errors.As(e,&x);return x,ok}`)
	if r.Errors != 0 || !hasRule(r, "ERRORS_AS_STATIC", "change") {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import("testing";"errors";"fmt");type Custom struct{v *E};func(c Custom)Error()string{return "custom"};func(c Custom)As(dst interface{})bool{p,ok:=dst.(**E);if ok{*p=c.v};return ok};func TestFind(t *testing.T){e:=&E{7};for _,x:=range []error{e,fmt.Errorf("wrap: %w",e),errors.Join(errors.New("x"),e),Custom{e},nil,errors.New("other")}{var want *E;ok:=errors.As(x,&want);got,found:=Find(x);if got!=want||found!=ok{t.Fatal(got,found,want,ok)}}}`)
}
func TestV09LocalRand(t *testing.T) {
	r := one(t, `package p;import "math/rand";func F(seed int64)int{return rand.New(rand.NewSource(seed)).Intn(100)}`)
	if r.Errors != 0 || !hasRule(r, "STDLIB_PORT", "change") {
		t.Fatal(r.Diagnostics)
	}
	r = one(t, `package p;import "math/rand";func F()int{return rand.Intn(100)}`)
	if r.Errors == 0 || hasRule(r, "STDLIB_PORT", "change") {
		t.Fatal("global randomness must remain blocked", r.Diagnostics)
	}
}
func TestV09PortWithExclusion(t *testing.T) {
	r, e := Convert(Request{ExcludeFunctions: []string{"main_test.go:TestExcluded"}, Files: []File{{"main.go", `package p;import "hash/crc32";func F()uint32{return crc32.ChecksumIEEE([]byte("123456789"))}`}, {"main_test.go", `package p;import ("testing";"hash/fnv");func TestExcluded(t *testing.T){_ = fnv.New64()};func TestF(t *testing.T){if F()!=0xcbf43926{t.Fatal(F())}}`}}})
	if e != nil || r.Errors != 0 || !hasRule(r, "STDLIB_PORT", "change") || len(r.ExcludedFunctions) != 1 {
		t.Fatal(e, r.Diagnostics, r.ExcludedFunctions)
	}
	runV07Project(t, r, nil)
}

func TestV09LiteralAndTypedWrap(t *testing.T) {
	r := one(t, `package p;import "fmt";type E struct{};func(*E)Error()string{return "bad"};func F()string{return fmt.Sprintf("$NAME=%d",3)};func W()error{return fmt.Errorf("$NAME: %w",&E{})}`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	runTrusted(t, map[string]string{"main.go": get(r, "main.gno")}, `package p;import "testing";func TestLiteral(t *testing.T){if F()!="$NAME=3"||W().Error()!="$NAME: bad"{t.Fatal(F(),W())}}`)
}
func TestV09BigJSONRejected(t *testing.T) {
	r, e := Convert(Request{ClosedWorld: true, Files: []File{{"main.go", `package p;import("math/big";"encoding/json");func F()([]byte,error){return json.Marshal(big.NewInt(123))}`}}})
	if e != nil || r.Errors == 0 {
		t.Fatal(e, r.Diagnostics)
	}
}
