#!/usr/bin/env python3
"""Deterministic, executable regression inputs. Expected values are computed independently in Python."""
import pathlib,random,json,base64,hashlib,hmac,textwrap
root=pathlib.Path(__file__).resolve().parents[1]/'examples/mass_v10';root.mkdir(exist_ok=True)
rng=random.Random(1010);manifest=[]
def q(s):return json.dumps(s,ensure_ascii=False)
def raw(b):return '[]byte{'+','.join(str(x) for x in b)+'}'
def fixture(name,src,tests):
 p=root/name;p.mkdir(exist_ok=True);(p/'main.go').write_text('package '+name+'\n'+src+'\n');(p/'main_test.go').write_text('package '+name+'\nimport "testing"\n'+'\n'.join('func TestCase%03d(t *testing.T){%s}'%(i,code) for i,code in enumerate(tests))+'\n');manifest.append((name,len(tests)))
# Named bytes and numeric JSON keys, recursive values and string tags.
for split in range(2):
 tests=[]
 for i in range(40):
  b=bytes(rng.randrange(256) for _ in range((i*3+split)%37));n=i-20+split*40;v=rng.randrange(10000);keys={str(n):'n','2':'two','10':'ten'};s={'Data':base64.b64encode(b).decode(),'Keys':dict(sorted(keys.items())),'Value':str(v),'Next':None}
  # nil []byte differs from a nonnil empty slice; raw literal constructs nonnil slice.
  entries=','.join(f'{k}:{q(val)}' for k,val in keys.items());btxt=','.join(str(x) for x in b)
  tests.append(f'v:=Node{{Data:Bytes{{{btxt}}},Keys:map[int]string{{{entries}}},Value:{v}}};s,e:=Encode(v);if e!=nil||s!={q(json.dumps(s,separators=(",",":")))}{{t.Fatal(s,e)}};x,e:=Decode(s);if e!=nil||x.Value!=v.Value||len(x.Data)!=len(v.Data)||x.Keys[{n}]!=v.Keys[{n}]{{t.Fatal(x,e)}};for j:=range x.Data{{if x.Data[j]!=v.Data[j]{{t.Fatal(j)}}}}')
 fixture('jsonrecords'+str(split),'''import "encoding/json"
 type Byte uint8
 type Bytes []Byte
 type Node struct{Data Bytes;Keys map[int]string;Value int `json:",string"`;Next *Node}
 func Encode(v Node)(string,error){b,e:=json.Marshal(v);return string(b),e}
 func Decode(s string)(Node,error){var v Node;e:=json.Unmarshal([]byte(s),&v);return v,e}''',tests)
# Recursive linked values (and bounded rejection of cycles in unit tests).
tests=[]
for i in range(32):
 n=i-16;m=i*7;expected=json.dumps({'V':n,'Next':{'V':m,'Next':None}},separators=(',',':'))
 tests.append(f's,e:=Encode(&Node{{V:{n},Next:&Node{{V:{m}}}}});if e!=nil||s!={q(expected)}{{t.Fatal(s,e)}};v,e:=Decode(s);if e!=nil||v==nil||v.Next==nil||v.V!={n}||v.Next.V!={m}||v.Next.Next!=nil{{t.Fatal(v,e)}}')
fixture('jsonrecursive','''import "encoding/json"
 type Node struct{V int;Next *Node}
 func Encode(v *Node)(string,error){b,e:=json.Marshal(v);return string(b),e}
 func Decode(s string)(*Node,error){var v *Node;e:=json.Unmarshal([]byte(s),&v);return v,e}''',tests)
# Signed/unsigned variable-length binary encodings; exact values independently generated.
def vu(v):
 a=[]
 while v>=128:a.append((v&127)|128);v>>=7
 return bytes(a+[v])
for split in range(2):
 tests=[]
 for i in range(40):
  v=([0,1,127,128,255,256,2**32-1,2**63-1,2**63,2**64-1][i] if i<10 else rng.getrandbits(64));sv=v if v<2**63 else v-2**64;u=vu(v);s=vu((sv<<1) if sv>=0 else ~(sv<<1));tests.append(f'a,b:=U({v}),S({sv});if !Equal(a,{raw(u)})||!Equal(b,{raw(s)}){{t.Fatal(a,b)}};x,n:=DU(a);y,m:=DS(b);if x!={v}||y!={sv}||n!={len(u)}||m!={len(s)}{{t.Fatal(x,y,n,m)}};if len(a)>1{{_,n=DU(a[:len(a)-1]);if n!=0{{t.Fatal(n)}}}}')
 fixture('varints'+str(split),'''import ("encoding/binary";"bytes")
 func U(v uint64)[]byte{return binary.AppendUvarint(nil,v)}
 func S(v int64)[]byte{return binary.AppendVarint(nil,v)}
 func DU(v []byte)(uint64,int){return binary.Uvarint(v)}
 func DS(v []byte)(int64,int){return binary.Varint(v)}
 func Equal(a,b []byte)bool{return bytes.Equal(a,b)}''',tests)
