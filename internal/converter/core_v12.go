package converter

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// Array values are copies; array pointers are aliases and cannot be emulated
// by copying. Reject the latter rather than quietly changing mutation semantics.
func (s *state) sliceArray(c *ast.CallExpr) bool {
	if len(c.Args) != 1 || !s.info.Types[c.Fun].IsType() {
		return false
	}
	src := s.info.TypeOf(c.Args[0])
	dst := s.info.TypeOf(c)
	if src == nil || dst == nil {
		return false
	}
	if _, ok := src.Underlying().(*types.Slice); !ok {
		return false
	}
	var star *ast.StarExpr
	if p, ok := dst.Underlying().(*types.Pointer); ok {
		if a, ok := p.Elem().Underlying().(*types.Array); ok {
			star = s.arrayCopies[c]
			if star == nil {
				if s.localArrayAlias(c, src, a) {
					return true
				}
				s.diag(c, "error", "SLICE_ARRAY_POINTER", "Slice-to-array pointer conversion aliases the backing array; Gno does not support this conversion. Use a slice or explicitly copy an array value if aliasing is unnecessary.")
				return true
			}
			dst = p.Elem()
		}
	}

	a, ok := dst.Underlying().(*types.Array)
	if !ok {
		return false
	}
	if s.arrayNoEval[c] {
		if s.constArrayLen(c, src, a) {
			return true
		}
		s.diag(c, "error", "ARRAY_CONST_CONTEXT", "Array conversion in a potentially unevaluated expression requires explicit adaptation; a helper call could change evaluation and panic behavior.")
		return true
	}
	in, ok := s.typeText(src)
	out, ok2 := s.typeText(dst)
	if !ok || !ok2 {
		s.diag(c, "error", "SLICE_ARRAY_VALUE", "Array conversion requires package-visible concrete types.")
		return true
	}
	guard := ""
	if star != nil && a.Len() == 0 {
		guard = `if a==nil{panic("nil array pointer")};`
	}
	n := s.helper("slice-array:"+in+":"+out+":"+guard, "ArrayValue", fmt.Sprintf("func $NAME(a %s) %s {%sif len(a)<%d {panic(\"slice too short for array conversion\")};var result %s;copy(result[:],a);return result}", in, out, guard, a.Len(), out))
	if star != nil {
		pos := s.file.Offset(star.Star)
		s.edits = append(s.edits, edit{pos, pos + 1, ""})
	}
	s.replace(c.Fun, n)
	s.diag(c, "change", "SLICE_ARRAY_VALUE", "Replaced slice-to-array value conversion with length-checked copy; aliasing is not changed.")
	return true
}

