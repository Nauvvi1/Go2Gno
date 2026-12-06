package converter

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strconv"
	"strings"
)

// One literal %w plus escaped percent signs. Preserve error chains; arbitrary
// format strings, flags, argument indexing and multiple %w remain unsupported.
func (s *state) wrapError(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	if fn.Sel.Name != "Errorf" || len(c.Args) != 2 || c.Ellipsis.IsValid() {
		return false
	}
	tv := s.info.Types[c.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return false
	}
	if t := s.info.TypeOf(c.Args[1]); t == nil || !types.AssignableTo(t, types.Universe.Lookup("error").Type()) {
		return false
	}
	format := constant.StringVal(tv.Value)
	var pre, post strings.Builder
	w := &pre
	seen := false
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			w.WriteByte(format[i])
			continue
		}
		i++
		if i >= len(format) {
			return false
		}
		switch format[i] {
		case '%':
			w.WriteByte('%')
		case 'w':
			if seen {
				return false
			}
			seen = true
			w = &post
		default:
			return false
		}
	}
	if !seen {
		return false
	}
	typ := s.helper("wrapped-error-v09", "WrappedError", `type $NAME struct{message string; cause error};func(e *$NAME)Error()string{return e.message};func(e *$NAME)Unwrap()error{return e.cause}`)
	lit := func(x string) string { return strings.ReplaceAll(strconv.Quote(x), "$", "\\x24") }
	name := s.helper("wrap-error-v09:"+format, "WrapError", "func $NAME(e error)error{m:=\"%!w(<nil>)\";if e!=nil{m=e.Error()};return &"+typ+"{message:"+lit(pre.String())+"+m+"+lit(post.String())+",cause:e}}")
	s.replace(fn, name)
	s.edits = append(s.edits, edit{s.file.Offset(c.Args[0].Pos()), s.file.Offset(c.Args[1].Pos()), ""})
	s.removed[p]++
	s.diag(c, "change", "FMT_WRAP", "Generated a single-cause wrapped error preserving Error and Unwrap.")
	s.diag(c, "warning", "FMT_WRAP_ABI", "Formatting of custom Error/Formatter implementations, typed nils and panicking Error methods may differ; validate explicitly.")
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
