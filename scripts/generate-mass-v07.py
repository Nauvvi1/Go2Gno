#!/usr/bin/env python3
"""Deterministic trusted corpus: distinct Go code forms, not only random inputs."""
from pathlib import Path
import random
root=Path(__file__).resolve().parents[1]/'examples'/'mass_v07'
root.mkdir(parents=True,exist_ok=True)
manifest=[]
def fixture(name,imports,decls,cases):
 p=root/name;p.mkdir(exist_ok=True)
 p.joinpath('main.go').write_text('package '+name+'\n'+('import ('+';'.join('"'+x+'"' for x in imports)+')\n' if imports else '')+'\n'.join(decls)+'\n')
 tests=['package '+name,'import "testing"']
 for i,(label,body) in enumerate(cases):
  tests.append(f'func Test{i:03d}_{label}(t *testing.T) {{ {body} }}')
 p.joinpath('main_test.go').write_text('\n'.join(tests)+'\n')
 manifest.append((name,len(cases)))
# Distinct concrete type combinations and named containers. Values are chosen
# to be representable in every type, and checked by the original Go tests.
types=['int','int8','int16','int32','int64','uint','uint8','uint16','uint32','uint64','float32','float64']
for j in range(0,len(types),3):
 decls=[];cases=[]
 for k,t in enumerate(types[j:j+3]):
  T=f'N{k}'; S=f'S{k}'; M=f'M{k}';decls.extend([f'type {T} {t}',f'type {S} []{T}',f'type {M} map[{T}]{T}'])
  forms=[('Concat',f'a:=slices.Concat({S}{{1,2}}, {S}{{3}}, {S}(nil));if len(a)!=3||a[2]!=3{{t.Fatal(a)}}'),('ConcatEmpty',f'if slices.Concat({S}(nil),{S}{{}})!=nil{{t.Fatal("nil")}}'),('Repeat',f'a:=slices.Repeat({S}{{1,2}},3);if len(a)!=6||cap(a)!=6||a[4]!=1{{t.Fatal(a)}}'),('RepeatEmpty',f'a:=slices.Repeat({S}(nil),0);if a==nil||len(a)!=0{{t.Fatal(a)}}'),('Insert',f'a:=slices.Insert({S}{{1,3}},1,{T}(2));if len(a)!=3||a[1]!=2{{t.Fatal(a)}}'),('Replace',f'a:=slices.Replace({S}{{1,2,3}},1,2,{T}(4),{T}(5));if len(a)!=4||a[2]!=5||a[3]!=3{{t.Fatal(a)}}'),('Clone',f'a:={S}{{1,2}};b:=slices.Clone(a);b[0]=3;if a[0]!=1{{t.Fatal(a)}}'),('Reverse',f'a:={S}{{1,2,3}};slices.Reverse(a);if a[0]!=3||a[2]!=1{{t.Fatal(a)}}'),('Delete',f'a:=slices.Delete({S}{{1,2,3}},1,2);if len(a)!=2||a[1]!=3{{t.Fatal(a)}}'),('Compact',f'a:=slices.Compact({S}{{1,1,2,2,1}});if len(a)!=3||a[2]!=1{{t.Fatal(a)}}'),('Index',f'if slices.Index({S}{{1,2,3}},{T}(2))!=1{{t.Fatal("index")}}'),('Contains',f'if !slices.Contains({S}{{1,2}},{T}(2)){{t.Fatal("contains")}}'),('Compare',f'if slices.Compare({S}{{1,2}},{S}{{1,3}})>=0{{t.Fatal("compare")}}'),('Sort',f'a:={S}{{3,1,2}};slices.Sort(a);if a[0]!=1||a[2]!=3||!slices.IsSorted(a){{t.Fatal(a)}}'),('MinMax',f'a:={S}{{3,1,2}};if slices.Min(a)!=1||slices.Max(a)!=3{{t.Fatal(a)}}'),('BinarySearch',f'i,ok:=slices.BinarySearch({S}{{1,2,3}},{T}(2));if !ok||i!=1{{t.Fatal(i)}}'),('MapClone',f'a:={M}{{1:2}};b:=maps.Clone(a);b[1]=3;if a[1]!=2{{t.Fatal(a)}}'),('MapCopy',f'a:={M}{{1:2}};maps.Copy(a,{M}{{2:3}});if a[2]!=3{{t.Fatal(a)}}'),('MapEqual',f'if !maps.Equal({M}{{1:2}},{M}{{1:2}}){{t.Fatal("equal")}}'),('MapDeleteFunc',f'a:={M}{{1:2,2:3}};maps.DeleteFunc(a,func(k,v {T})bool{{return k==1}});if len(a)!=1||a[2]!=3{{t.Fatal(a)}}'),('SortSlice',f'a:={S}{{3,1,2}};sort.Slice(a,func(i,j int)bool{{return a[i]<a[j]}});if a[0]!=1||!sort.SliceIsSorted(a,func(i,j int)bool{{return a[i]<a[j]}}){{t.Fatal(a)}}'),('SortStable',f'a:={S}{{3,2,1,2}};sort.SliceStable(a,func(i,j int)bool{{return a[i]<a[j]}});if a[0]!=1||a[3]!=3{{t.Fatal(a)}}'),('MinMaxBuiltin',f'a,b,c:={T}(3),{T}(1),{T}(2);if min(a,b,c)!=1||max(a,b,c)!=3{{t.Fatal(a,b,c)}}'),('RangeInt',f'n:={T}(3); _=n;total:=0;for i:=range 5{{total+=i}};if total!=10{{t.Fatal(total)}}'),('ClearSlice',f'a:={S}{{1,2}};clear(a);if a[0]!=0||a[1]!=0{{t.Fatal(a)}}')]
  # Float map clear not supported, but DeleteFunc with ordinary numeric keys is valid.
  # Integer and float key map equality has the same behavior for these non-NaN keys.
  for label,body in forms:
   # Put the operation into production source rather than only testing test-file lowering.
   # Pass a small local assertion callback to the production function; no testing import.
   n=f'Case{k}{label}'; decls.append(f'func {n}(t interface{{Fatal(...interface{{}})}}) {{ {body} }}');cases.append((f'{label}_{k}',f'{n}(t)'))
 fixture(f'collections{j//3}', ['slices','maps','sort'],decls,cases)
