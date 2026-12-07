package converter

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// A root executable owns its private dependency tree; do not activate for
// multiple executables, packages with unresolved types, or external tests.
func executablePackages(gs map[string]*group) bool {
	for _, g := range gs {
		if g.pkg == nil || len(g.typeErr) > 0 || (g.name == "main" && g.dir != ".") {
			return false
		}
	}
	return true
}

// Go 1.23 iterator APIs can be lowered to ordinary callbacks, preserving lazy
// evaluation and early termination. No synthetic materialization of map order.
func (s *state) iteratorTypeText(t types.Type) (string, bool) {
	if n, ok := types.Unalias(t).(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "iter" {
		return s.typeText(t.Underlying())
	}
	return s.typeText(t)
}

func (s *state) iteratorAPI(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	sig, ok := s.info.TypeOf(c.Fun).(*types.Signature)
	if !ok || sig.Params().Len() != 1 || sig.Results().Len() != 1 {
		return false
	}
	in, out := sig.Params().At(0).Type(), sig.Results().At(0).Type()
	it, ok := s.iteratorTypeText(in)
	if !ok {
		return false
	}
	ot, ok := s.iteratorTypeText(out)
	if !ok {
		return false
	}
	var body string
	switch p.Imported().Path() + "." + fn.Sel.Name {
	case "slices.Values", "slices.All":
		sl, ok := in.Underlying().(*types.Slice)
		if !ok {
			return false
		}
		el, ok := s.typeText(sl.Elem())
		if !ok {
			return false
		}
		if fn.Sel.Name == "Values" {
			body = "return func(yield func(" + el + ")bool){for _,v:=range a{if !yield(v){return}}}"
		} else {
			body = "return func(yield func(int," + el + ")bool){for i,v:=range a{if !yield(i,v){return}}}"
		}
	case "maps.Keys", "maps.Values", "maps.All":
		m, ok := in.Underlying().(*types.Map)
		if !ok {
			return false
		}
		k, ok := s.typeText(m.Key())
		if !ok {
			return false
		}
		v, ok := s.typeText(m.Elem())
		if !ok {
			return false
		}
		switch fn.Sel.Name {
		case "Keys":
			body = "return func(yield func(" + k + ")bool){for key:=range a{if !yield(key){return}}}"
		case "Values":
			body = "return func(yield func(" + v + ")bool){for _,value:=range a{if !yield(value){return}}}"
		case "All":
			body = "return func(yield func(" + k + "," + v + ")bool){for key,value:=range a{if !yield(key,value){return}}}"
		}
	case "slices.Collect", "slices.Sorted":
		sl, ok := out.Underlying().(*types.Slice)
		if !ok {
			return false
		}
		el, ok := s.typeText(sl.Elem())
		if !ok {
			return false
		}
		body = "var r " + ot + ";a(func(v " + el + ")bool{r=append(r,v);return true});"
		if fn.Sel.Name == "Sorted" {
			b, ok := sl.Elem().Underlying().(*types.Basic)
			if !ok || b.Info()&types.IsOrdered == 0 {
				return false
			}
			less := "r[j]<r[j-1]"
			if b.Info()&types.IsFloat != 0 {
				less = "(" + less + "||(r[j]!=r[j]&&r[j-1]==r[j-1]))"
			}
			body += "for i:=1;i<len(r);i++{for j:=i;j>0&&" + less + ";j--{r[j],r[j-1]=r[j-1],r[j]}};"
		}
		body += "return r"
	default:
		return false
	}
	n := s.helper("iterator-v13:"+p.Imported().Path()+"."+fn.Sel.Name+":"+it+":"+ot, "IteratorAPI", "func $NAME(a "+it+") "+ot+"{"+body+"}")
	s.replace(fn, n)
	s.removed[p]++
	s.diag(c, "change", "ITERATOR_API", "Lowered iterator API to concrete lazy callback; map iteration order remains unspecified.")
	return true
}

// Only a single-use local initialized to a literal can be folded safely. The
// identifier stays evaluated as a helper argument to avoid unused variables.
func (s *state) formatConstant(e ast.Expr) (string, bool) {
	if tv := s.info.Types[e]; tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	id, ok := e.(*ast.Ident)
	if !ok || s.astFile == nil {
		return "", false
	}
	obj := s.info.Uses[id]
	if obj == nil || obj.Parent() == s.pkg.Scope() {
		return "", false
	}
	uses := 0
	for _, o := range s.info.Uses {
		if o == obj {
			uses++
		}
	}
	if uses != 1 {
		return "", false
	}
	var value ast.Expr
	ast.Inspect(s.astFile, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			if v.Tok == token.DEFINE && len(v.Lhs) == len(v.Rhs) {
				for i, x := range v.Lhs {
					if a, ok := x.(*ast.Ident); ok && s.info.Defs[a] == obj {
						value = v.Rhs[i]
					}
				}
			}
		case *ast.ValueSpec:
			if len(v.Names) == len(v.Values) {
				for i, a := range v.Names {
					if s.info.Defs[a] == obj {
						value = v.Values[i]
					}
				}
			}
		}
		return true
	})
	if value != nil && value.Pos() < e.Pos() {
		if tv := s.info.Types[value]; tv.Value != nil && tv.Value.Kind() == constant.String {
			return constant.StringVal(tv.Value), true
		}
	}
	return "", false
}

