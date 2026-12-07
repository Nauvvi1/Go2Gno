"""Hand-written Go program corpus, independent of existing Go2Gno fixtures.
Variants use two input values only where the source has a numeric placeholder.
All examples are trusted deterministic programs; negatives are never executed.
"""
import json
CASES=[]
def add(name, group, imports, body, decl='', variants=(3,17)):
    for n in (variants if '$N' in body+decl else (None,)):
        ident=name if n is None else f'{name}-{n}'
        src='package main\n'+('import (\n'+'\n'.join(json.dumps(x) for x in imports.split())+'\n)\n' if imports else '')+decl+'\nfunc main(){\n'+body+'\n}\n'
        if n is not None: src=src.replace('$N',str(n))
        CASES.append(dict(id=ident,group=group,kind='positive',files={'main.go':src}))
def a(name, imports, body, decl='', group='language'): add(name,group,imports,body,decl)
# Ordinary AI-style snippets: each entry has a different program shape.
a('fibonacci','fmt','fmt.Println(fib($N))','func fib(n int) int {if n<2{return n};return fib(n-1)+fib(n-2)}')
a('factorial','fmt','x:=1;for i:=2;i<=$N;i++{x*=i};fmt.Println(x)')
a('prime-sieve','fmt','n:=$N+10; flags:=make([]bool,n+1);for i:=2;i<=n;i++{if !flags[i]{fmt.Print(i," ");for j:=i*i;j<=n;j+=i{flags[j]=true}}};fmt.Println()')
a('gcd','fmt','fmt.Println(gcd($N*12,18))','func gcd(a,b int)int{for b!=0{a,b=b,a%b};return a}')
a('binary-search','fmt sort','a:=[]int{1,2,4,8,16,32};i:=sort.SearchInts(a,$N);fmt.Println(i)')
a('matrix-product','fmt','a:=[2][2]int{{1,$N},{3,4}};b:=[2][2]int{{3,1},{2,2}};var c [2][2]int;for i:=range a{for j:=range b[0]{for k:=range a[i]{c[i][j]+=a[i][k]*b[k][j]}}};fmt.Println(c)')
a('stack','fmt','s:=Stack{};s.Push($N);s.Push(7);fmt.Println(s.Pop(),s.Pop(),len(s))','type Stack []int\nfunc(s *Stack)Push(v int){*s=append(*s,v)}\nfunc(s *Stack)Pop()int{a:=*s;v:=a[len(a)-1];*s=a[:len(a)-1];return v}')
a('linked-list','fmt','root:=&Node{$N,&Node{2,nil}};for p:=root;p!=nil;p=p.Next{fmt.Println(p.V)}','type Node struct{V int;Next *Node}')
a('tree-traverse','fmt','t:=&Tree{$N,&Tree{1,nil,nil},&Tree{2,nil,nil}};fmt.Println(sum(t))','type Tree struct{V int;L,R *Tree};func sum(t *Tree)int{if t==nil{return 0};return t.V+sum(t.L)+sum(t.R)}')
a('word-count','fmt strings sort','m:=map[string]int{};for _,w:=range strings.Fields("go gno go test GNO"){m[strings.ToLower(w)]++};k:=[]string{};for w:=range m{k=append(k,w)};sort.Strings(k);for _,w:=range k{fmt.Println(w,m[w])}')
a('dedup','fmt','a:=[]int{$N,2,2,$N,5};seen:=map[int]bool{};out:=[]int{};for _,n:=range a{if !seen[n]{out=append(out,n);seen[n]=true}};fmt.Println(out)')
a('merge','fmt','a:=[]int{1,4,8};b:=[]int{2,3,$N+9};r:=[]int{};for len(a)>0&&len(b)>0{if a[0]<b[0]{r=append(r,a[0]);a=a[1:]}else{r=append(r,b[0]);b=b[1:]}};r=append(r,a...);r=append(r,b...);fmt.Println(r)')
a('palindrome','fmt strings','for _,s:=range []string{"Racecar","hello","топот"}{r:=[]rune(strings.ToLower(s));ok:=true;for i:=0;i<len(r)/2;i++{if r[i]!=r[len(r)-1-i]{ok=false}};fmt.Println(ok)}')
a('range-labels','fmt','sum:=0;outer:for i:=0;i<$N;i++{for j:=0;j<3;j++{if i==2{continue outer};if i==5{break outer};sum+=i+j}};fmt.Println(sum)')
a('goto','fmt','i:=$N;again: i--;if i>0{goto again};fmt.Println(i)')
a('iota','fmt','fmt.Println(A,B,C,Mask)','const(A=iota;B;C;Mask=1<<iota)')
a('named-types','fmt','x:=Cents($N);fmt.Println(x.Dollars(),int(x))','type Cents int;func(c Cents)Dollars()float64{return float64(c)/100}')
a('embedded-method','fmt','p:=Person{Base:Base{Name:"Ada"},Age:$N};fmt.Println(p.Greet(),p.Age)','type Base struct{Name string};func(b Base)Greet()string{return "Hi "+b.Name};type Person struct{Base;Age int}')
a('interfaces','fmt','var s Shape=Rect{$N,2};fmt.Println(s.Area());s=Square{3};fmt.Println(s.Area())','type Shape interface{Area()int};type Rect struct{W,H int};func(r Rect)Area()int{return r.W*r.H};type Square struct{N int};func(s Square)Area()int{return s.N*s.N}')
a('method-value','fmt','v:=Counter{$N};f:=v.Inc;f();f();fmt.Println(v.N)','type Counter struct{N int};func(c *Counter)Inc(){c.N++}')
a('method-expression','fmt','v:=Counter{$N};f:=(*Counter).Inc;f(&v);fmt.Println(v.N)','type Counter struct{N int};func(c *Counter)Inc(){c.N++}')
a('typed-nil','fmt','var p *T;var x any=p;fmt.Println(x==nil,p==nil);_,ok:=x.(*T);fmt.Println(ok)','type T struct{N int}')
a('type-switch','fmt','for _,v:=range []any{$N,"x",true,nil}{switch x:=v.(type){case int:fmt.Println(x+1);case string:fmt.Println(len(x));case nil:fmt.Println("nil");default:fmt.Println("other")}}')
a('closure-factory','fmt','f:=counter($N);fmt.Println(f(),f(),f())','func counter(n int)func()int{return func()int{n++;return n}}')
a('loop-closure','fmt','fs:=[]func()int{};for i:=0;i<$N;i++{fs=append(fs,func()int{return i})};fmt.Println(fs[0](),fs[len(fs)-1]())')
a('range-closure','fmt','fs:=[]func()int{};for _,v:=range []int{$N,5,7}{fs=append(fs,func()int{return v})};fmt.Println(fs[0](),fs[1](),fs[2]())')
a('defer-order','fmt','defer fmt.Println("last",$N);defer fmt.Println("second");fmt.Println("first")')
a('defer-named-return','fmt','fmt.Println(f($N))','func f(n int)(r int){defer func(){r+=2}();return n*2}')
a('recover','fmt','fmt.Println(f($N))','func f(n int)(v int){defer func(){if recover()!=nil{v=n}}();panic("boom")}')
a('variadic','fmt','a:=[]int{$N,1,2};fmt.Println(sum(a...),sum())','func sum(v ...int)int{s:=0;for _,n:=range v{s+=n};return s}')
a('swap-pointer','fmt','a,b:=$N,9;swap(&a,&b);fmt.Println(a,b)','func swap(a,b *int){*a,*b=*b,*a}')
a('slice-alias','fmt','a:=[]int{$N,2,3,4};b:=a[1:3];b[0]=9;copy(a[1:],a[:3]);fmt.Println(a,b)')
a('slice-full','fmt','a:=[]int{$N,2,3};b:=a[:1:1];b=append(b,9);fmt.Println(a,b,cap(b))')
a('slice-array-copy','fmt','s:=[]int{$N,2,3};a:=[2]int(s);s[0]=9;fmt.Println(a,s)')
a('slice-array-alias','fmt','s:=[]int{$N,2,3};a:=(*[2]int)(s);a[0]=9;fmt.Println(s[0])')
a('map-nil','fmt','var m map[string]int;v,ok:=m["x"];fmt.Println(v,ok,m==nil);delete(m,"x")')
a('map-clear','fmt','m:=map[string]int{"a":$N};clear(m);fmt.Println(len(m));s:=[]int{1,2};clear(s);fmt.Println(s)')
a('map-struct-key','fmt','m:=map[Key]string{{1,2}:"a"};fmt.Println(m[Key{1,2}],m[Key{2,1}])','type Key struct{X,Y int}')
a('complex-arithmetic','fmt','z:=complex(float64($N),2);fmt.Println(real(z*z),imag(z*z))')
a('generic-stack','fmt','s:=Stack[int]{};s.Push($N);fmt.Println(s.Pop());t:=Stack[string]{};t.Push("hi");fmt.Println(t.Pop())','type Stack[T any] []T;func(s *Stack[T])Push(v T){*s=append(*s,v)};func(s *Stack[T])Pop()T{a:=*s;v:=a[len(a)-1];*s=a[:len(a)-1];return v}',group='generics')
a('generic-map','fmt','fmt.Println(Map([]int{$N,2},func(v int)string{return fmt.Sprint(v*2)}))','func Map[A,B any](s []A,f func(A)B)[]B{r:=make([]B,len(s));for i,v:=range s{r[i]=f(v)};return r}',group='generics')
a('generic-filter','fmt','fmt.Println(Filter([]int{$N,2,3},func(v int)bool{return v%2!=0}))','func Filter[T any](s []T,f func(T)bool)[]T{var r []T;for _,v:=range s{if f(v){r=append(r,v)}};return r}',group='generics')
a('generic-reduce','fmt','fmt.Println(Reduce([]int{$N,2,3},0,func(a,b int)int{return a+b}))','func Reduce[T,U any](s []T,z U,f func(U,T)U)U{for _,v:=range s{z=f(z,v)};return z}',group='generics')
a('generic-pair','fmt','p:=Pair[int,string]{$N,"hi"};fmt.Println(p.First,p.Second)','type Pair[A,B any]struct{First A;Second B}',group='generics')
a('generic-zero','fmt','fmt.Println(Zero[int](),Zero[string]())','func Zero[T any]()T{var v T;return v}',group='generics')
a('generic-order','fmt cmp','fmt.Println(Min($N,2),Min("b","a"))','func Min[T cmp.Ordered](a,b T)T{if a<b{return a};return b}',group='generics')
a('generic-tree','fmt','n:=&Node[int]{$N,&Node[int]{2,nil}};fmt.Println(n.V,n.Next.V)','type Node[T any]struct{V T;Next *Node[T]}',group='generics')
a('generic-function-value','fmt','f:=Id[int];fmt.Println(f($N))','func Id[T any](v T)T{return v}',group='generics')
a('generic-local-type','fmt','type Local int;fmt.Println(Id(Local($N)))','func Id[T any](v T)T{return v}',group='generics')
a('generic-constraint-method','fmt','fmt.Println(Max(Num($N),Num(9)))','type Num int;func(n Num)Less(v Num)bool{return n<v};type Ordered[T any]interface{Less(T)bool};func Max[T Ordered[T]](a,b T)T{if a.Less(b){return b};return a}',group='generics')
a('range-over-func','fmt','s:=0;for v:=range seq($N){s+=v;if v==4{break}};fmt.Println(s)','func seq(n int)func(func(int)bool){return func(y func(int)bool){for i:=0;i<n;i++{if !y(i){return}}}}',group='generics')
# Standard library combinations and API probes.
def api(name, imports, body, decl=''): a(name,imports,body,decl,'stdlib')
api('format-flags','fmt','fmt.Printf("%#x|%+08d|% 6d|%08.2f|%.2s|%q|%c\\n",$N,$N,-$N,1.25,"世界a","a\\n",65)')
api('format-indexed','fmt','fmt.Println(fmt.Sprintf("%[2]d/%[1]d",$N,9))')
api('format-runtime','fmt','f:="%d-%s";fmt.Println(fmt.Sprintf(f,$N,"x"))')
api('format-dynamic-star','fmt','fmt.Println(fmt.Sprintf("%*.*f",$N,2,1.25))')
api('format-bool','fmt','fmt.Printf("%t %T %v\\n",true,true,true)')
api('format-struct-sharp','fmt','fmt.Printf("%#v\\n",R{$N,"a"})','type R struct{N int;S string}')
api('format-interface-value','fmt','var v any=$N;fmt.Printf("%v/%T\\n",v,v)')
api('format-stringer','fmt','fmt.Println(X($N));fmt.Printf("%s\\n",X($N))','type X int;func(x X)String()string{return fmt.Sprintf("x=%d",int(x))}')
api('format-errorf','fmt errors','e:=errors.New("bad");w:=fmt.Errorf("%d: %w",$N,e);fmt.Println(w,errors.Is(w,e),errors.Unwrap(w))')
api('format-fprintf','fmt bytes','var b bytes.Buffer;n,e:=fmt.Fprintf(&b,"%d-%s",$N,"ok");fmt.Println(b.String(),n,e==nil)')
api('format-scan','fmt','var n int;var s string;k,e:=fmt.Sscanf("12 hello","%d %s",&n,&s);fmt.Println(n,s,k,e==nil)')
api('format-append','fmt','fmt.Println(string(fmt.Appendf([]byte("x"),"%d",$N)))')
api('strings-replacer','fmt strings','r:=strings.NewReplacer("a","X","世界","Y");fmt.Println(r.Replace("a世界ab"))')
api('strings-cut','fmt strings','a,b,c:=strings.Cut("left:right",":");fmt.Println(a,b,c);a,c=strings.CutPrefix(a,"le");fmt.Println(a,c)')
api('strings-compare','fmt strings','fmt.Println(strings.Compare("a","b"),strings.EqualFold("Σ","σ"),strings.Count("ababa","ba"))')
api('strings-split-join','fmt strings','fmt.Println(strings.Join(strings.SplitN("a:b:c",":",2),"|"),strings.Fields("a  β\t c"))')
api('strings-trim-map','fmt strings unicode','fmt.Println(strings.TrimSpace("\t a \n"),strings.Map(func(r rune)rune{return unicode.ToUpper(r)},"abc世界"))')
api('strings-index-func','fmt strings unicode','fmt.Println(strings.IndexFunc("a1b",unicode.IsDigit),strings.LastIndexFunc("a1b2",unicode.IsDigit))')
api('strings-builder','fmt strings','var b strings.Builder;b.WriteString("abc");b.WriteRune(\'界\');b.WriteByte(33);fmt.Println(b.String(),b.Len());b.Reset();fmt.Println(b.Len())')
api('strings-reader','fmt strings io','r:=strings.NewReader("abcdef");b:=make([]byte,2);r.Read(b);r.Seek(1,io.SeekStart);x,_:=io.ReadAll(r);fmt.Println(string(b),string(x))')
api('bytes-buffer','fmt bytes','var b bytes.Buffer;b.WriteString("hello");b.WriteByte(33);s,_:=b.ReadString(\'o\');fmt.Println(s,b.String())')
api('bytes-clone','fmt bytes','a:=[]byte{1,2,3};b:=bytes.Clone(a);b[0]=9;fmt.Println(a,b,bytes.Equal(a,b))')
api('bytes-reader','fmt bytes io','r:=bytes.NewReader([]byte("abc"));p:=make([]byte,2);n,e:=r.ReadAt(p,1);fmt.Println(n,e==nil,string(p));r.Seek(2,io.SeekStart);v,_:=r.ReadByte();fmt.Println(v)')
api('bytes-fields','fmt bytes','fmt.Println(bytes.Fields([]byte("a  b")),string(bytes.Join([][]byte{[]byte("x"),[]byte("y")},[]byte(":"))))')
api('strconv-parse','fmt strconv','i,e:=strconv.ParseInt("-ff",16,16);u,e2:=strconv.ParseUint("ff",16,8);fmt.Println(i,e==nil,u,e2==nil,strconv.FormatInt(int64($N),2))')
api('strconv-float','fmt strconv','f,e:=strconv.ParseFloat("1.2345",64);fmt.Println(e==nil,strconv.FormatFloat(f,\'f\',3,64))')
api('strconv-quote','fmt strconv','s:=strconv.Quote("a\n世界");u,e:=strconv.Unquote(s);fmt.Println(s,u=="a\n世界",e==nil)')
api('strconv-append','fmt strconv','b:=strconv.AppendInt([]byte("n="),int64($N),10);b=strconv.AppendBool(b,true);fmt.Println(string(b))')
api('sort-slice','fmt sort','a:=[]R{{"b",2},{"a",2},{"c",1}};sort.SliceStable(a,func(i,j int)bool{return a[i].V<a[j].V});for _,x:=range a{fmt.Println(x.K)}','type R struct{K string;V int}')
api('sort-interface','fmt sort','a:=sort.IntSlice{3,$N,1};sort.Sort(sort.Reverse(a));fmt.Println([]int(a))')
api('slices-modern','fmt slices','a:=[]int{1,2,2,$N};a=slices.Compact(a);a=slices.Insert(a,1,9);a=slices.Delete(a,0,1);slices.Reverse(a);fmt.Println(a,slices.Contains(a,9),slices.Index(a,2))')
api('slices-sortfunc','fmt slices','a:=[]R{{2,"a"},{1,"b"}};slices.SortFunc(a,func(x,y R)int{return x.N-y.N});fmt.Println(a[0].S,a[1].S)','type R struct{N int;S string}')
api('slices-iterator','fmt slices','a:=slices.Collect(slices.Values([]int{$N,2,3}));fmt.Println(a)')
api('maps-iterator','fmt maps slices','m:=map[string]int{"b":2,"a":$N};fmt.Println(slices.Sorted(maps.Keys(m)))')
api('maps-deletefunc','fmt maps','m:=map[string]int{"a":$N,"b":2};maps.DeleteFunc(m,func(k string,v int)bool{return v%2==0});fmt.Println(m)')
api('math-round','fmt math','fmt.Println(math.Round(-1.5),math.RoundToEven(2.5),math.Trunc(-2.7),math.Mod(17,5))')
api('math-special','fmt math','fmt.Println(math.IsNaN(math.NaN()),math.IsInf(math.Inf(1),1),math.Signbit(math.Copysign(0,-1)))')
api('math-bits','fmt math/bits','x:=uint64($N);fmt.Println(bits.OnesCount64(x),bits.LeadingZeros64(x),bits.RotateLeft64(x,2),bits.ReverseBytes64(x))')
api('big-int','fmt math/big','x:=new(big.Int).Exp(big.NewInt(int64($N)),big.NewInt(9),nil);fmt.Println(x.String(),x.BitLen())')
api('big-rat','fmt math/big','a:=new(big.Rat).SetFrac64(int64($N),7);b:=new(big.Rat).SetFrac64(2,3);fmt.Println(new(big.Rat).Add(a,b).FloatString(5))')
api('big-float','fmt math/big','x:=new(big.Float).SetPrec(100).SetInt64(int64($N));x.Sqrt(x);fmt.Println(x.Text(\'f\',10))')
api('json-struct','fmt encoding/json','b,e:=json.Marshal(R{N:$N,S:"世界"});var r R;e2:=json.Unmarshal(b,&r);fmt.Println(string(b),r.N,r.S,e==nil,e2==nil)','type R struct{N int `json:"n,string"`;S string `json:"s"`;O string `json:"o,omitempty"`}')
api('json-embedded','fmt encoding/json','b,e:=json.Marshal(R{Base:Base{N:$N},S:"hi"});fmt.Println(string(b),e==nil)','type Base struct{N int `json:"n"`};type R struct{Base;S string `json:"s"`}')
api('json-custom','fmt encoding/json','b,e:=json.Marshal(X($N));fmt.Println(string(b),e==nil)','type X int;func(x X)MarshalJSON()([]byte,error){return []byte("42"),nil}')
api('json-raw','fmt encoding/json','m:=map[string]json.RawMessage{"a":json.RawMessage(`{"b":2}`)};b,e:=json.Marshal(m);fmt.Println(string(b),e==nil)')
api('json-dynamic','fmt encoding/json','var v any;e:=json.Unmarshal([]byte(`{"n":3,"a":[true,null,"x"]}`),&v);m:=v.(map[string]any);fmt.Println(m["n"].(float64),m["a"].([]any)[0].(bool),e==nil)')
api('json-decoder','fmt encoding/json strings','d:=json.NewDecoder(strings.NewReader(`{"n":1}`));var r R;e:=d.Decode(&r);fmt.Println(r.N,e==nil)','type R struct{N int `json:"n"`}')
api('json-encoder','fmt encoding/json bytes','var b bytes.Buffer;e:=json.NewEncoder(&b).Encode([]int{$N,2});fmt.Print(b.String(),e==nil)')
api('json-null-map','fmt encoding/json','m:=map[string]int{"x":$N};e:=json.Unmarshal([]byte(`{"y":2}`),&m);fmt.Println(m["x"],m["y"],e==nil)')
api('json-case','fmt encoding/json','var r R;e:=json.Unmarshal([]byte(`{"NAME":"Ada"}`),&r);fmt.Println(r.Name,e==nil)','type R struct{Name string `json:"name"`}')
api('json-byte-named','fmt encoding/json','b,e:=json.Marshal([]B{1,2,3});var r []B;e2:=json.Unmarshal(b,&r);fmt.Println(string(b),r,e==nil,e2==nil)','type B byte')
api('json-indent','fmt encoding/json','b,e:=json.MarshalIndent(map[string]int{"a":$N},"","  ");fmt.Println(string(b),e==nil)')
api('json-number','fmt encoding/json','n:=json.Number("123.5");f,e:=n.Float64();fmt.Println(f,e==nil)')
api('json-unmarshal-error','fmt encoding/json','var n int;e:=json.Unmarshal([]byte(`"abc"`),&n);fmt.Println(n,e!=nil)')
api('encoding-base','fmt encoding/base64 encoding/hex','s:=base64.RawURLEncoding.EncodeToString([]byte("hello"));b,e:=base64.RawURLEncoding.DecodeString(s);fmt.Println(s,hex.EncodeToString(b),e==nil)')
api('encoding-base32','fmt encoding/base32','s:=base32.StdEncoding.EncodeToString([]byte("abc"));b,e:=base32.StdEncoding.DecodeString(s);fmt.Println(s,string(b),e==nil)')
api('encoding-csv','fmt encoding/csv strings bytes','r:=csv.NewReader(strings.NewReader("a,b\n1,2\n"));rows,e:=r.ReadAll();var b bytes.Buffer;w:=csv.NewWriter(&b);w.WriteAll(rows);fmt.Println(b.String(),e==nil,w.Error()==nil)')
api('encoding-binary','fmt encoding/binary bytes','var b bytes.Buffer;v:=uint32($N);e:=binary.Write(&b,binary.BigEndian,v);var r uint32;e2:=binary.Read(&b,binary.BigEndian,&r);fmt.Println(r,e==nil,e2==nil)')
api('encoding-xml','fmt encoding/xml','b,e:=xml.Marshal(R{N:$N});fmt.Println(string(b),e==nil)','type R struct{N int `xml:"n"`}')
api('pem','fmt encoding/pem','b:=pem.EncodeToMemory(&pem.Block{Type:"TEST",Bytes:[]byte("abc")});p,_:=pem.Decode(b);fmt.Println(p.Type,string(p.Bytes))')
api('hash-mixed','fmt crypto/sha256 crypto/sha512 crypto/hmac encoding/hex','h:=hmac.New(sha256.New,[]byte("k"));h.Write([]byte("abc"));x:=sha512.Sum512([]byte("abc"));fmt.Println(hex.EncodeToString(h.Sum(nil)),hex.EncodeToString(x[:]))')
api('hash-crc-fnv','fmt hash/crc32 hash/fnv','h:=fnv.New64a();h.Write([]byte("abc"));fmt.Println(h.Sum64(),crc32.ChecksumIEEE([]byte("abc")))')
api('hash-md5','fmt crypto/md5 encoding/hex','x:=md5.Sum([]byte("abc"));fmt.Println(hex.EncodeToString(x[:]))')
api('io-copy','fmt io strings bytes','var b bytes.Buffer;n,e:=io.Copy(&b,strings.NewReader("hello"));fmt.Println(n,b.String(),e==nil)')
api('io-multireader','fmt io strings','r:=io.MultiReader(strings.NewReader("ab"),strings.NewReader("cd"));b,e:=io.ReadAll(r);fmt.Println(string(b),e==nil)')
api('io-readfull','fmt io strings','b:=make([]byte,4);n,e:=io.ReadFull(strings.NewReader("ab"),b);fmt.Println(n,e==io.ErrUnexpectedEOF,string(b[:n]))')
api('bufio-scanner','fmt bufio strings','s:=bufio.NewScanner(strings.NewReader("one two three"));s.Split(bufio.ScanWords);for s.Scan(){fmt.Println(s.Text())};fmt.Println(s.Err()==nil)')
api('bufio-writer','fmt bufio bytes','var b bytes.Buffer;w:=bufio.NewWriter(&b);w.WriteString("hello");w.Flush();fmt.Println(b.String())')
api('regexp-groups','fmt regexp','r:=regexp.MustCompile(`([a-z]+)(\\d+)`);fmt.Println(r.FindStringSubmatch("abc123"),r.ReplaceAllString("abc123","$2-$1"))')
api('unicode-runes','fmt unicode unicode/utf8','s:="a界🙂";r,n:=utf8.DecodeLastRuneInString(s);fmt.Println(utf8.RuneCountInString(s),int(r),n,unicode.IsLetter(\'界\'))')
api('time-format','fmt time','t:=time.Date(2024,2,29,12,30,0,0,time.UTC);fmt.Println(t.Add(2*time.Hour).Format(time.RFC3339),t.Unix())')
api('time-parse','fmt time','t,e:=time.Parse("2006-01-02","2025-01-01");d,e2:=time.ParseDuration("1h30m");fmt.Println(t.Year(),d.Minutes(),e==nil,e2==nil)')
api('url-query','fmt net/url','u,e:=url.Parse("https://example.com/a?q=a%20b");fmt.Println(u.Host,u.Query().Get("q"),e==nil)')
api('path-clean','fmt path','fmt.Println(path.Clean("/a/../b//c"),path.Join("a","b"),path.Ext("a.go"))')
api('errors-join','fmt errors','a:=errors.New("a");b:=errors.New("b");e:=errors.Join(a,b);fmt.Println(errors.Is(e,b),e.Error())')
api('errors-as','fmt errors','var e *E;w:=fmt.Errorf("wrap: %w",&E{$N});ok:=errors.As(w,&e);fmt.Println(ok,e.N)','type E struct{N int};func(e *E)Error()string{return "bad"}')
api('reflect-deep','fmt reflect','fmt.Println(reflect.DeepEqual([]int{$N,2},[]int{$N,2}),reflect.TypeOf($N).Kind())')
api('heap-queue','fmt container/heap','h:=&H{3,$N,1};heap.Init(h);heap.Push(h,2);fmt.Println(heap.Pop(h),heap.Pop(h))','type H []int;func(h H)Len()int{return len(h)};func(h H)Less(i,j int)bool{return h[i]<h[j]};func(h H)Swap(i,j int){h[i],h[j]=h[j],h[i]};func(h *H)Push(x any){*h=append(*h,x.(int))};func(h *H)Pop()any{a:=*h;x:=a[len(a)-1];*h=a[:len(a)-1];return x}')
api('container-list','fmt container/list','l:=list.New();l.PushBack($N);l.PushFront(2);for p:=l.Front();p!=nil;p=p.Next(){fmt.Println(p.Value.(int))}')
api('container-ring','fmt container/ring','r:=ring.New(3);for i:=0;i<3;i++{r.Value=i;r=r.Next()};s:=0;r.Do(func(v any){s+=v.(int)});fmt.Println(s)')
api('rand-local','fmt math/rand','r:=rand.New(rand.NewSource(int64($N)));fmt.Println(r.Intn(100),r.Intn(100),r.Perm(3))')
api('gzip-roundtrip','fmt compress/gzip bytes io','var b bytes.Buffer;w:=gzip.NewWriter(&b);w.Write([]byte("hello"));w.Close();r,e:=gzip.NewReader(&b);if e!=nil{panic(e)};x,e:=io.ReadAll(r);fmt.Println(string(x),e==nil)')
api('template','fmt text/template bytes','t:=template.Must(template.New("x").Parse("Hello {{.}}"));var b bytes.Buffer;e:=t.Execute(&b,"Ada");fmt.Println(b.String(),e==nil)')
# More complete combined programs, not just individual calls.
add('invoice','combined','fmt encoding/json strconv strings','var orders []Order;e:=json.Unmarshal([]byte(`[ {"sku":" A ","qty":2,"price":"1.25"} ]`),&orders);total:=0.0;for _,o:=range orders{p,_:=strconv.ParseFloat(o.Price,64);total+=p*float64(o.Qty);fmt.Println(strings.TrimSpace(o.SKU))};fmt.Printf("%.2f %t\\n",total,e==nil)','type Order struct{SKU string `json:"sku"`;Qty int `json:"qty"`;Price string `json:"price"`}')
add('log-aggregation','combined','fmt bufio strings sort','s:=bufio.NewScanner(strings.NewReader("warn a\ninfo b\nwarn c"));m:=map[string]int{};for s.Scan(){f:=strings.Fields(s.Text());m[f[0]]++};k:=[]string{};for x:=range m{k=append(k,x)};sort.Strings(k);for _,x:=range k{fmt.Printf("%s:%d\\n",x,m[x])}')
add('ledger','combined','fmt errors encoding/json','l:=Ledger{Balances:map[string]int{"alice":100}};e:=l.Transfer("alice","bob",$N);b,_:=json.Marshal(l);fmt.Println(string(b),e==nil)','type Ledger struct{Balances map[string]int `json:"balances"`};func(l *Ledger)Transfer(a,b string,n int)error{if n<=0||l.Balances[a]<n{return errors.New("bad")};l.Balances[a]-=n;l.Balances[b]+=n;return nil}')
add('csv-total','combined','fmt encoding/csv strings strconv','r:=csv.NewReader(strings.NewReader("item,price\na,12\nb,3\n"));rows,e:=r.ReadAll();sum:=0;for _,row:=range rows[1:]{n,_:=strconv.Atoi(row[1]);sum+=n};fmt.Println(sum,e==nil)')
add('merkle','combined','fmt crypto/sha256 encoding/hex','a:=sha256.Sum256([]byte("a"));b:=sha256.Sum256([]byte("b"));v:=append(a[:],b[:]...);r:=sha256.Sum256(v);fmt.Println(hex.EncodeToString(r[:]))')
add('pagination','combined','fmt sort encoding/json','a:=[]R{{2,"b"},{1,"a"},{3,"c"}};sort.Slice(a,func(i,j int)bool{return a[i].ID<a[j].ID});b,e:=json.Marshal(a[:2]);fmt.Println(string(b),e==nil)','type R struct{ID int `json:"id"`;Name string `json:"name"`}')
add('rate-calculator','combined','fmt math/big strings','a:=new(big.Rat);a.SetString(strings.TrimSpace(" 12.50 "));b:=new(big.Rat).SetFrac64(int64($N),100);fmt.Println(new(big.Rat).Mul(a,b).FloatString(4))')
add('config-defaults','combined','fmt encoding/json strings','c:=Config{Port:8080,Name:"default"};e:=json.Unmarshal([]byte(`{"name":"  demo "}`),&c);fmt.Println(strings.TrimSpace(c.Name),c.Port,e==nil)','type Config struct{Port int `json:"port"`;Name string `json:"name"`}')
add('query-signature','combined','fmt net/url crypto/sha256 encoding/hex','q:=url.Values{"name":[]string{"Ada"},"id":[]string{"7"}};s:=q.Encode();h:=sha256.Sum256([]byte(s));fmt.Println(s,hex.EncodeToString(h[:]))')
add('histogram','combined','fmt slices maps','m:=map[int]int{};for _,v:=range []int{$N,2,3,2}{m[v]++};for _,k:=range slices.Sorted(maps.Keys(m)){fmt.Println(k,m[k])}')
# Multi-package projects, different cross-package shapes.
for name,lib,main,extra in [
 ('functions','func Add(a,b int)int{return a+b}','fmt.Println(lib.Add(2,3))',{}),
 ('struct-method','type Counter struct{N int};func(c *Counter)Inc(){c.N++}','c:=lib.Counter{N:4};c.Inc();fmt.Println(c.N)',{}),
 ('generic-func','func Id[T any](v T)T{return v}','fmt.Println(lib.Id(42),lib.Id("x"))',{}),
 ('generic-struct','type Box[T any]struct{Value T};func(b Box[T])Get()T{return b.Value}','b:=lib.Box[int]{Value:7};fmt.Println(b.Get())',{}),
 ('interface','type Greeter interface{Greet()string};func Hello(g Greeter)string{return g.Greet()}','fmt.Println(lib.Hello(G{}))',{'mainextra.go':'package main\ntype G struct{};func(G)Greet()string{return "hello"}'}),
 ('alias','type Count int;func Double(n Count)Count{return n*2}','fmt.Println(int(lib.Double(lib.Count(7))))',{}),
 ('json-cross','import "encoding/json";type R struct{N int `json:"n"`};func Encode(r R)([]byte,error){return json.Marshal(r)}','b,e:=lib.Encode(lib.R{N:3});fmt.Println(string(b),e==nil)',{}),
 ('state-cross','var Values=map[string]int{"a":1};func Get()map[string]int{return Values}','m:=lib.Get();m["a"]=3;fmt.Println(lib.Values["a"])',{}),
 ('transitive','import "example.invalid/stress/util";func F(x int)int{return util.Double(x)+1}','fmt.Println(lib.F(5))',{'util/u.go':'package util\nfunc Double(x int)int{return x*2}'}),
 ('multiple-files','func F(x int)int{return helper(x)}','fmt.Println(lib.F(4))',{'lib/helper.go':'package lib\nfunc helper(x int)int{return x+3}'}),
 ('type-method-return','type R struct{N int};func New(n int)*R{return &R{n}};func(r *R) Add(n int){r.N+=n}','r:=lib.New(3);r.Add(7);fmt.Println(r.N)',{}),
 ('generic-callback','func Map[T,U any](s []T,f func(T)U)[]U{r:=make([]U,len(s));for i,v:=range s{r[i]=f(v)};return r}','fmt.Println(lib.Map([]int{1,2},func(v int)int{return v*2}))',{}),
]:
    CASES.append(dict(id='multi-'+name,group='multipackage',kind='positive',files={'go.mod':'module example.invalid/stress\n\ngo 1.23\n','main.go':'package main\nimport("fmt";"example.invalid/stress/lib")\nfunc main(){'+main+'}', 'lib/lib.go':'package lib\n'+lib,**extra}))
