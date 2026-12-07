#!/usr/bin/env python3
"""Deterministic executable v0.11 fixtures; no third-party code or network."""
import pathlib,random,json,struct,fractions
root=pathlib.Path(__file__).resolve().parents[1]/'examples/mass_v11'
root.mkdir(exist_ok=True);rng=random.Random(1111);manifest=[]
def q(s):return json.dumps(s,ensure_ascii=False)
def raw(b):return '[]byte{'+','.join(map(str,b))+'}'
def fixture(name,src,tests):
 p=root/name;p.mkdir(exist_ok=True);(p/'main.go').write_text('package '+name+'\n'+src+'\n');(p/'main_test.go').write_text('package '+name+'\nimport "testing"\n'+'\n'.join('func TestCase%03d(t *testing.T){%s}'%(i,code) for i,code in enumerate(tests))+'\n');manifest.append((name,len(tests)))
# Text: aliases, Unicode, empty separators, first/last positions and clone behavior.
samples=['','a','NaN','+Inf','-Inf','世界','éé','xéx','a/b/c','\x00a','☃x','abcabc','🙂','xy界xyz']
for isbytes in (False,True):
 tests=[]
 for i in range(96):
  a=rng.choice(samples);b=rng.choice(samples+['x','/','é','abc','missing']);
  if isbytes:
   a=a.encode();b=b.encode();v=lambda x:raw(x);empty=b'';pred=b'x' in a
  else:v=q;empty='';pred='x' in a
  k=a.find(b);hit=k>=0;before=a[:k] if hit else a;after=a[k+len(b):] if hit else empty
  pre=a.startswith(b);post=a.endswith(b);prefix=a[len(b):] if pre else a;suffix=a[:len(a)-len(b)] if post else a
  tests.append(f'if !Check({v(a)},{v(b)},{v(before)},{v(after)},{str(hit).lower()},{v(prefix)},{str(pre).lower()},{v(suffix)},{str(post).lower()},{str(pred).lower()}){{t.Fatal("case {i}")}}')
 if isbytes:
  fixture('textbytes', '''import "bytes"
 func Check(a,b,before,after []byte,hit bool,prefix []byte,pre bool,suffix []byte,post,pred bool)bool{f:=bytes.Cut;x,y,h:=f(a,b);u,p:=bytes.CutPrefix(a,b);v,z:=bytes.CutSuffix(a,b);c:=bytes.Clone(a);ok:=bytes.Equal(x,before)&&bytes.Equal(y,after)&&h==hit&&bytes.Equal(u,prefix)&&p==pre&&bytes.Equal(v,suffix)&&z==post&&bytes.Equal(c,a)&&bytes.ContainsFunc(a,func(r rune)bool{return r=='x'})==pred;if len(c)>0{old:=a[0];c[0]^=255;ok=ok&&a[0]==old};return ok&&bytes.Clone(nil)==nil&&bytes.Clone([]byte{})!=nil}''',tests)
 else:
  fixture('textstrings','''import "strings"
 func Check(a,b,before,after string,hit bool,prefix string,pre bool,suffix string,post,pred bool)bool{f:=strings.Cut;x,y,h:=f(a,b);u,p:=strings.CutPrefix(a,b);v,z:=strings.CutSuffix(a,b);return x==before&&y==after&&h==hit&&u==prefix&&p==pre&&v==suffix&&z==post&&strings.Clone(a)==a&&strings.ContainsFunc(a,func(r rune)bool{return r=='x'})==pred}''',tests)
# Name binding and reserved identifiers, including a type-switch guard and closure.
tests=[f'if v:=Run({i-40});v!={(i-40)*3+9}{{t.Fatal(v)}}' for i in range(80)]
fixture('reserved', '''func Run(len int)int{cap:=len+1;make:=cap+1;new:=make+1;copy:=new+1;append:=copy+1;f:=func(delete int)int{return delete+cap};var v interface{}=append;switch string:=v.(type){case int:return f(string)+make;default:return 0}}''',tests)
# Result is 3*n+8 (cap=n+1, make=n+2, append=n+5): fix expected explicitly.
p=root/'reserved'/'main_test.go';p.write_text('package reserved\nimport "testing"\n'+'\n'.join(f'func TestCase{i:03d}(t *testing.T){{if v:=Run({i-40});v!={(i-40)*3+8}{{t.Fatal(v)}}}}' for i in range(80))+'\n')
# Floating formatting with literal star widths/precisions, negative widths and bad precision.
tests=[]
for i in range(80):
 w=rng.randrange(-12,13);p=rng.randrange(-2,7);n=rng.randrange(-1000,1001);v=n/8;s=rng.choice(samples);p2=p if p>=0 else 6
 f=f'{v:.{p2}f}';f=f.ljust(-w) if w<0 else f.rjust(w);f=('%!(BADPREC)' if p<0 else '')+f
 t=s[:p] if p>=0 else s;t=t.ljust(-w) if w<0 else t.rjust(w);t=('%!(BADPREC)' if p<0 else '')+t
 tests.append(f'a,b:=Run({w},{p},{n}.0/8.0,{q(s)});if a!={q(f)}||b!={q(t)}{{t.Fatal(a,b)}}')