// A conservative fallback for additional formatting variants. It delegates
// rendering to the same typed helpers, with explicit argument evaluation.
func (s *state) formatExtra(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) (success bool) {
	method := fn.Sel.Name
	offset := 0
	switch method {
	case "Sprintf", "Printf":
	case "Appendf", "Fprintf":
		offset = 1
	default:
		return false
	}
	if len(c.Args) <= offset || c.Ellipsis.IsValid() || (method == "Printf" && !s.discarded[c]) {
		return false
	}
	format, ok := s.formatConstant(c.Args[offset])
	if !ok || len(format) > 4096 {
		return false
	}
	rollback := s.fmtSnapshot()
	defer func() {
		if !success {
			rollback()
		}
	}()
	sc, ok := s.formatStrconv()
	if !ok {
		return false
	}
	// Only import strconv when actually used by the helper. It is also used to
	// construct integer formatting and quote strings, so track actual references.
	params := []string{}
	if offset == 1 {
		if method == "Appendf" {
			params = append(params, "dst []byte")
		} else {
			a, ok := s.helperImport("io", "IO")
			if !ok {
				return false
			}
			params = append(params, "dst "+a+".Writer")
		}
	}
	params = append(params, "format string")
	ts := []types.Type{}
	for i, arg := range c.Args[offset+1:] {
		t := types.Default(s.info.TypeOf(arg))
		typ, ok := s.typeText(t)
		if t == types.Typ[types.UntypedNil] {
			typ = "interface{}"
			ok = true
		}
		if !ok {
			return false
		}
		ts = append(ts, t)
		params = append(params, "a"+strconv.Itoa(i)+" "+typ)
	}
	parts := []string{}
	argidx := 0
	used := map[int]bool{}
	indexed := false
	for i := 0; i < len(format); {
		if format[i] != '%' {
			j := i + 1
			for j < len(format) && format[j] != '%' {
				j++
			}
			parts = append(parts, strings.ReplaceAll(strconv.Quote(format[i:j]), "$", "\\x24"))
			i = j
			continue
		}
		i++
		if i < len(format) && format[i] == '%' {
			parts = append(parts, `"%"`)
			i++
			continue
		}
		flags := ""
		for i < len(format) && strings.ContainsRune("#0+- ", rune(format[i])) {
			flags += string(format[i])
			i++
		}
		if i < len(format) && format[i] == '[' {
			j := strings.IndexByte(format[i:], ']')
			if j < 0 {
				return false
			}
			n, e := strconv.Atoi(format[i+1 : i+j])
			if e != nil || n < 1 {
				return false
			}
			argidx = n - 1
			indexed = true
			i += j + 1
		}
		start := i
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			i++
		}
		w := 0
		if i > start {
			w, _ = strconv.Atoi(format[start:i])
		}
		prec := -1
		if i < len(format) && format[i] == '.' {
			i++
			start = i
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				i++
			}
			prec = 0
			if i > start {
				prec, _ = strconv.Atoi(format[start:i])
			}
		}
		if i >= len(format) || argidx >= len(ts) || w > 256 || prec > 256 {
			return false
		}
		verb := format[i]
		i++
		t := ts[argidx]
		a := "a" + strconv.Itoa(argidx)
		used[argidx] = true
		argidx++
		x, ok := s.formatExtraValue(t, a, verb, flags, w, prec, sc)
		if !ok {
			return false
		}
		parts = append(parts, x)
	}
	if !indexed && len(used) != len(ts) {
		return false
	}
	if len(parts) == 0 {
		parts = append(parts, `""`)
	}
	expr := strings.Join(parts, "+")
	// The Go compiler rejects unused imports, but a format may need no strconv.
	// Force a benign, portable use only if this invocation introduced the import.
	if !strings.Contains(expr, sc+".") {
		expr = "" + sc + ".FormatInt(0,10)[:0]+" + expr
	}
	body, ret := "return "+expr, "string"
	switch method {
	case "Printf":
		body = "print(" + expr + ")"
		ret = ""
	case "Appendf":
		body = "return append(dst,[]byte(" + expr + ")...)"
		ret = "[]byte"
	case "Fprintf":
		body = "return dst.Write([]byte(" + expr + "))"
		ret = "(int,error)"
	}
	h := s.helper("fmt-v13:"+method+":"+format+":"+strings.Join(params, ","), "FormatExtra", "func $NAME("+strings.Join(params, ",")+") "+ret+"{"+body+"}")
	s.replace(fn, h)
	s.removed[p]++
	s.diag(c, "change", "FMT_EXTRA", "Specialized additional formatting operations for a known format and concrete types.")
	if method == "Printf" {
		s.diag(c, "warning", "PRINT_VM_OUTPUT", "Output goes to VM output, not OS stdout.")
	}
	return true
}