# Invalid or intentionally unsupported inputs. No negative code is executed.
def neg(name,src,files=None): CASES.append(dict(id='neg-'+name,group='negative',kind='negative',files=files or {'main.go':src}))
for name,body in [('missing-brace','func main(){'),('bad-token','func main(){ @ }'),('undefined','func main(){missing()}'),('type-mismatch','func main(){var x int="x";_ = x}'),('duplicate','func main(){};func main(){}'),('unused-import','import "fmt";func main(){}'),('unused-var','func main(){x:=1}'),('bad-return','func f()int{return "x"};func main(){}'),('bad-arg','func f(x int){};func main(){f("x")}'),('non-addressable','func main(){_ = &1}'),('bad-map','func main(){_ = map[[]int]int{}}'),('bad-index','func main(){_ = [1]int{}[2]}'),('bad-conversion','func main(){_ = int("x")}'),('bad-generic','func F[T ~int](x T)T{return x};func main(){_ = F("x")}'),('bad-assert','func main(){x:=1;_ = x.(int)}'),('missing-package','')]:
    neg(name,('package main\n'+body) if name!='missing-package' else 'func main(){}')
for name,imp,body in [('os-read','os','_,_ = os.ReadFile("x")'),('os-env','os','_ = os.Getenv("HOME")'),('net-http','net/http','_,_ = http.Get("https://example.invalid")'),('net-dial','net','_,_ = net.Dial("tcp","localhost:1")'),('exec','os/exec','_ = exec.Command("echo","hi")'),('unsafe','unsafe','_ = unsafe.Sizeof(1)'),('crypto-rand','crypto/rand','b:=make([]byte,4);_,_ = rand.Read(b)'),('filepath','path/filepath','_ = filepath.Join("a","b")'),('sync','sync','var m sync.Mutex;m.Lock();m.Unlock()'),('atomic','sync/atomic','var n int64;atomic.AddInt64(&n,1)')]:
    neg(name,'package main\nimport '+json.dumps(imp)+'\nfunc main(){'+body+'}')
