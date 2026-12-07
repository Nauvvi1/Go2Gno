package converter

import (
	"go/ast"
	"go/constant"
	"go/types"
	compat "go2gno/internal/compatstdlib/ports/template"
	std "text/template"
)

func templateDataType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(types.Default(t))
	if b, ok := t.(*types.Basic); ok {
		return b.Kind() == types.UntypedNil || (b.Info()&(types.IsBoolean|types.IsInteger|types.IsFloat|types.IsString) != 0 && b.Kind() != types.Uintptr)
	}
	if sl, ok := t.(*types.Slice); ok {
		b, ok := types.Unalias(sl.Elem()).(*types.Basic)
		if !ok {
			return false
		}
		switch b.Kind() {
		case types.String, types.Int, types.Int64, types.Uint64, types.Float64, types.Bool:
			return true
		}
	}
	return false
}

// All template use is redirected together, but only when every Parse is a
// constant in the supported grammar and every Execute has a known data type.
func templateProfile(groups map[string]*group) bool {
	for _, g := range groups {
		if g.info == nil {
			continue
		}
		used := map[*ast.Ident]bool{}
		safe := true
		for _, f := range g.files {
			ast.Inspect(f, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := c.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				fn, ok := g.info.Uses[sel.Sel].(*types.Func)
				if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "text/template" {
					return true
				}
				used[sel.Sel] = true
				switch fn.Name() {
				case "New", "Must", "Name":
					return true
				case "Parse":
					if len(c.Args) != 1 {
						safe = false
						return false
					}
					v := g.info.Types[c.Args[0]].Value
					if v == nil || v.Kind() != constant.String {
						safe = false
						return false
					}
					txt := constant.StringVal(v)
					if _, err := std.New("check").Parse(txt); err != nil {
						safe = false
						return false
					}
					if _, err := compat.New("check").Parse(txt); err != nil {
						safe = false
						return false
					}
				case "Execute":
					if len(c.Args) != 2 || !templateDataType(g.info.TypeOf(c.Args[1])) {
						safe = false
						return false
					}
				default:
					safe = false
					return false
				}
				return true
			})
		}
		if !safe {
			return false
		}
		for id, o := range g.info.Uses {
			if o == nil || o.Pkg() == nil || o.Pkg().Path() != "text/template" {
				continue
			}
			switch x := o.(type) {
			case *types.Func:
				if !used[id] {
					return false
				}
			case *types.TypeName:
				if x.Name() != "Template" {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}