# Generic functions/types, each form exercised with all ordered concrete types.
for j in range(0,len(types),4):
 decls=['type Box[T any] struct{ V T }','func (b Box[T]) Get()T{return b.V}','func (b *Box[T]) Set(v T){b.V=v}','func New[T any](v T)*Box[T]{return &Box[T]{V:v}}','type Pair[K comparable,V any] struct{ Key K; Value V }','func NewPair[K comparable,V any](k K,v V)Pair[K,V]{return Pair[K,V]{k,v}}','func Sum[T ~int|~int8|~int16|~int32|~int64|~uint|~uint8|~uint16|~uint32|~uint64|~float32|~float64](a,b T)T{return a+b}','func First[T any](a []T)T{return a[0]}','func CopyMap[K comparable,V any](m map[K]V)map[K]V{r:=make(map[K]V);for k,v:=range m{r[k]=v};return r}','func Apply[T,U any](v T,f func(T)U)U{return f(v)}','type List[T any] struct{ V T; Next *List[T] }','func Head[T any](v T)*List[T]{return &List[T]{V:v}}','func Nest[T any](v T)Box[Box[T]]{return Box[Box[T]]{V:Box[T]{V:v}}}','func Identity[T any](v T)T{return v}','func Recursive[T any](x T,n int)T{if n==0{return x};return Recursive(x,n-1)}','type Slice[T any] []T','func (s Slice[T]) First()T{return s[0]}','func MakeSlice[T any](v T)Slice[T]{return Slice[T]{v}}']
 cases=[]
 for k,t in enumerate(types[j:j+4]):
  T=f'N{k}';decls.append(f'type {T} {t}')
  forms=[('Box',f'b:=New({T}(2));if b.Get()!=2{{t.Fatal(b)}}'),('Pointer',f'b:=New({T}(2));b.Set(3);if b.Get()!=3{{t.Fatal(b)}}'),('Pair',f'p:=NewPair("a",{T}(4));if p.Key!="a"||p.Value!=4{{t.Fatal(p)}}'),('Sum',f'if Sum({T}(2),{T}(3))!=5{{t.Fatal("sum")}}'),('First',f'if First([]{T}{{2,3}})!=2{{t.Fatal("first")}}'),('Map',f'm:=CopyMap(map[string]{T}{{"x":2}});if m["x"]!=2{{t.Fatal(m)}}'),('Callback',f'if Apply({T}(3),func(v {T})bool{{return v==3}})!=true{{t.Fatal("callback")}}'),('RecursiveType',f'n:=Head({T}(3));n.Next=Head({T}(4));if n.Next.V!=4{{t.Fatal(n)}}'),('Nested',f'b:=Nest({T}(4));if b.V.V!=4{{t.Fatal(b)}}'),('Explicit',f'if Identity[{T}](5)!=5{{t.Fatal("id")}}'),('FunctionValue',f'f:=Identity[{T}];if f(3)!=3{{t.Fatal("fn")}}'),('Recursive',f'if Recursive({T}(7),3)!=7{{t.Fatal("rec")}}'),('NamedGenericSlice',f'a:=MakeSlice({T}(5));if a.First()!=5{{t.Fatal(a)}}')]
  for label,body in forms:cases.append((f'{label}_{k}',body))
 fixture(f'generics{j//4}',[],decls,cases)