fixture('fmtstars','''import "fmt"
func Run(w,p int,v float64,s string)(string,string){return fmt.Sprintf("%*.*f",w,p,v),fmt.Sprintf("%*.*s",w,p,s)}''',tests)
# Signed integer precision and zero padding, including zero with precision 0.
tests=[]
for i in range(80):
 v=rng.choice([0,-1,1,-12,12,rng.randrange(-100000,100001)]);p=rng.randrange(-2,11)
 sign='-' if v<0 else '';digits=str(abs(v));prefix=''
 if p<0:prefix='%!(BADPREC)';n=sign+digits.zfill(max(len(digits),8-len(sign)))
 else:n=sign+('' if v==0 and p==0 else digits.zfill(p));n=n.rjust(8)
 tests.append(f'if s:=Run({p},{v});s!={q(prefix+n)}{{t.Fatal(s)}}')
fixture('fmtints','''import "fmt"
func Run(p,v int)string{return fmt.Sprintf("%08.*d",p,v)}''',tests)
# Constraint-only generic declarations are erased only in closed-world mode.
tests=[]
for i in range(64):
 a=rng.randrange(-10000,10001);b=rng.randrange(-10000,10001);tests.append(f'if v:=Run({a},{b});v!={min(a,b)}{{t.Fatal(v)}}')
fixture('recursiveconstraints','''type Ordered[T any]interface{Less(T)bool};type Number int;func(n Number)Less(m Number)bool{return n<m};func minimum[T Ordered[T]](a,b T)T{if a.Less(b){return a};return b};func Run(a,b int)int{return int(minimum(Number(a),Number(b)))}''',tests)
# JSON mutates existing backing array before growing. Check null, bad elements,
# empty, shorter and longer arrays without assuming VM allocation capacity.
tests=[]
for i in range(64):
 init=[rng.randrange(1,100) for _ in range(4)];l=rng.randrange(0,8);vals=[rng.choice([None,'bad',rng.randrange(-100,101)]) for _ in range(l)];back=init[:];result=[];bad=False
 for j,v in enumerate(vals):
  old=init[j] if j<4 else 0
  if isinstance(v,int):n=v
  else:n=old;bad|=(v=='bad')
  result.append(n)
  if j<4:back[j]=n
 data=json.dumps(vals,separators=(',',':')); arr=lambda x:'[]int{'+','.join(map(str,x))+'}'
 tests.append(f'a,b,e:=Run({arr(init)},{q(data)});if !Same(a,{arr(result)})||!Same(b,{arr(back)})||e!={str(bad).lower()}{{t.Fatal(a,b,e)}}')
fixture('jsonalias','''import "encoding/json"
func Run(back []int,s string)([]int,[]int,bool){v:=back[:1];e:=json.Unmarshal([]byte(s),&v);return v,back,e!=nil}
func Same(a,b []int)bool{if len(a)!=len(b){return false};for i,x:=range a{if x!=b[i]{return false}};return true}''',tests)
# Global ownership flows through multiple returns, local containers, function
# values and type assertions. Each case resets through an alias, not a direct write.
tests=[f'if v:=Run({i-24});v!={(i-24)+4}{{t.Fatal(v)}}' for i in range(48)]
fixture('statealias','''var data=[]int{0}
func get()([]int,bool){return data,true}
func step(v []int){v[0]++}
type Box struct{V []int}
func Run(n int)int{v,_:=get();v[0]=n;b:=Box{V:v};b.V[0]++;m:=map[int][]int{1:v};m[1][0]++;f:=step;f(v);var a interface{}=v;a.([]int)[0]++;return data[0]}''',tests)
# Exact rational-to-float bit patterns and text marshaling, including rounding.
tests=[]
for i in range(48):
 a=rng.randrange(-2**50,2**50);d=rng.randrange(1,2**30);f=fractions.Fraction(a,d);value=float(f);bits=struct.unpack('>Q',struct.pack('>d',value))[0];exact=fractions.Fraction.from_float(value)==f;text=str(f)
 tests.append(f'b,e,s:=Run({a},{d});if b!={bits}||e!={str(exact).lower()}||s!={q(text)}{{t.Fatal(b,e,s)}}')
fixture('bigratfloat','''import("math/big";"math")
func Run(a,d int64)(uint64,bool,string){r:=big.NewRat(a,d);f,e:=r.Float64();s,err:=r.MarshalText();if err!=nil{panic(err)};var other big.Rat;if err=other.UnmarshalText(s);err!=nil||other.Cmp(r)!=0{panic("roundtrip")};return math.Float64bits(f),e,string(s)}''',tests)
(root/'manifest.tsv').write_text('fixture\ttests\n'+''.join(f'{n}\t{c}\n' for n,c in manifest));print('fixtures',len(manifest),'tests',sum(c for _,c in manifest))
