package converter

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strconv"
	"strings"
)

// Literal %w directives plus escaped percent signs. Preserve error chains;
// arbitrary formats, flags and argument indexing remain unsupported.
func (s *state) wrapError(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	if fn.Sel.Name != "Errorf" || len(c.Args) < 2 || c.Ellipsis.IsValid() {
		return false
	}
	tv := s.info.Types[c.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return false
	}
	format := constant.StringVal(tv.Value)
	if len(format) > 4096 {
		return false
	}
	var literals []string
	var text strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			text.WriteByte(format[i])
			continue
		}
		i++
		if i >= len(format) {
			return false
		}
		switch format[i] {
		case '%':
			text.WriteByte('%')
		case 'w':
			literals = append(literals, text.String())
			text.Reset()
		default:
			return false
		}
	}
	literals = append(literals, text.String())
	n := len(literals) - 1
	if n != len(c.Args)-1 || n > 32 {
		return false
	}
	var params, knownNil, vars []string
	for i, arg := range c.Args[1:] {
		t := s.info.TypeOf(arg)
		if t == nil || !types.AssignableTo(t, types.Universe.Lookup("error").Type()) || types.NewMethodSet(t).Lookup(nil, "Format") != nil {
			return false
		}
		param, kn := "error", "false"
		v := "e" + strconv.Itoa(i)
		if _, ok := types.Unalias(t).Underlying().(*types.Pointer); ok {
			var valid bool
			param, valid = s.typeText(t)
			if !valid {
				return false
			}
			kn = v + "==nil"
		}
		params = append(params, v+" "+param)
		knownNil = append(knownNil, kn)
		vars = append(vars, v)
	}
	// Recognize typed nil pointers to concrete error types declared in this
	// file, even when passed through an error interface. Arbitrary external
	// implementations still require review; no reflection or guessed nilness.
	if s.pkg != nil {
		var cases []string
		for _, name := range s.pkg.Scope().Names() {
			tn, ok := s.pkg.Scope().Lookup(name).(*types.TypeName)
			if !ok || tn.IsAlias() || tn.Pos() < s.file.Pos(0) || tn.Pos() > s.file.Pos(s.file.Size()) {
				continue
			}
			named, ok := tn.Type().(*types.Named)
			if !ok || named.TypeParams().Len() > 0 {
				continue
			}
			ptr := types.NewPointer(named)
			if !types.AssignableTo(ptr, types.Universe.Lookup("error").Type()) {
				continue
			}
			cases = append(cases, "case *"+name+":return v==nil;")
		}
		if len(cases) > 0 {
			nilCheck := s.helper("error-nil-v11:"+strings.Join(cases, ""), "KnownNilError", "func $NAME(e error)bool{switch v:=e.(type){"+strings.Join(cases, "")+"};return false}")
			for i := range knownNil {
				if knownNil[i] == "false" {
					knownNil[i] = nilCheck + "(" + vars[i] + ")"
				}
			}
		}
	}
	formatError := s.helper("format-error-v10", "FormatError", `func $NAME(e error, knownNil bool)(m string){if e==nil{return "%!w(<nil>)"};defer func(){if p:=recover();p!=nil{if knownNil{m="<nil>";return};switch v:=p.(type){case string:m="%!w(PANIC=Error method: "+v+")";case error:m="%!w(PANIC=Error method: "+v.Error()+")";default:m="%!w(PANIC=Error method)"}}}();return e.Error()}`)
	lit := func(x string) string { return strings.ReplaceAll(strconv.Quote(x), "$", "\\x24") }
	expr := lit(literals[0])
	for i, v := range vars {
		expr += "+" + formatError + "(" + v + "," + knownNil[i] + ")+" + lit(literals[i+1])
	}
	body := ""
	if n == 1 {
		typ := s.helper("wrapped-error-v09", "WrappedError", `type $NAME struct{message string; cause error};func(e *$NAME)Error()string{return e.message};func(e *$NAME)Unwrap()error{return e.cause}`)
		body = "return &" + typ + "{message:" + expr + ",cause:" + vars[0] + "}"
	} else {
		typ := s.helper("multi-wrap-v10", "MultiWrappedError", `type $NAME struct{message string;causes []error};func(e *$NAME)Error()string{return e.message};func(e *$NAME)Unwrap()[]error{return e.causes}`)
		body = "message:=" + expr + ";var causes []error;for _,e:=range []error{" + strings.Join(vars, ",") + "}{if e!=nil{causes=append(causes,e)}};return &" + typ + "{message:message,causes:causes}"
	}
	name := s.helper("wrap-error-v10:"+strings.Join(params, ",")+":"+format, "WrapError", "func $NAME("+strings.Join(params, ",")+")error{"+body+"}")
	s.replace(fn, name)
	s.edits = append(s.edits, edit{s.file.Offset(c.Args[0].Pos()), s.file.Offset(c.Args[1].Pos()), ""})
	s.removed[p]++
	s.diag(c, "change", "FMT_WRAP", "Generated literal wrapped error preserving Error and Unwrap.")
	s.diag(c, "warning", "FMT_WRAP_ABI", "Dynamic custom Formatter methods, typed nils hidden in interface values and panicking Error methods may differ; verify Gno multi-cause traversal.")
	return true
}

