#!/usr/bin/env python3
"""Run trusted standalone Go programs and compare combined output after conversion.
No external code, network or server-side execution of user inputs."""
import concurrent.futures, json, os, pathlib, re, subprocess, sys
if len(sys.argv)!=3 or sys.argv[1] in ("-h","--help"):
 print("Usage: python3 scripts/qa-v12-snippets.py <go2gno-binary> <new-results-directory>")
 sys.exit(0 if len(sys.argv)==2 and sys.argv[1] in ("-h","--help") else 2)
root=pathlib.Path(sys.argv[2]).resolve();root.mkdir(parents=True,exist_ok=False)
binary=str(pathlib.Path(sys.argv[1]).resolve());env={**os.environ,'GOPROXY':'off','GOSUMDB':'off','GOWORK':'off','GOTOOLCHAIN':'local','GOMAXPROCS':'2'}
templates={
'hello':('fmt', '', 'fmt.Println("hello",N,true);fmt.Printf("number=%d\\n",N);fmt.Print("done\\n")'),
'algorithms':('fmt', 'func fib(n int)int{if n<2{return n};return fib(n-1)+fib(n-2)}', 'fmt.Println(fib(N));sum:=0;for i:=range N{sum+=i};fmt.Println(sum)'),
'collections':('fmt;sort;slices;maps', '', 'a:=[]int{N,2,-N,1};b:=slices.Clone(a);sort.Ints(b);m:=map[string]int{"z":N,"a":-N};fmt.Println(b,maps.Clone(m));fmt.Printf("%v\\n",a)'),
'struct':('fmt', 'type R struct{N int;S string};func(r *R) Add(){r.N++}', 'r:=R{N,"x"};r.Add();fmt.Printf("%+v\\n",r);fmt.Println([]R{r,r})'),
'generic':('fmt', 'func Sum[T ~int|~int64](a,b T)T{return a+b}', 'fmt.Println(Sum(N,2),Sum[int64](int64(N),3))'),
'json':('fmt;encoding/json', '', 'm:=map[string]interface{}{"n":N,"v":[]interface{}{true,nil,"世界"}};b,e:=json.Marshal(m);if e!=nil{panic(e)};fmt.Println(string(b));var v map[string]interface{};if e=json.Unmarshal(b,&v);e!=nil{panic(e)};fmt.Println(v["n"].(float64))'),
'errors':('fmt;errors', '', 'err:=fmt.Errorf("code %d: %w",N,errors.New("bad"));fmt.Println("Error:",err);fmt.Println(fmt.Sprint(err))'),
'array':('fmt', '', 's:=[]int{N,1,2};a:=[2]int(s);b:=*(*[2]int)(s);s[0]++;fmt.Println(a,b,s)'),
'big':('fmt;math/big', '', 'v:=new(big.Int).Mul(big.NewInt(int64(N)),big.NewInt(9));fmt.Println(v.String())'),
'crypto':('fmt;crypto/sha256;encoding/hex;strconv', '', 'a:=sha256.Sum224([]byte(strconv.Itoa(N)));fmt.Println(hex.EncodeToString(a[:]))'),
'io':('fmt;io/ioutil;strings;strconv', '', 'b,e:=ioutil.ReadAll(strings.NewReader("x"+strconv.Itoa(N)));if e!=nil{panic(e)};fmt.Println(string(b))'),
'control':('fmt', 'func F(n int)(out int){defer func(){out++}();switch n%2{case 0:out=n;fallthrough;default:out+=2};return}', 'fmt.Println(F(N));defer fmt.Println("deferred",N);fmt.Println("first")'),
}
cases=[]
for name,(imports,decl,body) in templates.items():
 for n in range(10):
  src='package main\nimport ('+';'.join(json.dumps(x) for x in imports.split(';'))+')\n'+decl+'\nfunc main(){'+re.sub(r'\bN\b',str(n),body) +'}\n'
  # N is both the numeric placeholder and a field name in the struct template.
  if name=='struct':src='package main\nimport "fmt"\n'+decl+'\nfunc main(){r:=R{'+str(n)+',"x"};r.Add();fmt.Printf("%+v\\n",r);fmt.Println([]R{r,r})}\n'
  cases.append((f'{name}-{n:02d}',src))
def go_run(p):
 q=subprocess.run(['go','run','.'],cwd=p,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,timeout=45)
 return q.returncode,q.stdout

def run(case):
 name,src=case;p=root/name;p.mkdir();original=p/'original';original.mkdir();(original/'main.go').write_text(src);(original/'go.mod').write_text('module example.invalid/main\n\ngo 1.23\n')
 a,x=go_run(original);(p/'original-output.txt').write_bytes(x)
 q=subprocess.run([binary,'convert','-out',str(p/'out'),str(original/'main.go')],stdout=subprocess.PIPE,stderr=subprocess.STDOUT,env=env,timeout=45);(p/'conversion.log').write_bytes(q.stdout)
 report=p/'out/go2gno-report.json';d=json.loads(report.read_text()) if report.exists() else {}
 row=dict(name=name,original_exit=a,conversion_exit=q.returncode,errors=d.get('errors'),warnings=d.get('warnings'),status='blocked',same_output=False)
 if a!=0 or d.get('errors')!=0 or q.returncode!=0:return row
 work=p/'migrated';work.mkdir();module=re.search(r'^module\s*=\s*"([^"\n]+)"',(p/'out/gnomod.toml').read_text(),re.M).group(1)
 (work/'go.mod').write_text('module '+module+'\n\ngo 1.23\n')
 for f in (p/'out').rglob('*.gno'):
  rel=f.relative_to(p/'out')
  if any(k.startswith('_') for k in rel.parts):continue
  dest=(work/rel).with_suffix('.go');dest.parent.mkdir(parents=True,exist_ok=True);dest.write_bytes(f.read_bytes())
 b,y=go_run(work);(p/'migrated-output.txt').write_bytes(y);row.update(migrated_exit=b,same_output=(x==y),status='passed' if b==0 and x==y else 'different')
 return row
with concurrent.futures.ThreadPoolExecutor(4) as ex:rows=list(ex.map(run,cases))
(root/'results.json').write_text(json.dumps(rows,indent=2));print('Standalone snippets:',sum(r['status']=='passed' for r in rows),'/',len(rows));print('Blocked/different:',[r for r in rows if r['status']!='passed'])
raise SystemExit(any(r['status']!='passed' for r in rows))
