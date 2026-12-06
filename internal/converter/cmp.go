package converter

import (
	"go/ast"
	"go/types"
)

// Concrete cmp operations preserve Go's NaN ordering (NaN is less than all
// non-NaN values and equal to NaN). Do not specialize unresolved constraints.
func (s *state) compareCall(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	if len(c.Args) != 2 || c.Ellipsis.IsValid() || (fn.Sel.Name != "Compare" && fn.Sel.Name != "Less") {
		return false
	}
	var t types.Type
	if i, ok := s.info.Instances[fn.Sel]; ok && i.TypeArgs.Len() == 1 {
		t = i.TypeArgs.At(0)
	} else {
		t = s.info.TypeOf(c.Args[0])
	}
	if t == nil {
		return false
	}
	if b, ok := t.(*types.Basic); ok && b.Info()&types.IsUntyped != 0 {
		t = types.Default(t)
	}
	b, ok := t.Underlying().(*types.Basic)
	if !ok || b.Info()&(types.IsInteger|types.IsFloat|types.IsString) == 0 || b.Kind() == types.Uintptr {
		return false
	}
	typ, ok := s.typeText(t)
	if !ok {
		return false
	}
	body := "if a<b{return -1};if a>b{return 1};return 0"
	if b.Info()&types.IsFloat != 0 {
		body = "if a!=a {if b!=b{return 0};return -1};if b!=b{return 1};" + body
	}
	h := s.helper("cmp:"+typ, "Compare", "func $NAME(a,b "+typ+") int {"+body+"}")
	if fn.Sel.Name == "Less" {
		h = s.helper("cmp-less:"+typ, "Less", "func $NAME(a,b "+typ+")bool{return "+h+"(a,b)<0}")
	}
	s.replace(fn, h)
	s.removed[p]++
	s.diag(c, "change", "CMP_CONCRETE", "Specialized concrete cmp comparison with Go-compatible NaN ordering.")
	return true
}
