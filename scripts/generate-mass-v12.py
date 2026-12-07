#!/usr/bin/env python3
"""Deterministic, executable baseline-language matrix, default migration mode."""
import pathlib,random,json,base64,struct,math,urllib.parse
root=pathlib.Path(__file__).resolve().parents[1]/'examples/mass_v12'
root.mkdir(exist_ok=True);rng=random.Random(1212);manifest=[]
def q(s):return json.dumps(s,ensure_ascii=False)
def arr(a):return '[]int{'+','.join(map(str,a))+'}'
def fixture(name,src,tests):
 p=root/name;p.mkdir(exist_ok=True);(p/'main.go').write_text('package '+name+'\n'+src+'\n');(p/'main_test.go').write_text('package '+name+'\nimport "testing"\n'+'\n'.join('func TestCase%03d(t *testing.T){%s}'%(i,code) for i,code in enumerate(tests))+'\n');manifest.append((name,len(tests)))
# 12 families of everyday Go programs, varying both inputs and code paths.
fixture('operators', '''type Count uint64
func Run(a,b uint64,k uint) (uint64,uint64,uint64,uint64,uint64,bool){return (a+b)*3,a^b,a&^b,1<<k,CountShift(k),a>b&&b!=0||a==0}
func CountShift(n uint)uint64{return 1<<n}''', [f'a,b,c,d,e,f:=Run({a},{b},{k});if a!={(a+b)*3%2**64}||b!={a^b}||c!={a&~b}||d!={(1<<k)%2**64}||e!={(1<<k)%2**64}||f!={str((a>b and b!=0) or a==0).lower()}{{t.Fatal(a,b,c,d,e,f)}}' for a,b,k in [(rng.randrange(2**62),rng.randrange(2**62),rng.randrange(0,66)) for _ in range(80)]])
# Labeled continue, fallthrough, integer range, goto, named return and deferred cleanup.
def control(n):
 r=0
 for i in range(n):
  if i%3==0:continue
  for j in range(3):
   if j==2:break
   r+=i+j
 if n%2==0:r+=10
 r+=3
 return r+1