for name,body in [('channel','c:=make(chan int,1);c<-1;_ = <-c'),('goroutine','go func(){}()'),('select','c:=make(chan int);select{case <-c:default:}'),('channel-range','c:=make(chan int);for x:=range c{_ = x}'),('channel-close','c:=make(chan int);close(c)'),('complex','_ = complex(1,2)')]:neg(name,'package main\nfunc main(){'+body+'}')
for name in ['../main.go','/main.go','a/../../main.go','a\\main.go','a\x00.go']:
    neg('path-'+str(len(CASES)),None,{name:'package main\nfunc main(){}'})
neg('empty',None,{'main.go':''})
neg('mixed-package',None,{'a.go':'package a','b.go':'package b'})
neg('missing-dependency',None,{'go.mod':'module example.invalid/stress\n\ngo 1.23\n','main.go':'package main\nimport "example.invalid/stress/missing"\nfunc main(){missing.F()}'})
# Python string literals above may contain literal line breaks inside a Go quoted
# string. Preserve the intended source by escaping those control characters.
def normalize(src):
    out=[];state='';esc=False
    for c in src:
        if state:
            if esc:out.append(c);esc=False;continue
            if c=='\\' and state!='`':out.append(c);esc=True;continue
            if c==state:state='';out.append(c);continue
            if state!='`' and c in '\n\r\t':out.append({'\n':'\\n','\r':'\\r','\t':'\\t'}[c]);continue
        elif c in ('"',"'",'`'):state=c
        out.append(c)
    return ''.join(out)