// Static errors.As: the target type is known, so no runtime reflection is
// needed. Keep traversal order and custom As hooks from the Go contract.
func (s *state) errorAs(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	if fn.Sel.Name != "As" || len(c.Args) != 2 {
		return false
	}
	dest, ok := types.Unalias(s.info.TypeOf(c.Args[1])).(*types.Pointer)
	if !ok {
		return false
	}
	t := dest.Elem()
	errType := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	_, isInterface := t.Underlying().(*types.Interface)
	if !isInterface && !types.Implements(t, errType) {
		return false
	}
	txt, ok := s.typeText(t)
	if !ok {
		return false
	}
	name := s.helper("errors-as-v09:"+txt, "ErrorAs", `func $NAME(e error,dst *`+txt+`)bool{if e==nil{return false};if dst==nil{panic("errors: target must be a non-nil pointer")};for e!=nil{if v,ok:=e.(`+txt+`);ok{*dst=v;return true};if a,ok:=e.(interface{As(interface{})bool});ok&&a.As(dst){return true};if u,ok:=e.(interface{Unwrap()error});ok{e=u.Unwrap();continue};if u,ok:=e.(interface{Unwrap()[]error});ok{for _,next:=range u.Unwrap(){if $NAME(next,dst){return true}}};return false};return false}`)
	s.replace(fn, name)
	s.removed[p]++
	s.diag(c, "change", "ERRORS_AS_STATIC", "Specialized errors.As for a known target type, preserving custom As and unwrap traversal.")
	return true
}

func (s *state) errorJoin(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	if fn.Sel.Name != "Join" {
		return false
	}
	typ := s.helper("join-error-v10", "JoinedError", `type $NAME struct{causes []error};func(e *$NAME)Error()string{out:="";for i,x:=range e.causes{if i>0{out+="\n"};out+=x.Error()};return out};func(e *$NAME)Unwrap()[]error{return e.causes}`)
	name := s.helper("join-v10", "JoinErrors", `func $NAME(es ...error)error{var out []error;for _,e:=range es{if e!=nil{out=append(out,e)}};if len(out)==0{return nil};return &`+typ+`{causes:out}}`)
	s.replace(fn, name)
	s.removed[p]++
	s.diag(c, "change", "ERRORS_JOIN", "Generated multi-cause error preserving nil filtering and unwrap order.")
	s.diag(c, "warning", "ERRORS_JOIN_ABI", "Verify Gno errors.Is traversal for multi-cause errors.")
	return true
}