fixture('controlflow','''func Run(n int)(out int){defer func(){out++}();Outer:for i:=range n{if i%3==0{continue Outer};for j:=0;j<4;j++{if j==2{break};out+=i+j}};switch n%2{case 0:out+=10;fallthrough;default:out+=3};goto Done;Done:return}''',[f'if v:=Run({n});v!={control(n)}{{t.Fatal(v)}}' for n in range(80)])
# Value receivers, pointer receivers, embedding, copied arrays and aliased slices.
fixture('structmethods','''type Point struct{X,Y int};func(p Point) Sum()int{return p.X+p.Y};func(p *Point) Move(d int){p.X+=d;p.Y-=d};type Item struct{Point;Label string};func Run(a,b,d int)(int,int,int,int){p:=Item{Point:Point{a,b},Label:"x"};q:=p;q.Move(d);v:=[2]int{p.X,p.Y};w:=v;w[0]+=d;s:=v[:];s[1]+=d;return q.Sum(),p.Sum(),w[0],v[1]}''',[f'a,b,c,d:=Run({a},{b},{d});if a!={a+b}||b!={a+b}||c!={a+d}||d!={b+d}{{t.Fatal(a,b,c,d)}}' for a,b,d in [(rng.randrange(-5000,5000),rng.randrange(-5000,5000),rng.randrange(-100,100)) for _ in range(80)]])
fixture('interfacecalls','''type Num int;func(n Num) Value()int{return int(n)};type Valuer interface{Value()int};type F func(int)int;func Sum(xs ...int)(r int){for _,x:=range xs{r+=x};return};func Run(n int)(int,int,bool){var v Valuer=Num(n);var x interface{}=v;f:=F(func(a int)int{return a+n});method:=Num.Value;switch q:=x.(type){case Num:z,ok:=x.(Valuer);return Sum(f(1),method(q),z.Value()),q.Value(),ok;default:return 0,0,false}}''',[f'a,b,c:=Run({n});if a!={3*n+1}||b!={n}||!c{{t.Fatal(a,b,c)}}' for n in range(-40,40)])
# Array conversion must copy and must panic for short input; [0] conversion is valid.
fixture('arrayvalues','''type Triple [3]int;type List []int;func Run(a List)(Triple,int){v:=Triple(a);a[0]+=100;return v,a[0]};func Short(a []int)(panicked bool){defer func(){panicked=recover()!=nil}();_=[3]int(a);return};func Zero(a []int)[0]int{return [0]int(a)}''',[f'a:=List{{{x},{y},{z},99}};v,w:=Run(a);if v!=(Triple{{{x},{y},{z}}})||w!={x+100}||a[0]!={x+100}||!Short([]int{{1,2}})||Short([]int{{1,2,3}})||Zero(nil)!=([0]int{{}}){{t.Fatal(v,w)}}' for x,y,z in [(rng.randrange(-100,100),rng.randrange(-100,100),rng.randrange(-100,100)) for _ in range(80)]])
# Generic functions with private names and concrete inferred and explicit args.
fixture('genericbasic','''func fold[T any](xs []T,zero T,op func(T,T)T)T{for _,v:=range xs{zero=op(zero,v)};return zero};func pick[T comparable](a,b T)bool{return a==b};func Run(a,b int,s string)(int,string,bool){return fold([]int{a,b},0,func(x,y int)int{return x+y}),fold[string]([]string{s,"!"},"",func(x,y string)string{return x+y}),pick(a,b)}''',[f'a,b,c:=Run({a},{b},{q(s)});if a!={a+b}||b!={q(s+"!")}||c!={str(a==b).lower()}{{t.Fatal(a,b,c)}}' for a,b,s in [(rng.randrange(-10,10),rng.randrange(-10,10),rng.choice(['','a','世界','é'])) for _ in range(80)]])
# Formatting of maps, nested values, spacing and literal %v.
fixture('formatvalues','''import "fmt"
type Record struct{N int;S string};func Run(n int,s string)(string,string,string,string,string){r:=Record{n,s};m:=map[string]int{"z":n,"a":-n};return fmt.Sprint(n,n,s,n),fmt.Sprintln(s,n,true),fmt.Sprintf("record=%v",r),fmt.Sprintf("%v",[]Record{r,r}),fmt.Sprint(m)}''',[f'a,b,c,d,e:=Run({n},{q(s)});if a!={q(str(n)+" "+str(n)+s+str(n))}||b!={q(s+" "+str(n)+" true\n")}||c!={q("record={"+str(n)+" "+s+"}")}||d!={q("[{"+str(n)+" "+s+"} {"+str(n)+" "+s+"}]")}||e!={q("map[a:"+str(-n)+" z:"+str(n)+"]")}{{t.Fatal(a,b,c,d,e)}}' for n,s in [(rng.randrange(-1000,1000),rng.choice(['','abc','世界','x y','🙂'])) for _ in range(80)]])
# Standard string/byte processing, regexp, path, strconv, utf8.
fixture('textprocessing','''import("strings";"bytes";"strconv";"unicode/utf8";"regexp";"path")
func Run(n int)(string,int,bool,string,string){s:="item-"+strconv.Itoa(n);v:=strings.ToUpper(s);parts:=strings.Split(v,"-");b:=bytes.Join([][]byte{[]byte(parts[0]),[]byte(parts[1])},[]byte(":"));ok:=regexp.MustCompile("^[A-Z]+:[0-9]+$").Match(b);return string(b),utf8.RuneCountInString("世界"+s),ok,path.Join("/a","..","b",strconv.Itoa(n)),strings.TrimPrefix(s,"item-")}''',[f'a,b,c,d,e:=Run({n});if a!={q("ITEM:"+str(n))}||b!={len("世界item-"+str(n))}||!c||d!={q("/b/"+str(n))}||e!={q(str(n))}{{t.Fatal(a,b,c,d,e)}}' for n in range(80)])
# Stream API: deprecated ReadAll, scanner, buffers, encoding/hex and base64.
fixture('streams','''import("bufio";"bytes";"io/ioutil";"strings";"encoding/base64";"encoding/hex")
func Run(s string)(string,string,string,int){scan:=bufio.NewScanner(strings.NewReader(s));var b bytes.Buffer;n:=0;for scan.Scan(){if n>0{b.WriteByte('|')};b.WriteString(scan.Text());n++};if scan.Err()!=nil{panic(scan.Err())};f:=ioutil.ReadAll;v,e:=f(&b);if e!=nil{panic(e)};return string(v),base64.StdEncoding.EncodeToString(v),hex.EncodeToString(v),n}''',[f'a,b,c,d:=Run({q(s)});if a!={q(v)}||b!={q(base64.b64encode(v.encode()).decode())}||c!={q(v.encode().hex())}||d!={len(lines)}{{t.Fatal(a,b,c,d)}}' for lines in [[rng.choice(['abc','世界','', 'x y','123']) for _ in range(rng.randrange(1,6))] for i in range(80)] for s,v in [('\n'.join(lines)+'\n','|'.join(lines))]])
# JSON interface containers commonly generated by coding assistants.
fixture('dynamicjson','''import "encoding/json"
func Run(n int,s string)(string,float64,string,bool){v:=map[string]interface{}{"n":n,"s":s,"a":[]interface{}{true,nil,n},"obj":map[string]interface{}{"b":false}};raw,e:=json.Marshal(v);if e!=nil{panic(e)};var d map[string]interface{};if e=json.Unmarshal(raw,&d);e!=nil{panic(e)};return string(raw),d["n"].(float64),d["s"].(string),d["a"].([]interface{})[0].(bool)}''',[f'a,b,c,d:=Run({n},{q(s)});if a!={q(json.dumps({"n":n,"s":s,"a":[True,None,n],"obj":{"b":False}},ensure_ascii=False,sort_keys=True,separators=(",",":")))}||b!={n}||c!={q(s)}||!d{{t.Fatal(a,b,c,d)}}' for n,s in [(rng.randrange(-10000,10000),rng.choice(['','abc','世界','é','quote"','\n'])) for _ in range(80)]])
# A practical collection algorithm: sorting, maps, deletion, min/max, slice helpers.
fixture('collectionops','''import("sort";"slices";"maps")
func Run(a []int)([]int,int,int,bool){b:=slices.Clone(a);sort.Slice(b,func(i,j int)bool{return b[i]<b[j]});m:=map[int]int{};for _,v:=range b{m[v]++};c:=maps.Clone(m);delete(c,b[0]);return b,min(b[0],b[len(b)-1]),len(c),slices.Contains(a,b[0])};func Same(a,b []int)bool{if len(a)!=len(b){return false};for i,x:=range a{if x!=b[i]{return false}};return true}''',[f'a,b,c,d:=Run({arr(v)});if !Same(a,{arr(sorted(v))})||b!={min(v)}||c!={len(set(v))-1}||!d{{t.Fatal(a,b,c,d)}}' for v in [[rng.randrange(-20,21) for _ in range(rng.randrange(1,15))] for _ in range(80)]])
# Practical recursion and closure: gcd, Fibonacci, binary search, sum.
def fib(n):
 a,b=0,1
 for _ in range(n):a,b=b,a+b
 return a