// For nonconstant shifts Go infers the type of the constant left operand from
// the expression context. Spell it out to avoid Gno's untyped runtime path.
func (s *state) explicitShift(v *ast.BinaryExpr) {
	if v.Op != token.SHL && v.Op != token.SHR {
		return
	}
	if s.info.Types[v].Value != nil || s.info.Types[v.X].Value == nil {
		return
	}
	// Only literal/constant expressions, never replace typed variables or calls.
	t := s.info.TypeOf(v.X)
	if t == nil {
		return
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok || b.Info()&types.IsInteger == 0 {
		return
	}
	if b.Info()&types.IsUntyped != 0 {
		t = s.info.TypeOf(v)
		if t == nil {
			return
		}
		t = types.Default(t)
	}
	typ, ok := s.typeText(t)
	if !ok {
		return
	}
	// Already explicit conversions need no additional wrapping.
	if c, ok := v.X.(*ast.CallExpr); ok && s.info.Types[c.Fun].IsType() {
		return
	}
	start, end := s.file.Offset(v.X.Pos()), s.file.Offset(v.X.End())
	s.edits = append(s.edits, edit{start, start, typ + "("}, edit{end, end, ")"})
	s.diag(v, "change", "TYPED_SHIFT", "Made the constant left operand of a runtime shift explicitly typed.")
}

// The portable subset of the deprecated ioutil package is just io. Do not
// emulate filesystem operations or pretend their effects are equivalent.
func (s *state) ioutilCompat(v *ast.SelectorExpr, p *types.PkgName) bool {
	if p.Imported().Path() != "io/ioutil" || v.Sel.Name != "ReadAll" {
		return false
	}
	a, ok := s.helperImport("io", "IO")
	if !ok {
		return false
	}
	s.replace(v, a+".ReadAll")
	s.removed[p]++
	s.diag(v, "change", "IOUTIL_READALL", "Replaced deprecated ioutil.ReadAll with io.ReadAll.")
	return true
}

// Avoid hiding user-defined formatting behavior. Static composite rendering is
// deliberately limited to values with no custom formatting methods.
func plainFmt(t types.Type) bool {
	if t == nil {
		return false
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		for _, x := range []types.Type{n, types.NewPointer(n)} {
			ms := types.NewMethodSet(x)
			for i := 0; i < ms.Len(); i++ {
				switch ms.At(i).Obj().Name() {
				case "String", "Error", "Format", "GoString":
					return false
				}
			}
		}
	}
	return true
}

// Default %v formatting without reflection, including arrays, slices and
// structs. The map implementation uses sorted keys (matching Go fmt) for
// strings, booleans and integral keys only. No pointer traversal or interfaces.
func (s *state) fmtValue(t types.Type, depth int) (string, bool) {
	return s.fmtValueMode(t, depth, false)
}
func (s *state) fmtValueMode(t types.Type, depth int, plus bool) (string, bool) {
	if depth > 16 || t == nil {
		return "", false
	}
	t = types.Default(t)
	typ, ok := s.typeText(t)
	if !ok {
		return "", false
	}
	key := "fmt-v12-value:" + typ + ":" + strconv.FormatBool(plus)
	if n := s.helperNames[key]; n != "" {
		return n, true
	}
	if h, ok := s.fmtMethod(t, typ); ok {
		return h, true
	}
	if !plainFmt(t) {
		return "", false
	}
	var body string
	switch v := t.Underlying().(type) {
	case *types.Interface:
		if !s.executable || v.NumMethods() != 0 {
			return "", false
		}
		return s.fmtDynamicValue(plus), true
	case *types.Basic:
		switch {
		case v.Info()&types.IsString != 0:
			body = "return string(x)"
		case v.Info()&types.IsBoolean != 0:
			body = `if x{return "true"};return "false"`
		case v.Info()&types.IsInteger != 0 && v.Kind() != types.Uintptr:
			a, ok := s.formatStrconv()
			if !ok {
				return "", false
			}
			if v.Info()&types.IsUnsigned != 0 {
				body = "return " + a + ".FormatUint(uint64(x),10)"
			} else {
				body = "return " + a + ".FormatInt(int64(x),10)"
			}
		case v.Info()&types.IsFloat != 0:
			a, ok := s.formatStrconv()
			if !ok {
				return "", false
			}
			bits := 64
			if v.Kind() == types.Float32 {
				bits = 32
			}
			body = fmt.Sprintf("return %s.FormatFloat(float64(x),'g',-1,%d)", a, bits)
		default:
			return "", false
		}
	case *types.Array:
		h, ok := s.fmtValueMode(v.Elem(), depth+1, plus)
		if !ok {
			return "", false
		}
		body = `r:="[";for i,e:=range x{if i>0{r+=" "};r+=` + h + `(e)};return r+"]"`
	case *types.Slice:
		h, ok := s.fmtValueMode(v.Elem(), depth+1, plus)
		if !ok {
			return "", false
		}
		body = `r:="[";for i,e:=range x{if i>0{r+=" "};r+=` + h + `(e)};return r+"]"`
	case *types.Struct:
		parts := []string{`"{"`}
		for i := 0; i < v.NumFields(); i++ {
			f := v.Field(i)
			if f.Name() == "_" || (!f.Exported() && f.Pkg() != s.pkg) {
				return "", false
			}
			if !f.Exported() {
				if _, basic := f.Type().Underlying().(*types.Basic); !basic || !plainFmt(f.Type()) {
					return "", false
				}
			}
			h, ok := s.fmtValueMode(f.Type(), depth+1, plus)
			if !ok {
				return "", false
			}
			if i > 0 {
				parts = append(parts, `" "`)
			}
			if plus {
				parts = append(parts, strconv.Quote(f.Name()+":"))
			}
			parts = append(parts, h+"(x."+f.Name()+")")
		}
		parts = append(parts, `"}"`)
		body = "return " + strings.Join(parts, "+")
	case *types.Map:
		kb, ok := v.Key().Underlying().(*types.Basic)
		if !ok || kb.Info()&(types.IsString|types.IsInteger|types.IsBoolean) == 0 {
			return "", false
		}
		kt, ok := s.typeText(v.Key())
		if !ok {
			return "", false
		}
		kh, ok := s.fmtValueMode(v.Key(), depth+1, plus)
		if !ok {
			return "", false
		}
		vh, ok := s.fmtValueMode(v.Elem(), depth+1, plus)
		if !ok {
			return "", false
		}
		less := "keys[j]<keys[j-1]"
		if kb.Info()&types.IsBoolean != 0 {
			less = "!keys[j]&&keys[j-1]"
		}
		body = `keys:=make([]` + kt + `,0,len(x));for k:=range x{keys=append(keys,k)};for i:=1;i<len(keys);i++{for j:=i;j>0&&(` + less + `);j--{keys[j],keys[j-1]=keys[j-1],keys[j]}};r:="map[";for i,k:=range keys{if i>0{r+=" "};r+=` + kh + `(k)+":"+` + vh + `(x[k])};return r+"]"`
	default:
		return "", false
	}
	return s.helper(key, "FormatValue", "func $NAME(x "+typ+")string{"+body+"}"), true
}

// Save helper/import state so a rejected composite formatting expression cannot
// contaminate an otherwise valid generated file.
func (s *state) fmtSnapshot() func() {
	oldI := map[string]string{}
	for k, v := range s.generatedImports {
		oldI[k] = v
	}
	oldH := map[string]bool{}
	for k := range s.helpers {
		oldH[k] = true
	}
	return func() {
		for k, v := range s.generatedImports {
			if oldI[k] == "" {
				delete(s.used, v)
			}
		}
		s.generatedImports = oldI
		for k := range s.helpers {
			if !oldH[k] {
				delete(s.helpers, k)
				delete(s.used, k)
				for key, n := range s.helperNames {
					if n == k {
						delete(s.helperNames, key)
					}
				}
			}
		}
	}
}

// Sprint/Sprintln are deterministic for the supported static types. Print and
// Println are migrated only when both (n,error) results are discarded. Gno's
// print output is VM output, not Go's OS stdout; the diagnostic says so.
func (s *state) fmtPlain(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) (success bool) {
	name := fn.Sel.Name
	printing := name == "Print" || name == "Println"
	newline := name == "Println" || name == "Sprintln"
	if name != "Sprint" && name != "Sprintln" && !printing {
		return false
	}
	if c.Ellipsis.IsValid() || (printing && !s.discarded[c]) {
		return false
	}
	rollback := s.fmtSnapshot()
	defer func() {
		if !success {
			rollback()
		}
	}()
	var params, parts []string
	prevString := false
	for i, arg := range c.Args {
		t := s.info.TypeOf(arg)
		if t == nil {
			return false
		}
		t = types.Default(t)
		if t == types.Typ[types.UntypedNil] {
			n := "a" + strconv.Itoa(i)
			params = append(params, n+" interface{}")
			if i > 0 && (newline || !prevString) {
				parts = append(parts, `" "`)
			}
			parts = append(parts, `"<nil>"`)
			prevString = false
			continue
		}
		if _, iface := t.Underlying().(*types.Interface); iface && !newline && types.NewMethodSet(t).Len() == 0 {
			return false
		}
		typ, ok := s.typeText(t)
		if !ok {
			return false
		}
		h, ok := s.fmtValue(t, 0)
		if !ok {
			return false
		}
		n := "a" + strconv.Itoa(i)
		params = append(params, n+" "+typ)
		b, isBasic := t.Underlying().(*types.Basic)
		isString := isBasic && b.Info()&types.IsString != 0
		if i > 0 && (newline || (!prevString && !isString)) {
			parts = append(parts, `" "`)
		}
		parts = append(parts, h+"("+n+")")
		prevString = isString
	}
	if newline {
		parts = append(parts, `"\n"`)
	}
	if len(parts) == 0 {
		parts = append(parts, `""`)
	}
	expr := strings.Join(parts, "+")
	ret, body := "string", "return "+expr
	if printing {
		ret = ""
		body = "print(" + expr + ")"
	}
	h := s.helper("fmt-v12:"+name+":"+strings.Join(params, ","), "FormatPlain", "func $NAME("+strings.Join(params, ",")+") "+ret+"{"+body+"}")
	s.replace(fn, h)
	s.removed[p]++
	s.diag(c, "change", "FMT_PLAIN", "Adapted statically typed fmt."+name+" without reflection.")
	if printing {
		s.diag(c, "warning", "PRINT_VM_OUTPUT", "Print output goes to the VM output stream, not OS stdout; byte count and error results are not emulated.")
	}
	return true
}

// Concrete String/Error methods are statically callable. Interfaces may hide
// custom Formatter implementations, so keep that semantic limitation visible.
func (s *state) fmtMethod(t types.Type, typ string) (string, bool) {
	ms := types.NewMethodSet(t)
	if ms.Lookup(nil, "Format") != nil {
		return "", false
	}
	method := ""
	for _, name := range []string{"Error", "String"} {
		if sel := ms.Lookup(nil, name); sel != nil {
			sig, ok := sel.Obj().Type().(*types.Signature)
			if ok && sig.Params().Len() == 0 && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.String]) {
				method = name
				break
			}
		}
	}
	if method == "" {
		return "", false
	}
	nilCheck := "false"
	pre := ""
	if _, ok := t.Underlying().(*types.Pointer); ok {
		nilCheck = "x==nil"
	}
	if _, ok := t.Underlying().(*types.Interface); ok {
		pre = `if x==nil{return "<nil>"};`
		// Recognize known local nil pointer receivers, not arbitrary external types.
		var cases []string
		if s.pkg != nil {
			for _, n := range s.pkg.Scope().Names() {
				tn, ok := s.pkg.Scope().Lookup(n).(*types.TypeName)
				if !ok || tn.IsAlias() {
					continue
				}
				nt, ok := tn.Type().(*types.Named)
				if !ok || nt.TypeParams().Len() != 0 {
					continue
				}
				pt := types.NewPointer(nt)
				if types.AssignableTo(pt, t) {
					cases = append(cases, "case *"+n+":return v==nil;")
				}
			}
		}
		if len(cases) > 0 {
			h := s.helper("fmt-v12-method-nil:"+typ, "FormatMethodNil", "func $NAME(x "+typ+")bool{switch v:=x.(type){"+strings.Join(cases, "")+"};return false}")
			nilCheck = h + "(x)"
		}
		s.r.note(s.file.Name(), "warning", "FMT_METHOD_REVIEW", "Interface formatting calls its Error/String method; dynamic custom Formatter and external typed-nil panic behavior require review.")
	}
	h := s.helper("fmt-v12-method:"+typ+":"+method, "FormatMethod", "func $NAME(x "+typ+")(out string){"+pre+`defer func(){if p:=recover();p!=nil{if `+nilCheck+`{out="<nil>";return};switch v:=p.(type){case string:out="%!v(PANIC=`+method+` method: "+v+")";case error:out="%!v(PANIC=`+method+` method: "+v.Error()+")";default:out="%!v(PANIC=`+method+` method)"}}}();return x.`+method+`()}`)
	return h, true
}

func (s *state) knownErrorNil(arg string) string {
	if s.pkg == nil {
		return "false"
	}
	var cases []string
	for _, n := range s.pkg.Scope().Names() {
		tn, ok := s.pkg.Scope().Lookup(n).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		nt, ok := tn.Type().(*types.Named)
		if !ok || nt.TypeParams().Len() != 0 {
			continue
		}
		if types.AssignableTo(types.NewPointer(nt), types.Universe.Lookup("error").Type()) {
			cases = append(cases, "case *"+n+":return v==nil;")
		}
	}
	if len(cases) == 0 {
		return "false"
	}
	h := s.helper("fmt-v12-wrapped-nil:"+strings.Join(cases, ""), "WrappedNil", "func $NAME(x error)bool{switch v:=x.(type){"+strings.Join(cases, "")+"};return false}")
	return h + "(" + arg + ")"
}