# Named integer and floating types exercise formatting rather than primitive
# values only. Include escaping, zero padding and sign behavior.
for j in range(0,len(types),3):
 decls=[];cases=[]
 for k,t in enumerate(types[j:j+3]):
  T=f'N{k}';decls.append(f'type {T} {t}')
  patterns=[('%v','7'),('%8v','       7'),('%-8v','7       '),('x=%v%%','x=7%')]
  if t.startswith('float'):patterns += [('%.2f','7.00'),('%08.2f','00007.00'),('%.1e','7.0e+00'),('%.2g','7')]
  else:patterns += [('%d','7'),('%04d','0007'),('%x','7'),('%b','111')]
  for i,(fmt,want) in enumerate(patterns):
   import json
   n=f'Format{k}_{i}';decls.append(f'func {n}(v {T})string{{return fmt.Sprintf({json.dumps(fmt)},v)}}');cases.append((f'Format_{k}_{i}',f'if {n}(7)!={json.dumps(want)}{{t.Fatal({n}(7))}}'))
 fixture(f'formatting{j//3}',['fmt'],decls,cases)
# Synchronous callbacks with 0,1,2 arguments, break/continue, assignment and
# nested loops. Test variable lifetimes and different named element types.
for j in range(0,len(types),3):
 decls=[];cases=[]
 for k,t in enumerate(types[j:j+3]):
  T=f'N{k}';decls.append(f'type {T} {t}');decls.append(f'func seq{k}(a []{T})func(func({T})bool){{return func(yield func({T})bool){{for _,x:=range a{{if !yield(x){{return}}}}}}}}')
  decls.append(f'func seqPair{k}(a []{T})func(func(int,{T})bool){{return func(yield func(int,{T})bool){{for i,x:=range a{{if !yield(i,x){{return}}}}}}}}')
  forms=[('Sum',f's:={T}(0);for v:=range seq{k}([]{T}{{1,2,3}}){{s+=v}};if s!=6{{t.Fatal(s)}}'),('Break',f's:={T}(0);for v:=range seq{k}([]{T}{{1,2,3}}){{if v==2{{break}};s+=v}};if s!=1{{t.Fatal(s)}}'),('Continue',f's:={T}(0);for v:=range seq{k}([]{T}{{1,2,3}}){{if v==2{{continue}};s+=v}};if s!=4{{t.Fatal(s)}}'),('Pair',f's:=0;for i,v:=range seqPair{k}([]{T}{{1,2,3}}){{s+=i+int(v)}};if s!=9{{t.Fatal(s)}}'),('Assign',f'var v {T};for v=range seq{k}([]{T}{{1,2,3}}){{}};if v!=3{{t.Fatal(v)}}'),('Discard',f'n:=0;for range seq{k}([]{T}{{1,2,3}}){{n++}};if n!=3{{t.Fatal(n)}}'),('Empty',f'n:=0;for range seq{k}(nil){{n++}};if n!=0{{t.Fatal(n)}}'),('Nested',f's:=0;for v:=range seq{k}([]{T}{{1,2,3}}){{for i:=range 2{{s+=int(v)+i}}}};if s!=15{{t.Fatal(s)}}')]
  for label,body in forms:cases.append((f'{label}_{k}',body))
 fixture(f'iterators{j//3}',[],decls,cases)
