package converter

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func one(t *testing.T, src string) Result {
	t.Helper()
	r, e := Convert(Request{Files: []File{{"main.go", src}}})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func get(r Result, name string) string {
	for _, f := range r.Files {
		if f.Name == name {
			return f.Content
		}
	}
	return ""
}
func validGo(t *testing.T, src string) {
	t.Helper()
	fs := token.NewFileSet()
	f, e := parser.ParseFile(fs, "out.go", src, parser.AllErrors)
	if e != nil {
		t.Fatal(e, src)
	}
	c := types.Config{Importer: importer.Default(), GoVersion: "go1.23"}
	if _, e = c.Check("example", fs, []*ast.File{f}, nil); e != nil {
		t.Fatal(e, src)
	}
}
func TestSupportedTransforms(t *testing.T) {
	cases := []struct {
		name, src, want string
		changes         int
	}{
		{"min", "func F(a,b int)int{return min(a,b)}", "go2gnoMin(a, b)", 1},
		{"max", "func F(a,b int)int{return max(a,b)}", "go2gnoMax(a, b)", 1},
		{"nested", "func F(a,b,c int)int{return min(max(a,b),c)}", "go2gnoMin(go2gnoMax", 2},
		{"nary", "func F(a,b,c int)int{return max(a,b,c)}", "a2 int", 1},
		{"one argument", "func F(a int)int{return min(a)}", "go2gnoMin(a)", 1},
		{"string", "func F(a,b string)string{return max(a,b)}", "a0 string", 1},
		{"named type", "type Coins int64\nfunc F(a,b Coins) Coins{return min(a,b)}", "a0 Coins", 1},
		{"constant", "const X=max(1,2,3)", "const X = 3", 1},
		{"constant string", "const X=min(\"a\",\"b\")", "const X = \"a\"", 1},
		{"constant rune", "const X=min('a','b')", "'\\x00'", 1},
		{"typed constant", "const X=min(int64(1),2)", "int64(1)", 1},
		{"clear map", "func F(a map[string]int){clear(a)}", "delete(value, k)", 1},
		{"clear slice", "func F(a []int){clear(a)}", "var zero int", 1},
		{"clear named", "type Scores map[string]int\nfunc F(a Scores){clear(a)}", "value Scores", 1},
		{"slices clone", "import \"slices\"\nfunc F(a []int)[]int{return slices.Clone(a)}", "go2gnoSlicesClone", 1},
		{"slices contains", "import \"slices\"\nfunc F(a []int)bool{return slices.Contains(a,1)}", "go2gnoSlicesContains", 1},
		{"slices index", "import \"slices\"\nfunc F(a []string)int{return slices.Index(a,\"x\")}", "return -1", 1},
		{"slices reverse", "import \"slices\"\nfunc F(a []int){slices.Reverse(a)}", "a[i], a[j] = a[j], a[i]", 1},
		{"slices equal", "import \"slices\"\nfunc F(a,b []int)bool{return slices.Equal(a,b)}", "len(a) != len(b)", 1},
		{"slices sorted", "import \"slices\"\nfunc F(a []int)bool{return slices.IsSorted(a)}", "a[i] < a[i-1]", 1},
		{"slices min", "import \"slices\"\nfunc F(a []int)int{return slices.Min(a)}", "go2gnoSlicesMin", 1},
		{"slices max", "import \"slices\"\nfunc F(a []string)string{return slices.Max(a)}", "go2gnoSlicesMax", 1},
		{"slices delete", "import \"slices\"\nfunc F(a []int)[]int{return slices.Delete(a,0,1)}", "oldLen := len(a)", 1},
		{"slices compact", "import \"slices\"\nfunc F(a []int)[]int{return slices.Compact(a)}", "return a[:write]", 1},
		{"maps clone", "import \"maps\"\nfunc F(a map[string]int)map[string]int{return maps.Clone(a)}", "go2gnoMapsClone", 1},
		{"maps copy", "import \"maps\"\nfunc F(a,b map[string]int){maps.Copy(a,b)}", "a[k] = v", 1},
		{"maps equal", "import \"maps\"\nfunc F(a,b map[string]int)bool{return maps.Equal(a,b)}", "other, ok := b[k]", 1},
		{"alias import", "import sl \"slices\"\nfunc F(a []int)[]int{return sl.Clone(a)}", "go2gnoSlicesClone", 1},
		{"mixed imports", "import (\"slices\";\"strings\")\nfunc F(a []string)string{return strings.Join(slices.Clone(a),\",\")}", "\"strings\"", 1},
		{"existing helper", "func go2gnoMin(a,b int)int{return 0}\nfunc F(a,b int)int{return min(a,b)}", "go2gnoMin2", 1},
		{"shadowed min", "func min(a,b int)int{return a+b}\nfunc F(a,b int)int{return min(a,b)}", "return min(a, b)", 0},
		{"unchanged comment", "// min(1,2) should not be transformed\nfunc F()string{return \"max(1,2)\"}", "\"max(1,2)\"", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := one(t, "package example\n"+c.src)
			out := get(r, "main.gno")
			if r.Errors != 0 || r.Changes != c.changes || !strings.Contains(out, c.want) {
				t.Fatalf("result: %+v\n%s", r, out)
			}
			validGo(t, out)
			if r.Validation.Status != "not_requested" {
				t.Fatal("claimed validation")
			}
		})
	}
}
func TestUnsupported(t *testing.T) {
	cases := []struct{ name, src, rule string }{
		{"float min", "func F(a,b float64)float64{return min(a,b)}", "MINMAX_TYPE"},
		{"NaN map clear", "func F(a map[float64]int){clear(a)}", "CLEAR_KEY"},
		{"generics", "func F[T any](a T) T{return a}", "GENERICS"},
		{"goroutine", "func F(){go F()}", "GOROUTINE"},
		{"channel", "func F()chan int{return make(chan int)}", "CHANNEL"},
		{"range iterator", "func F(n func(func(int)bool)) int {for i:=range n{return i};return 0}", "RANGE_FUNC"},
		{"dot import", "import . \"strings\"\nvar _ = Join", "DOT_IMPORT"},
		{"network", "import \"net/http\"\nvar _ = http.Get", "IMPORT_REVIEW"},
		{"bad syntax", "func F( {", "GO_SYNTAX"},
		{"unknown symbol", "func F(){notDefined()}", "GO_TYPE"},
		{"generic lib unsupported", "import \"slices\"\nfunc F(a []int){slices.Grow(a,1)}", "GENERIC_LIBRARY"},
		{"partial generic import", "import \"slices\"\nfunc F(a []int){slices.Reverse(a);slices.Grow(a,1)}", "GENERIC_IMPORT"},
		{"complex", "var X complex128", "UNSUPPORTED_TYPE"},
		{"build tag", "//go:build linux\n\nfunc F(){}", "GO_DIRECTIVE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := one(t, "package example\n"+c.src)
			if r.Errors == 0 {
				t.Fatal("no error")
			}
			for _, d := range r.Diagnostics {
				if d.Rule == c.rule {
					return
				}
			}
			t.Fatalf("missing %s: %+v", c.rule, r.Diagnostics)
		})
	}
}
func TestProjectImport(t *testing.T) {
	r, e := Convert(Request{Module: "gno.land/p/demo/migrated", Files: []File{{"go.mod", "module example.com/old\ngo 1.23\n"}, {"math/math.go", "package math\nfunc Max(a,b int)int{return max(a,b)}"}, {"main.go", "package root\nimport \"example.com/old/math\"\nfunc F(a,b int)int{return math.Max(a,b)}"}}})
	if e != nil || r.Errors != 0 {
		t.Fatalf("%v %+v", e, r.Diagnostics)
	}
	if !strings.Contains(get(r, "main.gno"), "gno.land/p/demo/migrated/root/math") || get(r, "math/gnomod.toml") == "" {
		t.Fatal(r.Files)
	}
	found := false
	for _, f := range r.Files {
		if f.Name == "gnowork.toml" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing workspace")
	}
}
func TestLimits(t *testing.T) {
	for _, n := range []string{"../evil.go", "/etc/a.go", "x/../a.go", "x\\a.go", "x:bad.go", ""} {
		t.Run(n, func(t *testing.T) {
			if _, e := Convert(Request{Files: []File{{n, "package p"}}}); e == nil {
				t.Fatal("unsafe path accepted")
			}
		})
	}
	if _, e := Convert(Request{Module: "gno.land/e/x/a", Files: []File{{"x.go", "package p"}}}); e == nil {
		t.Fatal("invalid module accepted")
	}
	if _, e := Convert(Request{Files: []File{{"x.go", "package p"}, {"x.go", "package p"}}}); e == nil {
		t.Fatal("duplicate accepted")
	}
}