# BigInt bitwise signed two's-complement operations.
for split in range(2):
 tests=[]
 for i in range(36):
  a=rng.getrandbits(8+i*3);b=rng.getrandbits(12+i*2);a=-a if i&1 else a;b=-b if i&2 else b
  vals=[a&b,a|b,a^b,a&~b,~a];expected=','.join(q(str(x)) for x in vals)
  tests.append(f'x:=Calc({q(str(a))},{q(str(b))});want:=[]string{{{expected}}};for j,v:=range x{{if v!=want[j]{{t.Fatal(j,v,want[j])}}}}')
 fixture('bigbits'+str(split),'''import "math/big"
 func Calc(a,b string)[]string{x,_:=new(big.Int).SetString(a,10);y,_:=new(big.Int).SetString(b,10);return []string{new(big.Int).And(x,y).String(),new(big.Int).Or(x,y).String(),new(big.Int).Xor(x,y).String(),new(big.Int).AndNot(x,y).String(),new(big.Int).Not(x).String()}}''',tests)
# Streaming hashes and HMAC; includes empty and block boundary messages.
for split in range(2):
 tests=[]
 for i in range(18):
  b=bytes(rng.randrange(256) for _ in range([0,1,2,7,31,32,55,56,63,64,65,111,112,127,128,129,200,257][i]));key=bytes(rng.randrange(256) for _ in range((i*11+split)%80));h=[hashlib.sha256(b).hexdigest(),hashlib.sha512(b).hexdigest(),hmac.new(key,b,hashlib.sha256).hexdigest()];tests.append(f'a,b,c:=Calc({raw(b)},{raw(key)});if a!={q(h[0])}||b!={q(h[1])}||c!={q(h[2])}{{t.Fatal(a,b,c)}}')
 fixture('hashes'+str(split),'''import("crypto/sha256";"crypto/sha512";"crypto/hmac";"encoding/hex")
 func Calc(v,k []byte)(string,string,string){a:=sha256.New();a.Write(v[:len(v)/2]);a.Write(v[len(v)/2:]);b:=sha512.New();b.Write(v);h:=hmac.New(sha256.New,k);h.Write(v);return hex.EncodeToString(a.Sum(nil)),hex.EncodeToString(b.Sum(nil)),hex.EncodeToString(h.Sum(nil))}''',tests)
# PEM: exact encoding with line breaks, alphabet, header ordering and trailing data.
tests=[]
for i in range(32):
 b=bytes(rng.randrange(256) for _ in range(i*5));encoded='-----BEGIN TEST-----\nA: a\nZ: z\n\n'+''.join(x+'\n' for x in textwrap.wrap(base64.b64encode(b).decode(),64))+'-----END TEST-----\n';tests.append(f's,ok:=Round({raw(b)});if !ok||s!={q(encoded)}{{t.Fatal(s,ok)}}')
fixture('pemcodec','''import("encoding/pem";"bytes")
 func Round(v []byte)(string,bool){s:=pem.EncodeToMemory(&pem.Block{Type:"TEST",Headers:map[string]string{"Z":"z","A":"a"},Bytes:v});b,tail:=pem.Decode(append(append([]byte(nil),s...),[]byte("tail")...));return string(s),b!=nil&&b.Type=="TEST"&&bytes.Equal(b.Bytes,v)&&string(tail)=="tail"&&b.Headers["A"]=="a"}''',tests)
# Runtime state aliases: reset each case so test ordering is not assumed.
tests=[]
for i in range(24):tests.append(f'if got:=Run({i});got!={i+3}{{t.Fatal(got)}}')
fixture('statealias','''var data=[]int{0}
 func inner(v []int){v[0]+=2}
 func middle(v []int){inner(v)}
 func get()[]int{return data}
 func Run(n int)int{data[0]=n;x:=get();middle(x);x[0]++;return data[0]}''',tests)
# Imports/closures/variadic/defer and ordinary interfaces, no concurrency.
tests=[]
for i in range(32):tests.append(f'if x:=Run({i-16});x!={(i-16)*3+6}{{t.Fatal(x)}}')
fixture('ordinary','''import . "strings"
 type Getter interface{Get()int}
 type Box struct{N int}
 func(b *Box)Get()int{return b.N}
 func sum(v ...int)int{n:=0;for _,x:=range v{n+=x};return n}
 func Run(n int)(out int){defer func(){out++}();var g Getter=&Box{n};x:=g.Get();f:=func(a int)int{return a+x};if TrimSpace(" a ")!="a"{panic("trim")};return sum(f(n),n,5)}''',tests)
# Generic interfaces with dependent method signatures and compact type syntax.
tests=[]
for i in range(32):tests.append(f'if x:=Run({i-16});x!={(i-16)*2}{{t.Fatal(x)}}')
fixture('genericinterfaces',"""type Box[T any]struct{V T}
func(b Box[T]) Get()T{return b.V}
func id[T any](v T)T{return v}
func extract[T any](v Box[T])T{var x interface{Get()T}=v;return id(x).Get()}
func Run(n int)int{return extract(Box[int]{n})+extract(Box[int]{n})}""",tests)
(root/'manifest.tsv').write_text('fixture\ttests\n'+''.join(f'{n}\t{c}\n' for n,c in manifest));print('fixtures',len(manifest),'tests',sum(c for _,c in manifest))