func (s *state) formatExtraValue(t types.Type, a string, verb byte, flags string, w, prec int, sc string) (string, bool) {
	if t == nil {
		return "", false
	}
	if verb == 'T' && flags == "" && w == 0 && prec < 0 {
		if _, ok := t.Underlying().(*types.Interface); ok {
			if !s.executable {
				return "", false
			}
			h := s.fmtDynamicType()
			return h + "(" + a + ")", true
		}
		return strconv.Quote(types.TypeString(t, func(p *types.Package) string { return p.Name() })), true
	}
	if verb == 'v' && flags == "#" && w == 0 && prec < 0 {
		if n, ok := t.(*types.Named); ok && plainFmt(t) {
			if st, ok := n.Underlying().(*types.Struct); ok {
				parts := []string{strconv.Quote(n.Obj().Pkg().Name() + "." + n.Obj().Name() + "{")}
				for i := 0; i < st.NumFields(); i++ {
					f := st.Field(i)
					if !f.Exported() && f.Pkg() != s.pkg {
						return "", false
					}
					v := 'v'
					if b, ok := f.Type().Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
						v = 'q'
					}
					x, ok := s.formatExtraValue(f.Type(), a+"."+f.Name(), byte(v), "", 0, -1, sc)
					if !ok {
						return "", false
					}
					prefix := f.Name() + ":"
					if i > 0 {
						prefix = ", " + prefix
					}
					parts = append(parts, strconv.Quote(prefix), x)
				}
				return strings.Join(append(parts, `"}"`), "+"), true
			}
		}
		return "", false
	}
	if verb == 'v' && flags == "" && w == 0 && prec < 0 {
		h, ok := s.fmtValue(t, 0)
		if ok {
			return h + "(" + a + ")", true
		}
	}
	if verb == 's' && flags == "" && w == 0 && prec < 0 {
		typ, ok := s.typeText(t)
		if ok {
			if h, ok := s.fmtMethod(t, typ); ok {
				return h + "(" + a + ")", true
			}
		}
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok || !plainFmt(t) {
		return "", false
	}
	numeric := false
	float := false
	prefix := ""
	x := ""
	switch {
	case b.Info()&types.IsInteger != 0 && strings.ContainsRune("dvxXob", rune(verb)):
		numeric = true
		base := 10
		switch verb {
		case 'x', 'X':
			base = 16
		case 'o':
			base = 8
		case 'b':
			base = 2
		}
		cast, fun := "int64", "FormatInt"
		if b.Info()&types.IsUnsigned != 0 {
			cast, fun = "uint64", "FormatUint"
		}
		x = sc + "." + fun + "(" + cast + "(" + a + ")," + strconv.Itoa(base) + ")"
		if verb == 'X' {
			st, ok := s.helperImport("strings", "Strings")
			if !ok {
				return "", false
			}
			x = st + ".ToUpper(" + x + ")"
		}
		if strings.Contains(flags, "#") {
			switch verb {
			case 'x':
				prefix = "0x"
			case 'X':
				prefix = "0X"
			case 'o':
				prefix = "0"
			case 'b':
				prefix = "0b"
			}
		}
	case b.Info()&types.IsFloat != 0 && strings.ContainsRune("fFeEgGv", rune(verb)):
		if strings.Contains(flags, "#") {
			return "", false
		}
		numeric = true
		float = true
		v := verb
		if v == 'v' {
			v = 'g'
		}
		if v == 'F' {
			v = 'f'
		}
		pr := prec
		if pr < 0 && strings.ContainsRune("fFeE", rune(verb)) {
			pr = 6
		}
		if pr == 0 && (v == 'g' || v == 'G') {
			pr = 1
		}
		bits := 64
		if b.Kind() == types.Float32 {
			bits = 32
		}
		x = sc + ".FormatFloat(float64(" + a + ")," + strconv.QuoteRune(rune(v)) + "," + strconv.Itoa(pr) + "," + strconv.Itoa(bits) + ")"
	case b.Info()&types.IsString != 0 && strings.ContainsRune("svq", rune(verb)):
		if strings.ContainsAny(flags, "#+ ") {
			return "", false
		}
		x = "string(" + a + ")"
		if prec >= 0 {
			h := s.helper("fmt-truncate", "FormatTruncate", `func $NAME(s string,n int)string{for i:=range s{if n==0{return s[:i]};n--};return s}`)
			x = h + "(" + x + "," + strconv.Itoa(prec) + ")"
		}
		if verb == 'q' {
			x = sc + ".Quote(" + x + ")"
		}
	case b.Info()&types.IsBoolean != 0 && (verb == 't' || verb == 'v'):
		x = sc + ".FormatBool(bool(" + a + "))"
	case b.Info()&types.IsInteger != 0 && verb == 'c' && prec < 0:
		h := s.helper("fmt-char", "FormatChar", `func $NAME(v uint64)string{if v>0x10ffff{return "\ufffd"};return string(rune(v))}`)
		x = h + "(uint64(" + a + "))"
	default:
		return "", false
	}
	// Prefix and sign before zero padding; integer precision suppresses zero flag.
	h := s.helper("fmt-v13-pad", "FormatExtraPad", `func $NAME(s,prefix string,w,prec int,left,zero,plus,space,numeric,floating bool)string{sign:="";special:=floating&&(s=="NaN"||s=="+Inf"||s=="-Inf");if numeric&&len(s)>0&&(s[0]=='-'||s[0]=='+'){sign=s[:1];s=s[1:]}else if numeric&&s!="NaN"{if plus{sign="+"}else if space{sign=" "}};if numeric&&!floating&&prec>=0{if prec==0&&s=="0"{s=""};for len(s)<prec{s="0"+s};zero=false};if prefix=="0"&&len(s)>0&&s[0]=='0'{prefix=""};if s==""{prefix=""};r:=sign+prefix+s;n:=len([]rune(r));if zero&&!left&&len(prefix)==2{n-=2};if n>=w{return r};pad:="";ch:=" ";if zero&&!left&&!special{ch="0"};for i:=n;i<w;i++{pad+=ch};if left{return r+pad};if ch=="0"{return sign+prefix+pad+s};return pad+r}`)
	args := []string{x, strconv.Quote(prefix), strconv.Itoa(w), strconv.Itoa(prec), strconv.FormatBool(strings.Contains(flags, "-")), strconv.FormatBool(strings.Contains(flags, "0")), strconv.FormatBool(strings.Contains(flags, "+")), strconv.FormatBool(strings.Contains(flags, " ")), strconv.FormatBool(numeric), strconv.FormatBool(float)}
	return h + "(" + strings.Join(args, ",") + ")", true
}