for case in CASES:
    if case['kind']=='positive':case['files']={k:normalize(v) if k.endswith('.go') else v for k,v in case['files'].items()}
# Second, targeted exploration after the initial independent run. These cases are
# reported separately; they are not a held-out test of the original corpus.
def edge(name, imports, body, decl=''):add('edge-'+name,'edge',imports,body,decl)
edge('json-existing-interface','fmt encoding/json','var v any=R{N:1};e:=json.Unmarshal([]byte(`{"n":2}`),&v);switch x:=v.(type){case R:fmt.Println("R",x.N,e==nil);case map[string]any:fmt.Println("map",x["n"].(float64),e==nil)}','type R struct{N int `json:"n"`}')
edge('json-pointer-interface','fmt encoding/json','r:=&R{N:1};var v any=r;e:=json.Unmarshal([]byte(`{"n":2}`),&v);fmt.Println(r.N,e==nil);_,ok:=v.(*R);fmt.Println(ok)','type R struct{N int `json:"n"`}')
edge('json-named-in-any','fmt encoding/json','var v any=Count($N);b,e:=json.Marshal(v);fmt.Println(string(b),e==nil)','type Count int')
edge('json-struct-in-any','fmt encoding/json','var v any=R{$N};b,e:=json.Marshal(v);fmt.Println(string(b),e==nil)','type R struct{N int `json:"n"`}')
edge('json-intmap-in-any','fmt encoding/json','var v any=map[string]int{"n":$N};b,e:=json.Marshal(v);fmt.Println(string(b),e==nil)')
edge('json-floats-in-any','fmt encoding/json','var v any=[]float64{1.25,2.5};b,e:=json.Marshal(v);fmt.Println(string(b),e==nil)')
edge('json-null-existing-int','fmt encoding/json','n:=$N;e:=json.Unmarshal([]byte(`null`),&n);fmt.Println(n,e==nil)')
edge('json-null-existing-struct','fmt encoding/json','r:=R{$N};e:=json.Unmarshal([]byte(`null`),&r);fmt.Println(r.N,e==nil)','type R struct{N int}')
edge('json-null-existing-array','fmt encoding/json','a:=[2]int{$N,2};e:=json.Unmarshal([]byte(`null`),&a);fmt.Println(a,e==nil)')
edge('json-duplicate-nested','fmt encoding/json','r:=R{};e:=json.Unmarshal([]byte(`{"obj":{"a":1},"obj":{"b":2}}`),&r);fmt.Println(r.Obj.A,r.Obj.B,e==nil)','type Inner struct{A,B int};type R struct{Obj Inner `json:"obj"`}')
edge('json-duplicate-map','fmt encoding/json','r:=R{};e:=json.Unmarshal([]byte(`{"obj":{"a":1},"obj":{"b":2}}`),&r);fmt.Println(r.Obj["a"],r.Obj["b"],e==nil)','type R struct{Obj map[string]int `json:"obj"`}')
edge('json-duplicate-key-case','fmt encoding/json','r:=R{};e:=json.Unmarshal([]byte(`{"name":"a","NAME":"b"}`),&r);fmt.Println(r.Name,e==nil)','type R struct{Name string `json:"name"`}')
edge('json-partial-error','fmt encoding/json','r:=R{A:1,B:2,C:3};e:=json.Unmarshal([]byte(`{"A":4,"B":"x","C":6}`),&r);fmt.Println(r.A,r.B,r.C,e!=nil)','type R struct{A,B,C int}')
edge('json-array-short','fmt encoding/json','a:=[3]int{$N,2,3};e:=json.Unmarshal([]byte(`[9]`),&a);fmt.Println(a,e==nil)')
edge('json-array-long','fmt encoding/json','a:=[2]int{};e:=json.Unmarshal([]byte(`[9,8,7]`),&a);fmt.Println(a,e==nil)')
edge('json-slice-empty','fmt encoding/json','a:=make([]int,2,4);b:=a[:];e:=json.Unmarshal([]byte(`[]`),&a);fmt.Println(a==nil,len(a),cap(a),b,e==nil)')
edge('json-map-existing-pointer','fmt encoding/json','v:=&R{N:1,M:2};m:=map[string]*R{"x":v};e:=json.Unmarshal([]byte(`{"x":{"N":3}}`),&m);fmt.Println(v.N,v.M,m["x"].N,m["x"].M,e==nil)','type R struct{N,M int}')
edge('json-map-numeric-keys','fmt encoding/json','m:=map[int]string{2:"a",10:"b",-3:"c"};b,e:=json.Marshal(m);fmt.Println(string(b),e==nil)')
edge('json-float-exponents','fmt encoding/json','b,e:=json.Marshal([]float64{1e-9,1e-6,1e20,1e21,1.2345678901234567});fmt.Println(string(b),e==nil)')
edge('json-string-escape','fmt encoding/json','b,e:=json.Marshal("a<>&\u2028\u2029世界");fmt.Println(string(b),e==nil)')
edge('json-bad-surrogate','fmt encoding/json','var s string;e:=json.Unmarshal([]byte(`"\ud800x"`),&s);fmt.Println(s,e==nil)')
edge('json-invalid-utf8','fmt encoding/json','b,e:=json.Marshal(string([]byte{0xff,0x61}));fmt.Println(string(b),e==nil)')
edge('json-string-number-bad','fmt encoding/json','r:=R{N:7};e:=json.Unmarshal([]byte(`{"n":"xyz"}`),&r);fmt.Println(r.N,e!=nil)','type R struct{N int `json:"n,string"`}')
edge('json-uint-overflow','fmt encoding/json','v:=uint8(7);e:=json.Unmarshal([]byte(`256`),&v);fmt.Println(v,e!=nil)')
edge('json-dynamic-overflow','fmt encoding/json','var v any;e:=json.Unmarshal([]byte(`1e999`),&v);fmt.Println(v==nil,e!=nil)')
edge('json-nil-pointer-marshal','fmt encoding/json','var p *R;b,e:=json.Marshal(p);fmt.Println(string(b),e==nil)','type R struct{N int}')
edge('json-omit-zero','fmt encoding/json','b,e:=json.Marshal(R{P:new(int)});fmt.Println(string(b),e==nil)','type R struct{A []int `json:"a,omitempty"`;P *int `json:"p,omitempty"`;S string `json:"s,omitempty"`;N int `json:"n,omitempty"`}')
edge('fmt-plain-spacing','fmt','fmt.Print(1,2,"x",3,4);fmt.Println();fmt.Println("a",1,"b",true)')
edge('fmt-nil-collections','fmt','var s []int;var m map[string]int;fmt.Println(s,m);fmt.Printf("%v/%+v\\n",s,m)')
edge('fmt-float-special','fmt math','fmt.Printf("%08f|%+f|%g\\n",math.NaN(),math.Inf(1),math.Inf(-1))')
edge('fmt-unicode-precision','fmt','fmt.Printf("%6.2s|%-6.2s\\n","你好abc","你好abc")')
edge('fmt-number-precision','fmt','fmt.Printf("%.0d|%05.3d|%#06x\\n",0,2,15)')
edge('fmt-negative-star','fmt','fmt.Printf("%*.*f\\n",-8,-1,1.25)')
edge('fmt-negative-zero','fmt math','fmt.Printf("%+f|%g|%f\\n",math.Copysign(0,-1),math.Copysign(0,-1),0.0)')
edge('fmt-nested-struct','fmt','v:=R{X:1,P:P{Y:2}};fmt.Printf("%v|%+v\\n",v,v)','type P struct{Y int};type R struct{X int;P P}')
edge('fmt-map-bool-key','fmt','fmt.Println(map[bool]int{true:2,false:1})')
edge('fmt-map-int-key','fmt','fmt.Printf("%v\\n",map[int]string{10:"a",2:"b",-1:"c"})')
edge('fmt-stringer-v','fmt','fmt.Println(S($N));fmt.Printf("%v\\n",S($N))','type S int;func(s S)String()string{return "S"}')
edge('fmt-error-method-panics','fmt','fmt.Println(fmt.Sprintf("%v",E{}))','type E struct{};func(E)Error()string{panic("bad")}')
edge('fmt-nil-error','fmt','var e error;fmt.Println(fmt.Errorf("wrap: %w",e).Error())')
edge('fmt-error-typed-nil','fmt','var p *E;var e error=p;fmt.Println(fmt.Errorf("wrap: %w",e).Error())','type E struct{S string};func(e *E)Error()string{return e.S}')
edge('slices-delete-alias','fmt slices','a:=[]int{1,2,3,4};b:=a[:];a=slices.Delete(a,1,3);fmt.Println(a,b)')
edge('slices-insert-overlap','fmt slices','a:=make([]int,3,8);copy(a,[]int{1,2,3});a=slices.Insert(a,1,a[:2]...);fmt.Println(a)')
edge('slices-replace-overlap','fmt slices','a:=make([]int,4,8);copy(a,[]int{1,2,3,4});b:=a[:];a=slices.Replace(a,1,3,a[2:]...);fmt.Println(a,b)')
edge('slices-compact-alias','fmt slices','a:=[]int{1,1,2,2,3};b:=a[:];a=slices.Compact(a);fmt.Println(a,b)')
edge('slices-clone-nil','fmt slices','var a []int;b:=slices.Clone(a);fmt.Println(b==nil);c:=slices.Clone([]int{});fmt.Println(c==nil)')
edge('slices-grow-alias','fmt slices','a:=make([]int,2,4);b:=a[:];a=slices.Grow(a,5);a[0]=9;fmt.Println(a,b,cap(a)>=7)')
edge('maps-clone-nil','fmt maps','var m map[string]int;n:=maps.Clone(m);fmt.Println(n==nil)')
edge('maps-copy-self','fmt maps','m:=map[string]int{"a":1};maps.Copy(m,m);fmt.Println(m)')
edge('map-equal-nan','fmt math maps','m:=map[string]float64{"a":math.NaN()};fmt.Println(maps.Equal(m,m))')
edge('array-short-panic','fmt','func(){defer func(){fmt.Println(recover()!=nil)}();a:=[]int{1};_=[2]int(a)}()')
edge('array-length-noeval','fmt','a:=[]int{};fmt.Println(len([2]int(a)))')
edge('dynamic-shifts','fmt','n:=uint($N);var x uint64=1<<n;var y int8=1<<n;fmt.Println(x,y)')
edge('shadow-multi','fmt','len:=2;{len:=3;fmt.Println(len)};fmt.Println(len);a:=[]int{1,2};fmt.Println(cap(a))')
edge('closure-assignment-range','fmt','var v int;fs:=[]func()int{};for _,v=range []int{1,2,3}{fs=append(fs,func()int{return v})};fmt.Println(fs[0](),fs[1](),fs[2]())')
edge('bigint-alias','fmt math/big','x:=big.NewInt(3);y:=x;x.Mul(x,big.NewInt(int64($N)));fmt.Println(y.String())')
edge('bigrat-round','fmt math/big','for _,n:=range []int64{-5,-1,1,5}{r:=new(big.Rat).SetFrac64(n,2);fmt.Println(r.FloatString(0))}')
edge('errors-custom-is','fmt errors','e:=E{};fmt.Println(errors.Is(e,errors.New("sentinel")))','type E struct{};func(E)Error()string{return "e"};func(E)Is(err error)bool{return err.Error()=="sentinel"}')
edge('time-zero','fmt time','var t time.Time;fmt.Println(t.IsZero(),t.Unix(),t.Format(time.RFC3339))')
edge('bytes-cut-alias','fmt bytes','a:=[]byte("ab:cd");b,c,ok:=bytes.Cut(a,[]byte(":"));b[0]=88;c[0]=89;fmt.Println(string(a),ok)')
edge('bytes-clone-empty','fmt bytes','var a []byte;b:=bytes.Clone(a);c:=bytes.Clone([]byte{});fmt.Println(b==nil,c==nil)')
for case in CASES:
    if case['group']=='edge':case['files']={k:normalize(v) for k,v in case['files'].items()}
