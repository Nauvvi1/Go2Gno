#!/usr/bin/env python3
"""Deterministic fixtures; arithmetic expectations come from Python integers/Fraction."""
from pathlib import Path
import random, fractions, math, json, csv
root=Path(__file__).resolve().parents[1]/'examples'/'mass_v08'
rng=random.Random(8082026); manifest=[]
def q(x):return json.dumps(str(x),ensure_ascii=False)
def write(name,src,tests,imports='"testing"'):
 p=root/name;p.mkdir(parents=True,exist_ok=True)
 (p/'main.go').write_text('package '+name+'\n'+src+'\n')
 (p/'main_test.go').write_text('package '+name+'\nimport ('+imports+')\n'+'\n'.join('func Test%03d(t *testing.T){%s}'%(i,body) for i,body in enumerate(tests)))
 manifest.append((name,len(tests)))
for j in range(2):
 src='''import "math/big"
func rat(s string)*big.Rat {v,ok:=new(big.Rat).SetString(s);if !ok{panic("parse")};return v}
func calc(a,b string,op int)string{x,y:=rat(a),rat(b);switch op{case 0:return new(big.Rat).Add(x,y).String();case 1:return new(big.Rat).Sub(x,y).String();case 2:return new(big.Rat).Mul(x,y).String();case 3:return new(big.Rat).Quo(x,y).String();case 4:return new(big.Rat).Inv(x).String()};return x.FloatString(op-5)}
'''
 tests=[]
 for i in range(120):
  a=fractions.Fraction(rng.randrange(-10**12,10**12) or 1,rng.randrange(1,10**6));b=fractions.Fraction(rng.randrange(-10**10,10**10) or 1,rng.randrange(1,10**5));op=i%11
  if op<5:
   v=[a+b,a-b,a*b,a/b,1/a][op];want=f'{v.numerator}/{v.denominator}'
  else:
   prec=op-5;scale=10**prec;mag=abs(a);z,rem=divmod(mag.numerator*scale,mag.denominator);z+=2*rem>=mag.denominator;s=str(z).zfill(prec+1);want=('-' if a<0 else '')+(s[:-prec]+'.'+s[-prec:] if prec else s)
  call=f'calc({q(a)},{q(b)},{op})';tests.append(f'if got:={call};got!={q(want)}{{t.Fatal(got)}}')
 write(f'rationals{j}',src,tests)
for j in range(2):
 src='''import "math/big"
func parse(s string)*big.Int{x,ok:=new(big.Int).SetString(s,10);if !ok{panic("parse")};return x}
func calculate(a,b string,n,op int)string{x,y:=parse(a),parse(b);switch op{case 0:return new(big.Int).GCD(nil,nil,x,y).String();case 1:return new(big.Int).SetBit(x,n,1).String();case 2:return new(big.Int).SetBit(x,n,0).String();case 3:return new(big.Int).Exp(x,big.NewInt(int64(n%8)),y).String();case 4:return new(big.Int).Sqrt(new(big.Int).Abs(x)).String();case 5:return new(big.Int).Exp(x,big.NewInt(int64(n%5)),nil).String()};return new(big.Int).SetBytes(x.FillBytes(make([]byte,32))).String()}
'''
 tests=[]
 for i in range(100):
  a=rng.randrange(-(1<<125),1<<125);b=rng.randrange(1,1<<48);n=rng.randrange(0,160);op=i%7
  want=[math.gcd(a,b),a|(1<<n),a&~(1<<n),pow(a,n%8,b),math.isqrt(abs(a)),pow(a,n%5),abs(a)][op]
  tests.append(f'if got:=calculate({q(a)},{q(b)},{n},{op});got!={q(want)}{{t.Fatal(got)}}')
 write(f'bigextended{j}',src,tests)
# Multiple same-named local types, anonymous structs/interfaces, function types,
# and standard-library named types imported only in the calling file.
for j in range(2):
 src='''type Box[T any] struct{ V T }
func (x Box[T]) Get()T{return x.V}
func identity[T any](v T)T{return v}
func makeBox[T any](v T)Box[T]{return Box[T]{v}}
func apply[T any,R any](v T,f func(T)R)R{return f(v)}
'''
 tests=[]
 for i in range(36):
  val=rng.randrange(-1000,1000);typ=i%6
  if typ==0:body=f'type Local int; v:=Local({val});if identity(v)!=v||makeBox(v).Get()!=v{{t.Fatal(v)}}'
  elif typ==1:body=f'type Local struct{{ Value int }};v:=Local{{{val}}};if identity(v).Value!={val}||makeBox(v).Get().Value!={val}{{t.Fatal(v)}}'
  elif typ==2:body=f'v:=struct{{ V int }}{{{val}}};if identity(v).V!={val}{{t.Fatal(v)}}'
  elif typ==3:body=f'v:=time.Duration({val});if makeBox(v).Get()!=v||identity(v)!=v{{t.Fatal(v)}}'
  elif typ==4:body=f'v:=func(x int)int{{return x+{val}}};if identity(v)(2)!={val+2}{{t.Fatal("function")}}'
  else:body=f'v:=apply({val},func(x int)int{{return x*2}});if v!={val*2}{{t.Fatal(v)}}'
  tests.append(body)
 write(f'types{j}',src,tests,'"testing";"time"')
for j in range(2):
 src='''import "slices"
func clone(v []struct{V int})[]struct{V int}{return slices.Clone(v)}
func mapClone(m map[string]func(int)int)map[string]func(int)int{return copyMap(m)}
func copyMap(m map[string]func(int)int)map[string]func(int)int{r:=make(map[string]func(int)int);for k,v:=range m{r[k]=v};return r}
func sortIt(v []struct{V int}){slices.SortFunc(v,func(a,b struct{V int})int{return a.V-b.V})}
'''
 tests=[]
 for i in range(40):
  a=[rng.randrange(-100,101) for _ in range(6)];literal=','.join('{'+str(x)+'}' for x in a);want=','.join(str(x) for x in sorted(a));tests.append(f'v:=[]struct{{V int}}{{{literal}}};r:=clone(v);sortIt(r);want:=[]int{{{want}}};for i:=range r{{if r[i].V!=want[i]{{t.Fatal(r)}}}};if v[0].V!={a[0]}{{t.Fatal(v)}};m:=mapClone(map[string]func(int)int{{"x":func(x int)int{{return x+{a[0]}}}}});if m["x"](1)!={a[0]+1}{{t.Fatal("map")}}')
 write(f'structcollections{j}',src,tests)
with (root/'manifest.tsv').open('w',newline='') as f:w=csv.writer(f,delimiter='\t');w.writerow(['fixture','tests']);w.writerows(manifest)
print('Generated',len(manifest),'packages,',sum(n for _,n in manifest),'test functions')
