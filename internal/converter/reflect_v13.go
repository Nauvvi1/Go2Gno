package converter

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"
)

// A reflection-free descriptor for Kind on statically known concrete types.
// This does not emulate arbitrary reflect.Type/Value or runtime type lookup.
var reflectKinds = []string{"invalid", "bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "float32", "float64", "complex64", "complex128", "array", "chan", "func", "interface", "map", "ptr", "slice", "string", "struct", "unsafe.Pointer"}

func (s *state) reflectKindType() (string, bool) {
	if !s.executable {
		return "", false
	}
	parts := []string{}
	for i, k := range reflectKinds {
		parts = append(parts, "case "+strconv.Itoa(i)+":return "+strconv.Quote(k)+";")
	}
	return s.helper("reflect-v13-kind", "ReflectKind", "type $NAME uint;func(k $NAME)String()string{switch k{"+strings.Join(parts, "")+"};return \"kind\"}"), true
}
func reflectKindOf(t types.Type) int {
	switch b := t.Underlying().(type) {
	case *types.Basic:
		for i, k := range reflectKinds {
			if b.Name() == k {
				return i
			}
		}
	case *types.Array:
		return 17
	case *types.Chan:
		return 18
	case *types.Signature:
		return 19
	case *types.Interface:
		return 20
	case *types.Map:
		return 21
	case *types.Pointer:
		return 22
	case *types.Slice:
		return 23
	case *types.Struct:
		return 25
	}
	return -1
}
func (s *state) reflectKindCall(c *ast.CallExpr) bool {
	if !s.executable || len(c.Args) != 0 {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Kind" {
		return false
	}
	inner, ok := sel.X.(*ast.CallExpr)
	if !ok || len(inner.Args) != 1 {
		return false
	}
	fn, ok := inner.Fun.(*ast.SelectorExpr)
	if !ok || fn.Sel.Name != "TypeOf" {
		return false
	}
	id, ok := fn.X.(*ast.Ident)
	if !ok {
		return false
	}
	p, ok := s.info.Uses[id].(*types.PkgName)
	if !ok || p.Imported().Path() != "reflect" {
		return false
	}
	t := types.Default(s.info.TypeOf(inner.Args[0]))
	if t == nil || t == types.Typ[types.UntypedNil] {
		return false
	}
	k := reflectKindOf(t)
	if k <= 0 || k == 20 {
		return false
	}
	typ, ok := s.typeText(t)
	if !ok {
		return false
	}
	kind, ok := s.reflectKindType()
	if !ok {
		return false
	}
	h := s.helper("reflect-v13-kindof:"+typ, "ReflectKindOf", "func $NAME(v "+typ+") "+kind+"{return "+kind+"("+strconv.Itoa(k)+")}")
	s.replace(fn, h)
	s.edits = append(s.edits, edit{s.file.Offset(inner.End()), s.file.Offset(c.End()), ""})
	s.removed[p]++
	s.diag(c, "change", "REFLECT_KIND", "Replaced TypeOf(concrete).Kind() with a static descriptor; full reflection is not implemented.")
	return true
}
func (s *state) reflectEqualCall(c *ast.CallExpr, fn *ast.SelectorExpr, pn *types.PkgName) (success bool) {
	if !s.executable || fn.Sel.Name != "DeepEqual" || len(c.Args) != 2 {
		return false
	}
	a, b := types.Default(s.info.TypeOf(c.Args[0])), types.Default(s.info.TypeOf(c.Args[1]))
	if a == nil || b == nil || !types.Identical(a, b) {
		return false
	}
	rollback := s.fmtSnapshot()
	defer func() {
		if !success {
			rollback()
		}
	}()
	h, ok := s.reflectEqual(a, map[types.Type]bool{})
	if !ok {
		return false
	}
	s.replace(fn, h)
	s.removed[pn]++
	s.diag(c, "change", "REFLECT_EQUAL", "Specialized DeepEqual for statically known acyclic concrete types.")
	return true
}
func (s *state) reflectEqual(t types.Type, stack map[types.Type]bool) (string, bool) {
	if stack[t] {
		return "", false
	}
	typ, ok := s.typeText(t)
	if !ok {
		return "", false
	}
	stack[t] = true
	defer delete(stack, t)
	var body string
	switch v := t.Underlying().(type) {
	case *types.Basic:
		if v.Info()&(types.IsBoolean|types.IsString|types.IsInteger|types.IsFloat) == 0 || v.Kind() == types.Uintptr {
			return "", false
		}
		body = "return a==b"
	case *types.Array, *types.Slice:
		var el types.Type
		isSlice := false
		switch x := v.(type) {
		case *types.Array:
			el = x.Elem()
		case *types.Slice:
			el = x.Elem()
			isSlice = true
		}
		h, ok := s.reflectEqual(el, stack)
		if !ok {
			return "", false
		}
		if isSlice {
			body = `if (a==nil)!=(b==nil)||len(a)!=len(b){return false};if len(a)>0&&&a[0]==&b[0]{return true};`
		}
		body += `for i,x:=range a{if !` + h + `(x,b[i]){return false}};return true`
	case *types.Pointer:
		h, ok := s.reflectEqual(v.Elem(), stack)
		if !ok {
			return "", false
		}
		body = `if a==b{return true};if a==nil||b==nil{return false};return ` + h + `(*a,*b)`
	case *types.Struct:
		for i := 0; i < v.NumFields(); i++ {
			f := v.Field(i)
			if f.Name() == "_" {
				continue
			}
			if !f.Exported() && f.Pkg() != s.pkg {
				return "", false
			}
			h, ok := s.reflectEqual(f.Type(), stack)
			if !ok {
				return "", false
			}
			body += `if !` + h + `(a.` + f.Name() + `,b.` + f.Name() + `){return false};`
		}
		body += "return true"
	case *types.Map:
		// Map identity can bypass NaN equality in Go; only allow simple reflexive values.
		k, ok := v.Key().Underlying().(*types.Basic)
		if !ok || k.Info()&(types.IsString|types.IsBoolean|types.IsInteger) == 0 {
			return "", false
		}
		val, ok := v.Elem().Underlying().(*types.Basic)
		if !ok || val.Info()&(types.IsString|types.IsBoolean|types.IsInteger) == 0 {
			return "", false
		}
		body = `if (a==nil)!=(b==nil)||len(a)!=len(b){return false};for k,v:=range a{x,ok:=b[k];if !ok||v!=x{return false}};return true`
	default:
		return "", false
	}
	return s.helper("reflect-v13-equal:"+typ, "ReflectEqual", "func $NAME(a,b "+typ+")bool{"+body+"}"), true
}