for case in CASES:
    if case['id']=='edge-json-bad-surrogate':case['files']={k:v.replace(chr(0xd800),r'\ud800') for k,v in case['files'].items()}
# Additional independent package-layout and rejection checks.
for name,lib,main,extra in [
 ('constants','const A=7;const B=2*A','fmt.Println(lib.A,lib.B)',{}),
 ('variadic','func Sum(v ...int)int{s:=0;for _,x:=range v{s+=x};return s}','fmt.Println(lib.Sum(1,2,3))',{}),
 ('closure','func Counter(n int)func()int{return func()int{n++;return n}}','f:=lib.Counter(3);fmt.Println(f(),f())',{}),
 ('error','import "errors";var Err=errors.New("bad");func F()error{return Err}','fmt.Println(lib.F().Error())',{}),
 ('generic-map-constraint','func Keys[M ~map[string]int](m M)int{return len(m)}','fmt.Println(lib.Keys(map[string]int{"a":1}))',{}),
 ('generic-recursion','func Sum[T ~int](a []T)T{if len(a)==0{return 0};return a[0]+Sum(a[1:])}','fmt.Println(lib.Sum([]int{1,2,3}))',{}),
 ('generic-function-value','func Id[T any](v T)T{return v}','f:=lib.Id[int];fmt.Println(f(9))',{}),
 ('generic-internal','func id[T any](v T)T{return v};func F(v int)int{return id(v)}','fmt.Println(lib.F(8))',{}),
 ('embedding','type Base struct{N int};func(b Base)Value()int{return b.N};type R struct{Base}','r:=lib.R{Base:lib.Base{N:8}};fmt.Println(r.Value())',{}),
 ('interface-return','type Value interface{Get()int};type R struct{N int};func(r R)Get()int{return r.N};func New(n int)Value{return R{n}}','fmt.Println(lib.New(7).Get())',{}),
 ('type-assertion','type R struct{N int};func F()any{return R{9}}','v,ok:=lib.F().(lib.R);fmt.Println(v.N,ok)',{}),
 ('map-alias','type M map[string]int;func New()M{return M{"a":2}}','m:=lib.New();m["a"]++;fmt.Println(m["a"])',{}),
 ('cross-package-struct','import "example.invalid/stress/util";func F(r util.R)int{return r.N+1}','fmt.Println(lib.F(makeR()))',{'util/u.go':'package util\ntype R struct{N int}','mainextra.go':'package main\nimport "example.invalid/stress/util";func makeR()util.R{return util.R{N:5}}'}),
 ('transitive-generics','import "example.invalid/stress/util";func F(n int)int{return util.Id(n)}','fmt.Println(lib.F(7))',{'util/u.go':'package util\nfunc Id[T any](v T)T{return v}'}),
 ('import-alias','func F()int{return 8}','fmt.Println(lib.F())',{}),
 ('json-in-main','type R struct{N int `json:"n"`};func New(n int)R{return R{n}}','fmt.Println(encode(lib.New(8)))',{'mainextra.go':'package main\nimport("encoding/json";"example.invalid/stress/lib");func encode(r lib.R)string{b,_:=json.Marshal(r);return string(b)}'}),
 ('big-in-library','import "math/big";func F()string{return new(big.Int).Mul(big.NewInt(3),big.NewInt(5)).String()}','fmt.Println(lib.F())',{}),
 ('method-value-cross','type R struct{N int};func(r *R)Inc(){r.N++}','r:=lib.R{N:2};f:=r.Inc;f();fmt.Println(r.N)',{}),
]:
 src='package main\nimport("fmt";'+('lib ' if name=='import-alias' else '')+'"example.invalid/stress/lib")\nfunc main(){'+main+'}'
 CASES.append(dict(id='multi-'+name,group='multipackage',kind='positive',files={'go.mod':'module example.invalid/stress\n\ngo 1.23\n','main.go':src,'lib/lib.go':'package lib\n'+lib,**extra}))