// A nonescaping local array pointer used solely through indexing/slicing or
// len/cap can be represented as a length/capacity-limited slice. Do not rewrite
// general pointers (address identity, nil comparison and passing pointers).
func (s *state) localArrayAlias(c *ast.CallExpr, src types.Type, a *types.Array) bool {
	if s.astFile == nil {
		return false
	}
	var decl *ast.Ident
	ast.Inspect(s.astFile, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok && as.Tok == token.DEFINE && len(as.Lhs) == 1 && len(as.Rhs) == 1 && ast.Unparen(as.Rhs[0]) == c {
			decl, _ = as.Lhs[0].(*ast.Ident)
		}
		return true
	})
	if decl == nil {
		return false
	}
	obj := s.info.Defs[decl]
	if obj == nil {
		return false
	}
	uses := 0
	for _, o := range s.info.Uses {
		if o == obj {
			uses++
		}
	}
	allowed := map[*ast.Ident]bool{}
	mark := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok && s.info.Uses[id] == obj {
			allowed[id] = true
		}
	}
	ast.Inspect(s.astFile, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.IndexExpr:
			mark(v.X)
		case *ast.SliceExpr:
			mark(v.X)
		case *ast.CallExpr:
			if id, ok := v.Fun.(*ast.Ident); ok && (s.info.Uses[id] == types.Universe.Lookup("len") || s.info.Uses[id] == types.Universe.Lookup("cap")) && len(v.Args) == 1 {
				mark(v.Args[0])
			}
		}
		return true
	})
	if len(allowed) != uses {
		return false
	}
	in, ok := s.typeText(src)
	if !ok {
		return false
	}
	el, ok := s.typeText(a.Elem())
	if !ok {
		return false
	}
	n := strconv.FormatInt(a.Len(), 10)
	if a.Len() == 0 {
		return false
	}
	h := s.helper("array-alias-v13:"+in+":"+el+":"+n, "ArrayAlias", "func $NAME(a "+in+") []"+el+"{if len(a)<"+n+"{panic(\"slice too short for array conversion\")};return a[:"+n+":"+n+"]}")
	s.replace(c.Fun, h)
	s.diag(c, "change", "SLICE_ARRAY_ALIAS", "Preserved indexing/slicing alias via a bounded slice; array pointer does not escape.")
	return true
}

