#!/usr/bin/env python3
"""Deterministic fixture generation; expected values checked on original Go first."""
from pathlib import Path
import random, json, struct, zlib, base64
root=Path(__file__).resolve().parents[1]/'examples'/'mass_v09';root.mkdir(parents=True,exist_ok=True)
rng=random.Random(909);manifest=[]
def q(s):return json.dumps(s,ensure_ascii=False).replace('\u2028','\\u2028').replace('\u2029','\\u2029')
def bstr(b):return '"'+''.join('\\x%02x'%x for x in b)+'"'
def write(name,src,tests):
 p=root/name;p.mkdir(exist_ok=True);(p/'main.go').write_text('package '+name+'\n'+src+'\n');(p/'main_test.go').write_text('package '+name+'\nimport "testing"\n'+'\n'.join('func TestCase%03d(t *testing.T){%s}\n'%(i,x) for i,x in enumerate(tests)));manifest.append((name,len(tests)))
# Test-only expected strings are deliberately computed independently of migrated code.
for group in range(2):
 tests=[]
 for i in range(80):
  n=rng.randrange(-100000,100000);s=rng.choice(['x','hello','Привет','東京','🙂','<>&','a\n\t','\u2028','"\\'])+str(i);v=[n,-n];obj={'name':s,'n':n,'values':v,'labels':{'a':i,'z':-i},'data':base64.b64encode(bytes([i,0,255])).decode()};want=json.dumps(obj,ensure_ascii=False,separators=(',',':')).replace('<','\\u003c').replace('>','\\u003e').replace('&','\\u0026').replace('\u2028','\\u2028').replace('\u2029','\\u2029');tests.append(f'v:=Record{{Name:{q(s)},N:{n},Values:[]int{{{n},{-n}}},Labels:map[string]int{{"z":{-i},"a":{i}}},Data:[]byte{{{i},0,255}}}};b,e:=Encode(v);if e!=nil||string(b)!={q(want)}{{t.Fatal(string(b),e)}};var out Record;if e=Decode(b,&out);e!=nil||out.Name!=v.Name||out.N!=v.N||out.Values[1]!=v.Values[1]||out.Labels["z"]!={-i}||len(out.Data)!=3||out.Data[2]!=255{{t.Fatal(out,e)}}')
 write('jsonrecords'+str(group),'''import "encoding/json"
type Record struct { Name string `json:"name"`; N int `json:"n"`; Values []int `json:"values"`; Labels map[string]int `json:"labels"`; Data []byte `json:"data"`; Empty string `json:"empty,omitempty"` }
func Encode(v Record)([]byte,error){return json.Marshal(v)}
func Decode(b []byte,v *Record)error{return json.Unmarshal(b,v)}''',tests)
valid=['null','true','false','0','-0','1.25e-10','"x"','"\\uD800"','[1,null,{}]','{"x": [true, "a"]}'];invalid=['','01','-','1e','1e+','[1,]','{"a":1,}','"\\x00"','true false','{"a" 1}','[','"a\n"','NaN','+2']
write('jsonsyntax','import "encoding/json"\nfunc Valid(s string)bool{return json.Valid([]byte(s))}',[f'if Valid({q(x)})!={str(ok).lower()}{{t.Fatal("syntax")}}' for _ in range(3) for ok,arr in [(True,valid),(False,invalid)] for x in arr]+[f'if !Valid({q(json.dumps({"k": [i, None, {"v":str(i)}]},separators=(",",":")))}){{t.Fatal("nested")}}' for i in range(32)])
for endian,fmtname,byteorder in [('<','binary.LittleEndian','le'),('>','binary.BigEndian','be')]:
 tests=[]
 for i in range(100):
  a=rng.randrange(65536);b=rng.randrange(-2**31,2**31);c=rng.randrange(2**64);d=i%2==0;raw=struct.pack(endian+'H2xiQ?',a,b,c,d);tests.append(f'v:=Record{{A:{a},B:{b},C:{c},D:{str(d).lower()}}};b,e:=Encode(v);if e!=nil||string(b)!={bstr(raw)}||Size(v)!=len(b){{t.Fatal(b,e)}};x,e:=Decode(b);if e!=nil||x!=v{{t.Fatal(x,e)}};_,e=Decode(b[:len(b)-1]);if e==nil{{t.Fatal("short read")}}')
 write('binary'+byteorder,'''import("bytes";"encoding/binary")
type Record struct{A uint16;_ [2]byte;B int32;C uint64;D bool}
func Encode(v Record)([]byte,error){var b bytes.Buffer;e:=binary.Write(&b,'''+fmtname+''',v);return b.Bytes(),e}
func Decode(raw []byte)(Record,error){var v Record;e:=binary.Read(bytes.NewReader(raw),'''+fmtname+''',&v);return v,e}
func Size(v Record)int{return binary.Size(v)}''',tests)
for group in range(2):
 tests=[]
 for i in range(80):
  raw=bytes(rng.randrange(256) for _ in range(i));h=14695981039346656037
  for x in raw:h=((h^x)*1099511628211)&((1<<64)-1)
  tests.append(f'a,b:=Hashes({bstr(raw)});if a!={zlib.crc32(raw)}||b!={h}{{t.Fatal(a,b)}}')
 write('hashes'+str(group),'''import("hash/crc32";"hash/fnv")
func Hashes(s string)(uint32,uint64){h:=fnv.New64a();n:=len(s)/2;h.Write([]byte(s[:n]));h.Write([]byte(s[n:]));return crc32.ChecksumIEEE([]byte(s)),h.Sum64()}''',tests)
write('ascii85cases','''import "encoding/ascii85"
func Round(s string)(string,string){b:=make([]byte,ascii85.MaxEncodedLen(len(s)));n:=ascii85.Encode(b,[]byte(s));out:=make([]byte,len(s)+4);m,_,e:=ascii85.Decode(out,b[:n],true);if e!=nil{return "",""};return string(b[:n]),string(out[:m])}''',[f'a,b:=Round({bstr(raw)});if a!={q(base64.a85encode(raw).decode())}||b!={bstr(raw)}{{t.Fatal(a,b)}}' for raw in [bytes(rng.randrange(256) for _ in range(i)) for i in range(100)]])
write('collections','''import("container/list";"container/ring";"container/heap")
type H []int
func(h H)Len()int{return len(h)}
func(h H)Less(i,j int)bool{return h[i]<h[j]}
func(h H)Swap(i,j int){h[i],h[j]=h[j],h[i]}
func(h *H)Push(x interface{}){*h=append(*h,x.(int))}
func(h *H)Pop()interface{}{x:=(*h)[len(*h)-1];*h=(*h)[:len(*h)-1];return x}
func Run(a,b,c int)(int,int,int){l:=list.New();l.PushBack(a);e:=l.PushFront(b);l.MoveToBack(e);l.PushBack(c);r:=ring.New(3);r.Value=a;r.Next().Value=b;r.Move(2).Value=c;h:=H{a,b,c};heap.Init(&h);return l.Front().Value.(int),r.Move(-1).Value.(int),heap.Pop(&h).(int)}''',[f'a,b,c:=Run({a},{b0},{c});if a!={a}||b!={c}||c!={min(a,b0,c)}{{t.Fatal(a,b,c)}}' for a,b0,c in [(rng.randrange(-999,999),rng.randrange(-999,999),rng.randrange(-999,999)) for _ in range(100)]])
write('errorchains','''import("errors";"fmt")
type E struct{Code int}
func(e *E)Error()string{return "bad"}
func Wrap(e error)error{return fmt.Errorf("wrap: %w",e)}
func Check(n int)(int,bool,string){orig:=&E{n};e:=Wrap(Wrap(orig));var x *E;ok:=errors.As(e,&x);if !ok{return 0,false,e.Error()};return x.Code,errors.Is(e,orig),e.Error()}''',[f'n,ok,s:=Check({i});if n!={i}||!ok||s!="wrap: wrap: bad"{{t.Fatal(n,ok,s)}}' for i in range(80)])
write('seededrandom','''import "math/rand"
func Run(seed int64,n int)bool{a:=rand.New(rand.NewSource(seed));b:=rand.New(rand.NewSource(seed));for i:=0;i<n;i++{if a.Int63()!=b.Int63()||a.Intn(91)!=b.Intn(91)||a.Float64()!=b.Float64(){return false}};a.Seed(seed);b.Seed(seed);return a.Uint64()==b.Uint64()}''',[f'if !Run({i*7919-500000},{1+i%9}){{t.Fatal("seed")}}' for i in range(80)])
(root/'manifest.tsv').write_text('fixture\ttests\n'+''.join(f'{name}\t{n}\n' for name,n in manifest))
print(len(manifest),'packages',sum(n for _,n in manifest),'test functions')