# Integer oracle vectors are generated with independent Python integer arithmetic.
# Go's quotient truncates toward zero; Euclidean modulus is always nonnegative.
rng=random.Random(907);decls=['func parse(s string)*big.Int{n,ok:=new(big.Int).SetString(s,10);if !ok{panic("parse")};return n}','func Add(a,b string)string{return new(big.Int).Add(parse(a),parse(b)).String()}','func Sub(a,b string)string{return new(big.Int).Sub(parse(a),parse(b)).String()}','func Mul(a,b string)string{return new(big.Int).Mul(parse(a),parse(b)).String()}','func Quo(a,b string)string{return new(big.Int).Quo(parse(a),parse(b)).String()}','func Rem(a,b string)string{return new(big.Int).Rem(parse(a),parse(b)).String()}','func Div(a,b string)string{return new(big.Int).Div(parse(a),parse(b)).String()}','func Mod(a,b string)string{return new(big.Int).Mod(parse(a),parse(b)).String()}','func Shift(a string,n uint)string{return new(big.Int).Rsh(parse(a),n).String()}'];cases=[]
for i in range(20):
 a=rng.getrandbits(30+i*5)*(-1 if i&1 else 1);b=(rng.getrandbits(15+i*2) or 1)*(-1 if i&2 else 1);q=abs(a)//abs(b)*(-1 if (a<0)!=(b<0) else 1);m=a%abs(b);d=(a-m)//b
 for label,w in [('Add',a+b),('Sub',a-b),('Mul',a*b),('Quo',q),('Rem',a-q*b),('Div',d),('Mod',m)]:cases.append((f'{label}_{i}',f'if {label}("{a}","{b}")!="{w}"{{t.Fatal({label}("{a}","{b}"))}}'))
 cases.append((f'Shift_{i}',f'if Shift("{a}",{i})!="{a>>i}"{{t.Fatal("shift")}}'))
fixture('bigints',['math/big'],decls,cases)
# Language constructs with independent semantics. These exercise large code
# bodies, interfaces, pointers, value receivers and control flow, not new APIs.
for j in range(0,len(types),3):
 decls=[];cases=[]
 for k,t in enumerate(types[j:j+3]):
  T=f'N{k}';B=f'Box{k}';decls.extend([f'type {T} {t}',f'type {B} struct{{V {T}}}',f'func (b {B}) Value(){T}{{return b.V}}',f'func (b *{B}) Set(v {T}){{b.V=v}}'])
  forms=[('Interface',f'var a interface{{Value() {T}}}={B}{{3}};if a.Value()!=3{{t.Fatal(a)}}'),('Assertion',f'var a interface{{}}={B}{{4}};b,ok:=a.({B});if !ok||b.V!=4{{t.Fatal(a)}}'),('TypeSwitch',f'var a interface{{}}={T}(3);switch v:=a.(type){{case {T}:if v!=3{{t.Fatal(v)}};default:t.Fatal("type")}}'),('Pointer',f'a:={B}{{1}};b:=&a;b.Set(4);if a.V!=4{{t.Fatal(a)}}'),('ValueCopy',f'a:={B}{{1}};b:=a;b.V=4;if a.V!=1{{t.Fatal(a)}}'),('Closure',f'a:={T}(1);f:=func(){T}{{a++;return a}};if f()!=2||f()!=3{{t.Fatal(a)}}'),('Defer',f'a:={T}(0);func(){{defer func(){{a+=2}}();a++}}();if a!=3{{t.Fatal(a)}}'),('Recover',f'a:={T}(0);func(){{defer func(){{if recover()!=nil{{a=3}}}}();panic("x")}}();if a!=3{{t.Fatal(a)}}'),('Array',f'a:=[3]{T}{{1,2,3}};b:=a;b[0]=4;if a[0]!=1{{t.Fatal(a)}}'),('SliceAlias',f'a:=[]{T}{{1,2,3}};b:=a[1:];b[0]=4;if a[1]!=4{{t.Fatal(a)}}')]
  for label,body in forms:cases.append((f'{label}_{k}',body))
 fixture(f'language{j//3}',[],decls,cases)
root.joinpath('manifest.tsv').write_text('fixture\ttests\n'+''.join(f'{n}\t{c}\n' for n,c in manifest))
print(f'{len(manifest)} packages; {sum(c for _,c in manifest)} test functions')