fixture('algorithms','''func fib(n int)int{if n<2{return n};return fib(n-1)+fib(n-2)};func gcd(a,b int)int{for b!=0{a,b=b,a%b};return a};func Search(a []int,x int)int{lo,hi:=0,len(a);for lo<hi{m:=lo+(hi-lo)/2;if a[m]<x{lo=m+1}else{hi=m}};if lo<len(a)&&a[lo]==x{return lo};return -1};func Run(a,b,n int)(int,int,int){s:=0;add:=func(v int){s+=v};for i:=0;i<n;i++{add(i)};return gcd(a,b),fib(n),s}''',[f'a,b,c:=Run({a},{b},{n});if a!={math.gcd(a,b)}||b!={fib(n)}||c!={n*(n-1)//2}||Search([]int{{1,3,7,9}},7)!=2||Search([]int{{1,3,7,9}},4)!=-1{{t.Fatal(a,b,c)}}' for a,b,n in [(rng.randrange(1,1000),rng.randrange(1,1000),rng.randrange(0,12)) for _ in range(80)]])
# Captured variables from range and three-clause loops, pointer identity and closures.
fixture('closureloops','''func Run(n int)int{var fs []func()int;var ptrs []*int;for i:=0;i<n;i++{fs=append(fs,func()int{return i})};for _,v:=range []int{n,n+1,n+2}{ptrs=append(ptrs,&v)};out:=0;for _,f:=range fs{out+=f()};for _,p:=range ptrs{out+=*p};return out}''',[f'if v:=Run({n});v!={n*(n-1)//2+3*n+3}{{t.Fatal(v)}}' for n in range(60)])
# Defer arguments are evaluated immediately; deferred calls run LIFO and can recover.
fixture('panicdefer','''func Run(n int)(out int){defer func(v int){out=out*10+v}(n%10);defer func(){if recover()!=nil{out+=2}}();out=n;if n%2==0{panic("example")};return}''',[f'if v:=Run({n});v!={(n+(2 if n%2==0 else 0))*10+n%10}{{t.Fatal(v)}}' for n in range(60)])
# Type aliases, constants/iota, integer conversions and nil checks.
fixture('typebasics','''type ID=int64;type Named ID;const(A=1<<iota;B;C);type Record struct{ID ID;Flags int};func Run(n int64)(ID,int,bool){p:=new(Record);p.ID=ID(Named(n));p.Flags=A|C;v:=*p;v.Flags&^=A;var z *Record;return v.ID,v.Flags,z==nil&&B==2}''',[f'a,b,c:=Run({n});if a!={n}||b!=4||!c{{t.Fatal(a,b,c)}}' for n in [rng.randrange(-2**50,2**50) for _ in range(60)]])
# Deterministic time calculations, without time.Now or scheduling.
fixture('timecalc','''import "time"
func Run(n int)(int,string,int64){d:=time.Date(2024,time.February,28,12,0,0,0,time.UTC).Add(time.Duration(n)*time.Hour);s:=d.Format("2006-01-02");p,e:=time.Parse("2006-01-02",s);if e!=nil{panic(e)};return d.Hour(),s,p.Unix()}''',[f'a,b,c:=Run({n});if a!={d.hour}||b!={q(d.strftime("%Y-%m-%d"))}||c!={int(d.replace(hour=0,minute=0,second=0,microsecond=0).timestamp())}{{t.Fatal(a,b,c)}}' for n in range(-30,30) for d in [__import__('datetime').datetime(2024,2,28,12,tzinfo=__import__('datetime').timezone.utc)+__import__('datetime').timedelta(hours=n)]])
# Bit operations, math functions and numeric conversions.
fixture('mathapi','''import("math";"math/bits")
func Run(n uint64,k int)(int,uint64,float64,float64){return bits.OnesCount64(n),bits.RotateLeft64(n,k),math.Abs(float64(k)),math.Sqrt(81)+math.Floor(float64(k)/3)}''',[f'a,b,c,d:=Run({n},{k});if a!={n.bit_count()}||b!={((n<<(k%64))|(n>>(64-k%64)))%2**64}||c!={abs(k)}||d!={9+math.floor(k/3)}{{t.Fatal(a,b,c,d)}}' for n,k in [(rng.randrange(2**64),rng.randrange(-100,101)) for _ in range(60)]])
# Rune iteration, index versus code-point length and basic string conversions.
fixture('runes','''import "unicode/utf8"
func Run(s string)(int,int,int,string){n,sum:=0,0;var out []rune;for i,r:=range s{n++;sum+=i;out=append(out,r)};return n,sum,utf8.RuneCountInString(s),string(out)}''',[f'a,b,c,d:=Run({q(s)});if a!={len(s)}||b!={sum(len(s[:i].encode()) for i in range(len(s)))}||c!={len(s)}||d!={q(s)}{{t.Fatal(a,b,c,d)}}' for s in [''.join(rng.choice(['x','é','界','🙂']) for _ in range(rng.randrange(0,8))) for _ in range(60)]])
# Zero values, named maps, aliasing, clear and comma-ok assertions.
fixture('mapzero','''type M map[string]int;func Run(n int)(int,bool,int,int){var empty M;z,ok:=empty["x"];m:=M{"x":n,"y":2};a:=m;a["x"]++;v:=m["x"];delete(a,"y");clear(a);return z,ok,v,len(m)}''',[f'a,b,c,d:=Run({n});if a!=0||b||c!={n+1}||d!=0{{t.Fatal(a,b,c,d)}}' for n in range(-30,30)])
# Mixed errors, Stringer and field-name formatting, typed nil (known receiver).
fixture('errorsfmt','''import("fmt";"errors")
type E struct{Text string};func(e *E)Error()string{return e.Text};type Number int;func(n Number)String()string{return fmt.Sprintf("n=%d",int(n))};type R struct{N int;S string};func Run(n int)(string,string,bool,string){base:=errors.New("bad");e:=fmt.Errorf("code %d: %w",n,base);var p *E;var x error=p;return e.Error(),fmt.Sprint(Number(n),x),errors.Is(e,base),fmt.Sprintf("%+v",R{n,"x"})}''',[f'a,b,c,d:=Run({n});if a!={q("code "+str(n)+": bad")}||b!={q("n="+str(n)+" <nil>")}||!c||d!={q("{N:"+str(n)+" S:x}")}{{t.Fatal(a,b,c,d)}}' for n in range(-30,30)])
(root/'manifest.tsv').write_text('fixture\ttests\n'+''.join(f'{n}\t{c}\n' for n,c in manifest));print('fixtures',len(manifest),'tests',sum(c for _,c in manifest))