# Distinct invalid declarations, statements, signatures, operators, and imports.
invalid={
 'bad-package':'package 123\nfunc main(){}',
 'unclosed-string':'package main\nvar s="abc\nfunc main(){}',
 'unclosed-comment':'package main\n/* missing',
 'missing-func-name':'package main\nfunc (){}',
 'missing-expression':'package main\nfunc main(){x := ; _=x}',
 'missing-type':'package main\nvar x\nfunc main(){}',
 'bad-syntax-if':'package main\nfunc main(){if {}}',
 'bad-syntax-for':'package main\nfunc main(){for i:=0 i<2 i++{}}',
 'bad-select-syntax':'package main\nfunc main(){select{case:}}',
 'bad-composite':'package main\nfunc main(){_ = []int{1 2}}',
 'const-divzero':'package main\nconst X=1/0\nfunc main(){}',
 'const-overflow':'package main\nconst X uint8=256\nfunc main(){}',
 'bad-shift':'package main\nfunc main(){_ = 1<<-1}',
 'bad-negative-len':'package main\nvar x [-1]int\nfunc main(){}',
 'bad-map-key':'package main\nvar x map[func()]int\nfunc main(){}',
 'duplicate-field':'package main\ntype R struct{X int;X int};func main(){}',
 'duplicate-const':'package main\nconst X=1;const X=2;func main(){}',
 'duplicate-type':'package main\ntype T int;type T string;func main(){}',
 'recursive-type':'package main\ntype T struct{X T};func main(){}',
 'bad-method-receiver':'package main\nfunc (x int) F(){};func main(){}',
 'duplicate-method':'package main\ntype T int;func(T)F(){};func(T)F(){};func main(){}',
 'unknown-field':'package main\ntype R struct{N int};func main(){_ = R{X:1}}',
 'unknown-selector':'package main\ntype R struct{N int};func main(){_ = R{}.X}',
 'bad-method-arg':'package main\ntype R int;func(R)F(x int){};func main(){R(1).F("s")}',
 'bad-interface':'package main\ntype I interface{F()};func main(){var x I=1;_ = x}',
 'bad-return-count':'package main\nfunc F()(int,int){return 1};func main(){}',
 'missing-return':'package main\nfunc F()int{if true{return 1}};func main(){}',
 'bad-assign-count':'package main\nfunc main(){a,b:=1;_,_=a,b}',
 'no-new-var':'package main\nfunc main(){a:=1;a:=2;_ = a}',
 'assign-const':'package main\nconst C=1;func main(){C=2}',
 'assign-map-field':'package main\ntype R struct{N int};func main(){m:=map[string]R{};m["x"].N=1}',
 'bad-range':'package main\nfunc main(){for range true{}}',
 'bad-range-count':'package main\nfunc main(){for i,j:=range 5{_,_=i,j}}',
 'bad-break':'package main\nfunc main(){break}',
 'bad-continue':'package main\nfunc main(){continue}',
 'bad-fallthrough':'package main\nfunc main(){switch 1{case 1:fallthrough}}',
 'bad-label':'package main\nfunc main(){goto nowhere}',
 'goto-skips-decl':'package main\nfunc main(){goto L;x:=1;L:_=x}',
 'bad-defer':'package main\nfunc main(){defer 1+2}',
 'bad-go':'package main\nfunc main(){go 1+2}',
 'bad-append':'package main\nfunc main(){_ = append(1,2)}',
 'bad-copy':'package main\nfunc main(){_ = copy([]int{},[]string{})}',
 'bad-make':'package main\nfunc main(){_ = make(int)}',
 'bad-delete':'package main\nfunc main(){delete([]int{},0)}',
 'bad-len':'package main\nfunc main(){_ = len(5)}',
 'bad-nil':'package main\nfunc main(){var x int=nil;_ = x}',
 'bad-operator':'package main\nfunc main(){_ = "x"-"y"}',
 'bad-comparison':'package main\nfunc main(){_ = []int{}==[]int{}}',
 'bad-assert-interface':'package main\nvar v interface{M()};func main(){_ = v.(int)}',
 'bad-variadic':'package main\nfunc F(x ...int,y int){};func main(){}',
 'bad-ellipsis':'package main\nfunc F(x int){};func main(){F([]int{1}...)}',
 'bad-generic-count':'package main\nfunc F[T any](v T)T{return v};func main(){_ = F[int,string](1)}',
 'bad-constraint':'package main\nfunc F[T ~int](v T)T{return v};func main(){_ = F(1.5)}',
 'bad-inference':'package main\nfunc F[T any]()T{var x T;return x};func main(){_ = F()}',
 'bad-import-path':'package main\nimport "does.not.exist/pkg";func main(){pkg.F()}',
 'bad-import-alias':'package main\nimport x "fmt";import x "strings";func main(){x.Println()}',
 'bad-duplicate-import':'package main\nimport "fmt";import "fmt";func main(){fmt.Println(1)}',
 'bad-index-type':'package main\nfunc main(){_ = []int{1}["x"]}',
 'bad-slice-bounds':'package main\nfunc main(){_ = [2]int{}[2:1]}',
 'bad-map-element':'package main\nfunc main(){_ = map[string]int{1:2}}',
}
for name,src in invalid.items():neg(name,src)
# Additional realistic algorithm / business logic snippets. Each shape is distinct.
def real(name,imports,body,decl=''):add('real-'+name,'realistic',imports,body,decl)
real('bubble-sort','fmt','a:=[]int{$N,4,-1,2,7};for i:=0;i<len(a);i++{for j:=1;j<len(a)-i;j++{if a[j]<a[j-1]{a[j],a[j-1]=a[j-1],a[j]}}};fmt.Println(a)')
real('insertion-sort','fmt','a:=[]int{4,$N,1,-2,3};for i:=1;i<len(a);i++{v:=a[i];j:=i-1;for j>=0&&a[j]>v{a[j+1]=a[j];j--};a[j+1]=v};fmt.Println(a)')
real('quick-sort','fmt','a:=[]int{$N,2,-1,9,3};qsort(a);fmt.Println(a)','func qsort(a []int){if len(a)<2{return};p:=a[len(a)-1];i:=0;for j:=0;j<len(a)-1;j++{if a[j]<p{a[i],a[j]=a[j],a[i];i++}};a[i],a[len(a)-1]=a[len(a)-1],a[i];qsort(a[:i]);qsort(a[i+1:])}')
real('bfs','fmt','g:=map[int][]int{0:{1,2},1:{3},2:{3,4},3:{4}};seen:=map[int]bool{0:true};q:=[]int{0};d:=map[int]int{0:0};for len(q)>0{v:=q[0];q=q[1:];for _,w:=range g[v]{if !seen[w]{seen[w]=true;d[w]=d[v]+1;q=append(q,w)}}};fmt.Println(d[$N%5],len(seen))')
real('dfs','fmt','g:=[][]int{{1,2},{2,3},{3},{}};seen:=map[int]bool{};var visit func(int);visit=func(n int){if seen[n]{return};seen[n]=true;for _,v:=range g[n]{visit(v)}};visit($N%4);fmt.Println(len(seen))')
real('coin-change','fmt','n:=$N;d:=make([]int,n+1);d[0]=1;for _,c:=range []int{1,2,5}{for i:=c;i<=n;i++{d[i]+=d[i-c]}};fmt.Println(d[n])')
real('knapsack','fmt','w:=[]int{2,3,4};v:=[]int{3,5,7};d:=make([]int,$N+1);for i:=range w{for j:=$N;j>=w[i];j--{d[j]=max(d[j],d[j-w[i]]+v[i])}};fmt.Println(d[$N])')
real('levenshtein','fmt strings strconv','a:=[]rune("ab"+strconv.Itoa($N));b:=[]rune(strings.ToUpper("abc"));d:=make([]int,len(b)+1);for j:=range d{d[j]=j};for i,x:=range a{prev:=d[0];d[0]=i+1;for j,y:=range b{old:=d[j+1];c:=1;if x==y{c=0};d[j+1]=min(d[j]+1,old+1,prev+c);prev=old}};fmt.Println(d[len(b)])')
real('two-sum','fmt','a:=[]int{2,$N,7,9};target:=$N+7;m:=map[int]int{};for i,v:=range a{if j,ok:=m[target-v];ok{fmt.Println(j,i);break};m[v]=i}')
real('moving-average','fmt','a:=[]int{1,2,$N,4,5};s:=0;for i,v:=range a{s+=v;if i>=3{s-=a[i-3]};if i>=2{fmt.Printf("%.2f\\n",float64(s)/3)}}')
real('median','fmt sort','a:=[]int{4,1,$N,3};sort.Ints(a);fmt.Println(float64(a[1]+a[2])/2)')
real('bitmask','fmt','mask:=uint(0);mask|=1<<uint($N%8);mask|=1<<2;mask&^=1<<2;fmt.Println(mask,mask&(1<<uint($N%8))!=0)')
real('roman','fmt','n:=$N;v:=[]int{10,9,5,4,1};s:=[]string{"X","IX","V","IV","I"};out:="";for i,x:=range v{for n>=x{out+=s[i];n-=x}};fmt.Println(out)')
real('binary-representation','fmt strings','n:=$N;var b strings.Builder;for n>0{if n%2==0{b.WriteByte(48)}else{b.WriteByte(49)};n/=2};a:=[]rune(b.String());for i,j:=0,len(a)-1;i<j;i,j=i+1,j-1{a[i],a[j]=a[j],a[i]};fmt.Println(string(a))')
real('balanced-parentheses','fmt strings','s:=strings.Repeat("(",$N)+strings.Repeat(")",$N);n:=0;ok:=true;for _,r:=range s{if r==\'(\'{n++}else{n--};if n<0{ok=false}};fmt.Println(ok&&n==0)')
real('run-length','fmt strings strconv','s:=strings.Repeat("a",$N)+"bbb";r:=[]rune(s);out:="";for i:=0;i<len(r);{j:=i+1;for j<len(r)&&r[j]==r[i]{j++};out+=string(r[i])+strconv.Itoa(j-i);i=j};fmt.Println(out)')
real('rotate-slice','fmt','a:=[]int{1,2,3,4,5};k:=$N%len(a);b:=append(append([]int{},a[k:]...),a[:k]...);fmt.Println(b)')
real('transpose','fmt','a:=[][]int{{1,$N,3},{4,5,6}};b:=make([][]int,len(a[0]));for i:=range b{b[i]=make([]int,len(a));for j:=range a{b[i][j]=a[j][i]}};fmt.Println(b)')
real('interval-merge','fmt sort','a:=[]Span{{1,3},{2,$N+3},{9,12}};sort.Slice(a,func(i,j int)bool{return a[i].L<a[j].L});out:=[]Span{a[0]};for _,x:=range a[1:]{p:=&out[len(out)-1];if x.L<=p.R{p.R=max(p.R,x.R)}else{out=append(out,x)}};fmt.Println(out)','type Span struct{L,R int}')
real('top-k','fmt sort','a:=[]int{4,$N,9,2,8};sort.Sort(sort.Reverse(sort.IntSlice(a)));fmt.Println(a[:3])')
real('geometry','fmt math','p:=Point{float64($N),4};fmt.Printf("%.3f\\n",p.Distance(Point{1,2}))','type Point struct{X,Y float64};func(p Point)Distance(q Point)float64{return math.Hypot(p.X-q.X,p.Y-q.Y)}')
real('tax','fmt','p:=Product{Price:$N*100,Rate:15};fmt.Println(p.Total())','type Product struct{Price,Rate int};func(p Product)Total()int{return p.Price+p.Price*p.Rate/100}')
real('inventory','fmt errors','s:=Store{Items:map[string]int{"a":10}};e:=s.Sell("a",$N);fmt.Println(s.Items["a"],e==nil)','type Store struct{Items map[string]int};func(s *Store)Sell(k string,n int)error{if n>s.Items[k]{return errors.New("stock")};s.Items[k]-=n;return nil}')
real('voting','fmt','v:=Vote{Counts:map[string]int{},Seen:map[int]bool{}};v.Cast($N,"a");v.Cast($N,"b");v.Cast($N+1,"b");fmt.Println(v.Counts["a"],v.Counts["b"])','type Vote struct{Counts map[string]int;Seen map[int]bool};func(v *Vote)Cast(id int,k string){if v.Seen[id]{return};v.Seen[id]=true;v.Counts[k]++}')
real('bank','fmt errors','a:=Account{Balance:10};e:=a.Withdraw($N);fmt.Println(a.Balance,e==nil)','type Account struct{Balance int};func(a *Account)Withdraw(n int)error{if n>a.Balance{return errors.New("funds")};a.Balance-=n;return nil}')
real('task-filter','fmt slices','a:=[]Task{{1,false},{$N,true},{3,false}};a=slices.DeleteFunc(a,func(t Task)bool{return t.Done});fmt.Println(a)','type Task struct{ID int;Done bool}')
real('cart','fmt encoding/json','c:=[]Item{{"apple",$N,2},{"orange",2,3}};total:=0;for _,x:=range c{total+=x.Qty*x.Price};b,e:=json.Marshal(c);fmt.Println(total,string(b),e==nil)','type Item struct{Name string `json:"name"`;Qty int `json:"qty"`;Price int `json:"price"`}')
real('date-expiration','fmt time','t:=time.Date(2026,1,1,0,0,0,0,time.UTC);e:=t.AddDate(0,0,$N);fmt.Println(e.Format("2006-01-02"),e.After(t))')
real('duration-billing','fmt time strconv','d,e:=time.ParseDuration(strconv.Itoa($N)+"m");fmt.Println(int(d.Seconds())*2,e==nil)')
real('username-validator','fmt regexp strconv','s:="user_"+strconv.Itoa($N);r:=regexp.MustCompile(`^[a-z][a-z0-9_]{2,15}$`);fmt.Println(r.MatchString(s))')
real('csv-parse','fmt encoding/csv strconv strings','r:=csv.NewReader(strings.NewReader("x,"+strconv.Itoa($N)+"\ny,2\n"));rows,e:=r.ReadAll();sum:=0;for _,x:=range rows{v,_:=strconv.Atoi(x[1]);sum+=v};fmt.Println(sum,e==nil)')
real('json-array-filter','fmt encoding/json strconv','raw:=[]byte(`[{"v":`+strconv.Itoa($N)+`},{"v":2}]`);var a []R;e:=json.Unmarshal(raw,&a);out:=[]int{};for _,x:=range a{if x.V>5{out=append(out,x.V)}};fmt.Println(out,e==nil)','type R struct{V int `json:"v"`}')
real('json-map-update','fmt encoding/json strconv','m:=map[string]any{"a":true,"n":$N};m["label"]="id-"+strconv.Itoa($N);b,e:=json.Marshal(m);fmt.Println(string(b),e==nil)')
real('json-nested-pointer','fmt encoding/json','v:=R{Child:&Child{N:$N}};b,e:=json.Marshal(v);var r R;e2:=json.Unmarshal(b,&r);fmt.Println(string(b),r.Child.N,e==nil,e2==nil)','type Child struct{N int `json:"n"`};type R struct{Child *Child `json:"child,omitempty"`}')
real('binary-packet','fmt bytes encoding/binary','var b bytes.Buffer;binary.Write(&b,binary.BigEndian,uint16($N));binary.Write(&b,binary.BigEndian,uint32(123));fmt.Println(b.Bytes())')
real('hex-id','fmt encoding/hex encoding/binary','b:=make([]byte,4);binary.BigEndian.PutUint32(b,uint32($N));fmt.Println(hex.EncodeToString(b))')
real('base64-json','fmt encoding/json encoding/base64','b,_:=json.Marshal(R{N:$N});x:=base64.StdEncoding.EncodeToString(b);y,e:=base64.StdEncoding.DecodeString(x);fmt.Println(string(y),e==nil)','type R struct{N int `json:"n"`}')
real('digest-id','fmt crypto/sha256 encoding/hex strconv','h:=sha256.New();h.Write([]byte("id:"));h.Write([]byte(strconv.Itoa($N)));fmt.Println(hex.EncodeToString(h.Sum(nil)))')
real('hmac-message','fmt crypto/hmac crypto/sha256 strconv','h:=hmac.New(sha256.New,[]byte("key"));h.Write([]byte(strconv.Itoa($N)));s:=h.Sum(nil);h.Reset();h.Write([]byte(strconv.Itoa($N)));fmt.Println(hmac.Equal(s,h.Sum(nil)))')
real('crc-packet','fmt hash/crc32 strconv','b:=[]byte(strconv.Itoa($N));fmt.Println(crc32.ChecksumIEEE(b)==crc32.Checksum(b,crc32.IEEETable))')
real('bufio-totals','fmt bufio strings strconv','s:=bufio.NewScanner(strings.NewReader(strconv.Itoa($N)+"\n5\n"));n:=0;for s.Scan(){v,e:=strconv.Atoi(s.Text());if e==nil{n+=v}};fmt.Println(n,s.Err()==nil)')
real('io-limit','fmt io strings','r:=io.LimitReader(strings.NewReader("abcdefghijklmnopqr"),int64($N));b,e:=io.ReadAll(r);fmt.Println(string(b),e==nil)')
real('url-values','fmt net/url strconv','v:=url.Values{};v.Add("x",strconv.Itoa($N));v.Add("x","a b");s:=v.Encode();q,e:=url.ParseQuery(s);fmt.Println(s,q["x"],e==nil)')
real('generic-queue','fmt','q:=Queue[int]{};q.Add($N);q.Add(4);fmt.Println(q.Take(),q.Take())','type Queue[T any]struct{a []T};func(q *Queue[T])Add(x T){q.a=append(q.a,x)};func(q *Queue[T])Take()T{x:=q.a[0];q.a=q.a[1:];return x}')
real('generic-set','fmt','s:=Set[int]{};s.Add($N);s.Add($N);s.Add(2);fmt.Println(len(s),s.Has($N))','type Set[T comparable]map[T]bool;func(s Set[T])Add(x T){s[x]=true};func(s Set[T])Has(x T)bool{return s[x]}')
real('generic-swap','fmt','a,b:=$N,9;Swap(&a,&b);x,y:="a","b";Swap(&x,&y);fmt.Println(a,b,x,y)','func Swap[T any](a,b *T){*a,*b=*b,*a}')
real('generic-index','fmt','fmt.Println(Index([]int{1,$N,3},$N),Index([]string{"a","b"},"b"))','func Index[T comparable](a []T,x T)int{for i,v:=range a{if v==x{return i}};return -1}')
real('generic-min-slice','fmt cmp','fmt.Println(Min([]int{$N,4,1}),Min([]string{"z","a"}))','func Min[T cmp.Ordered](a []T)T{r:=a[0];for _,v:=range a[1:]{if v<r{r=v}};return r}')
real('generic-option','fmt','v:=Some($N);fmt.Println(v.Get(0));var n Option[int];fmt.Println(n.Get(9))','type Option[T any]struct{V T;OK bool};func Some[T any](v T)Option[T]{return Option[T]{v,true}};func(o Option[T])Get(d T)T{if o.OK{return o.V};return d}')
real('generic-pointer','fmt','v:=Ptr($N);*v+=2;fmt.Println(*v)','func Ptr[T any](v T)*T{return &v}')
real('generic-sum-named','fmt','a:=[]Score{$N,2,3};fmt.Println(int(Sum(a)))','type Score int;func Sum[T ~int](a []T)T{var r T;for _,x:=range a{r+=x};return r}')
real('generic-group-by','fmt','a:=[]int{$N,2,3,4};m:=Group(a,func(x int)int{return x%2});fmt.Println(m[0],m[1])','func Group[T any,K comparable](a []T,key func(T)K)map[K][]T{m:=map[K][]T{};for _,v:=range a{k:=key(v);m[k]=append(m[k],v)};return m}')
for case in CASES:
    if case['group']=='realistic':case['files']={k:normalize(v) for k,v in case['files'].items()}