// len/cap of an array conversion can be a constant without evaluating its
// operand. Preserve the reference to a local slice via an inert array of
// pointers. Only direct addressable identifiers and positive lengths qualify.
func (s *state) constArrayLen(c *ast.CallExpr, src types.Type, a *types.Array) bool {
	if !s.executable || a.Len() <= 0 || s.astFile == nil {
		return false
	}
	id, ok := ast.Unparen(c.Args[0]).(*ast.Ident)
	if !ok || !s.info.Types[id].Addressable() {
		return false
	}
	if _, ok := s.info.Uses[id].(*types.Var); !ok {
		return false
	}
	direct := false
	ast.Inspect(s.astFile, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && len(call.Args) == 1 && ast.Unparen(call.Args[0]) == c {
			if f, ok := call.Fun.(*ast.Ident); ok && (s.info.Uses[f] == types.Universe.Lookup("len") || s.info.Uses[f] == types.Universe.Lookup("cap")) && s.info.Types[call].Value != nil {
				direct = true
			}
		}
		return true
	})
	if !direct {
		return false
	}
	typ, ok := s.typeText(src)
	if !ok {
		return false
	}
	s.replace(c, "["+strconv.FormatInt(a.Len(), 10)+"]*"+typ+"{&"+id.Name+"}")
	s.diag(c, "change", "ARRAY_CONST_LENGTH", "Preserved constant array length/capacity without evaluating the original slice conversion.")
	return true
}