// Trusted, fixed fixture: compile the migrated code as Go to check behavior independently.
// This does NOT replace the GnoVM integration test.
func TestDifferentialTrustedFixture(t *testing.T) {
	r := one(t, `package migration
import ("slices";"maps")
func Clamp(v,lo,hi int) int {return min(max(v,lo),hi)}
func Calls() (int,int) { n:=0; next:=func() int {n++;return n}; return max(next(),next(),next()),n }
func Reset(m map[string]int,a []int){clear(m);clear(a)}
func Process(a []int) []int {b:=slices.Clone(a);slices.Reverse(b);return slices.Compact(b)}
func Delete(a []int) []int{return slices.Delete(a,1,3)}
func Clone(m map[string]int)map[string]int{return maps.Clone(m)}
`)
	if r.Errors != 0 {
		t.Fatal(r.Diagnostics)
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module migration\ngo 1.23\n"), 0644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte(get(r, "main.gno")), 0644)
	os.WriteFile(filepath.Join(dir, "main_test.go"), []byte(`package migration
import ("testing";"slices";"maps")
func TestBehavior(t *testing.T){
for x:=-20;x<=20;x++ { for lo:=-3;lo<=3;lo++ {for hi:=-3;hi<=3;hi++ {if Clamp(x,lo,hi)!=min(max(x,lo),hi){t.Fatal(x,lo,hi)}}}}
if v,n:=Calls();v!=3||n!=3{t.Fatal(v,n)}
a:=[]int{1,2,2,3};b:=Process(a);if !slices.Equal(b,[]int{3,2,1})||!slices.Equal(a,[]int{1,2,2,3}){t.Fatal(a,b)}
m:=map[string]int{"x":1};c:=Clone(m);if !maps.Equal(c,m){t.Fatal(c)};Reset(c,a);if len(c)!=0||len(m)!=1||!slices.Equal(a,[]int{0,0,0,0}){t.Fatal(a,m,c)}
d:=[]int{1,2,3,4};e:=Delete(d);if !slices.Equal(e,[]int{1,4})||d[2]!=0||d[3]!=0{t.Fatal(d,e)}
if Clone(nil)!=nil{t.Fatal("nil map")}
}`), 0644)
	cmd := exec.Command("go", "test", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local", "GOWORK=off")
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("%v\n%s", e, b)
	}
}
