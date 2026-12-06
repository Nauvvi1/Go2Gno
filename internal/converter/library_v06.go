package converter

import (
	"go/ast"
	"go/types"
	"strings"
)

// Concrete operations use the instantiated signature, not the argument's
// expression type (which can be an untyped nil or a different named slice).
func (s *state) libraryV06(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	name := p.Imported().Path() + "." + fn.Sel.Name
	sig, ok := s.info.TypeOf(c.Fun).(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return false
	}
	t := sig.Params().At(0).Type()
	typ, ok := s.typeText(t)
	if !ok {
		return false
	}
	var elem, body, params, result string
	params = "a " + typ
	slice, isSlice := t.Underlying().(*types.Slice)
	if isSlice {
		elem, _ = s.typeText(slice.Elem())
	}
	if elem != "" {
		switch name {
		case "slices.Clip":
			result = typ
			body = "return a[:len(a):len(a)]"
		case "slices.Grow":
			result = typ
			params += ", n int"
			body = `if n<0{panic("negative grow")};if n>cap(a)-len(a){old:=len(a);a=append(a[:cap(a)],make([]` + elem + `,n-(cap(a)-old))...)[:old]};return a`
		case "slices.Insert":
			result = typ
			params += ", i int, v ..." + elem
			body = `_ = a[i:];if len(v)==0{return a};old:=len(a);tmp:=append([]` + elem + `(nil),v...);a=append(a,make([]` + elem + `,len(tmp))...);copy(a[i+len(tmp):],a[i:old]);copy(a[i:],tmp);return a`
		case "slices.Replace":
			result = typ
			params += ", i,j int,v ..." + elem
			body = `_ = a[i:j:len(a)];old:=len(a);tmp:=append([]` + elem + `(nil),v...);n:=old-(j-i)+len(tmp);if n>old{a=append(a,make([]` + elem + `,n-old)...)};copy(a[i+len(tmp):],a[j:old]);copy(a[i:],tmp);var z ` + elem + `;for k:=n;k<old;k++{a[k]=z};return a[:n]`
		case "slices.IndexFunc", "slices.ContainsFunc":
			params += ", f func(" + elem + ")bool"
			if name == "slices.IndexFunc" {
				result = "int"
				body = "for i,v:=range a{if f(v){return i}};return -1"
			} else {
				result = "bool"
				body = "for _,v:=range a{if f(v){return true}};return false"
			}
		case "slices.DeleteFunc":
			params += ", f func(" + elem + ")bool"
			result = typ
			body = "n:=0;for n<len(a)&&!f(a[n]){n++};if n==len(a){return a};for j:=n+1;j<len(a);j++{v:=a[j];if !f(v){a[n]=v;n++}};var z " + elem + ";for i:=n;i<len(a);i++{a[i]=z};return a[:n]"
		case "slices.CompactFunc":
			params += ", f func(" + elem + "," + elem + ")bool"
			result = typ
			body = "if len(a)<2{return a};n:=1;for n<len(a)&&!f(a[n],a[n-1]){n++};if n==len(a){return a};for i:=n+1;i<len(a);i++{if !f(a[i],a[i-1]){a[n]=a[i];n++}};var z " + elem + ";for i:=n;i<len(a);i++{a[i]=z};return a[:n]"
		case "slices.EqualFunc", "slices.CompareFunc":
			if sig.Params().Len() != 3 {
				return false
			}
			b := sig.Params().At(1).Type()
			bt, ok := s.typeText(b)
			if !ok {
				return false
			}
			bs, ok := b.Underlying().(*types.Slice)
			if !ok {
				return false
			}
			be, ok := s.typeText(bs.Elem())
			if !ok {
				return false
			}
			params += ", b " + bt + ", f func(" + elem + "," + be + ")"
			if name == "slices.EqualFunc" {
				params += "bool"
				result = "bool"
				body = "if len(a)!=len(b){return false};for i:=range a{if !f(a[i],b[i]){return false}};return true"
			} else {
				params += "int"
				result = "int"
				body = "for i:=0;i<len(a)&&i<len(b);i++{if c:=f(a[i],b[i]);c!=0{return c}};if len(a)<len(b){return -1};if len(a)>len(b){return 1};return 0"
			}
		case "slices.Compare":
			b, ok := slice.Elem().Underlying().(*types.Basic)
			if !ok || b.Info()&(types.IsInteger|types.IsString|types.IsFloat) == 0 {
				return false
			}
			params += ", b " + typ
			result = "int"
			body = "for i:=0;i<len(a)&&i<len(b);i++{x,y:=a[i],b[i];"
			if b.Info()&types.IsFloat != 0 {
				body += "if x!=x{if y==y{return -1};continue};if y!=y{return 1};"
			}
			body += "if x<y{return -1};if x>y{return 1}};if len(a)<len(b){return -1};if len(a)>len(b){return 1};return 0"
		case "slices.SortFunc", "slices.SortStableFunc", "slices.IsSortedFunc", "slices.MinFunc", "slices.MaxFunc":
			params += ", f func(" + elem + "," + elem + ")int"
			switch name {
			case "slices.SortFunc":
				body = "sift:=func(root,end int){for root<end/2{child:=2*root+1;if child+1<end&&f(a[child],a[child+1])<0{child++};if f(a[root],a[child])>=0{return};a[root],a[child]=a[child],a[root];root=child}};for i:=len(a)/2;i>0;i--{sift(i-1,len(a))};for end:=len(a);end>1;end--{a[0],a[end-1]=a[end-1],a[0];sift(0,end-1)}"
			case "slices.SortStableFunc":
				body = "if len(a)<2{return};tmp:=make([]" + elem + ",len(a));var sortRange func(int,int);sortRange=func(lo,hi int){if hi-lo<2{return};mid:=lo+(hi-lo)/2;sortRange(lo,mid);sortRange(mid,hi);i,j,k:=lo,mid,lo;for i<mid&&j<hi{if f(a[i],a[j])<=0{tmp[k]=a[i];i++}else{tmp[k]=a[j];j++};k++};for i<mid{tmp[k]=a[i];i++;k++};for j<hi{tmp[k]=a[j];j++;k++};copy(a[lo:hi],tmp[lo:hi])};sortRange(0,len(a))"
			case "slices.IsSortedFunc":
				result = "bool"
				body = "for i:=len(a)-1;i>0;i--{if f(a[i],a[i-1])<0{return false}};return true"
			default:
				result = elem
				op := "<"
				if name == "slices.MaxFunc" {
					op = ">"
				}
				body = "if len(a)==0{panic(\"empty slice\")};v:=a[0];for _,x:=range a[1:]{if f(x,v)" + op + "0{v=x}};return v"
			}
		case "slices.BinarySearch", "slices.BinarySearchFunc":
			if sig.Params().Len() < 2 {
				return false
			}
			target, ok := s.typeText(sig.Params().At(1).Type())
			if !ok {
				return false
			}
			params += ", v " + target
			result = "(int,bool)"
			if name == "slices.BinarySearchFunc" {
				params += ", f func(" + elem + "," + target + ")int"
				body = "lo,hi:=0,len(a);for lo<hi{mid:=lo+(hi-lo)/2;if f(a[mid],v)<0{lo=mid+1}else{hi=mid}};return lo,lo<len(a)&&f(a[lo],v)==0"
			} else {
				b, ok := slice.Elem().Underlying().(*types.Basic)
				if !ok || b.Info()&(types.IsInteger|types.IsString|types.IsFloat) == 0 {
					return false
				}
				less := "a[mid]<v"
				equal := "a[lo]==v"
				if b.Info()&types.IsFloat != 0 {
					less = "a[mid]<v||(a[mid]!=a[mid]&&v==v)"
					equal = "(a[lo]==v||(a[lo]!=a[lo]&&v!=v))"
				}
				body = "lo,hi:=0,len(a);for lo<hi{mid:=lo+(hi-lo)/2;if " + less + "{lo=mid+1}else{hi=mid}};return lo,lo<len(a)&&" + equal
			}

		}
	}
	if m, ok := t.Underlying().(*types.Map); ok {
		k, kok := s.typeText(m.Key())
		v, vok := s.typeText(m.Elem())
		if !kok || !vok {
			return false
		}
		switch name {
		case "maps.DeleteFunc":
			params += ", f func(" + k + "," + v + ")bool"
			body = "for k,v:=range a{if f(k,v){delete(a,k)}}"
		case "maps.Copy", "maps.Equal", "maps.EqualFunc":
			if sig.Params().Len() < 2 {
				return false
			}
			b := sig.Params().At(1).Type()
			bt, ok := s.typeText(b)
			if !ok {
				return false
			}
			if bt == typ && name != "maps.EqualFunc" {
				return false
			}
			params += ", b " + bt
			if name == "maps.Copy" {
				body = "for k,v:=range b{a[k]=v}"
			} else {
				result = "bool"
				cmp := "v!=other"
				if name == "maps.EqualFunc" {
					bm, ok := b.Underlying().(*types.Map)
					if !ok {
						return false
					}
					be, ok := s.typeText(bm.Elem())
					if !ok {
						return false
					}
					params += ", f func(" + v + "," + be + ")bool"
					cmp = "!f(v,other)"
				}
				body = "if len(a)!=len(b){return false};for k,v:=range a{other,ok:=b[k];if !ok||" + cmp + "{return false}};return true"
			}
		}
	}
	if body == "" {
		return false
	}
	n := s.helper(name+":"+params, "V06"+strings.ReplaceAll(name, ".", ""), "func $NAME("+params+") "+result+" {"+body+"}")
	s.replace(c.Fun, n)
	s.removed[p]++
	s.diag(c, "change", "STDLIB_"+strings.ToUpper(strings.ReplaceAll(name, ".", "_")), "Specialized "+name+" with a concrete sequential helper.")
	return true
}

// Explicit type arguments are supported for an otherwise supported call. The
// existing helper replaces the selector; extend that edit over the type list.
func (s *state) explicitLibrary(c *ast.CallExpr) bool {
	var base ast.Expr
	switch x := c.Fun.(type) {
	case *ast.IndexExpr:
		base = x.X
	case *ast.IndexListExpr:
		base = x.X
	default:
		return false
	}
	fn, ok := base.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := fn.X.(*ast.Ident)
	if !ok {
		return false
	}
	p, ok := s.info.Uses[id].(*types.PkgName)
	if !ok {
		return false
	}
	ip := p.Imported().Path()
	if ip != "slices" && ip != "maps" && ip != "cmp" {
		return false
	}
	before := len(s.edits)
	if ip == "cmp" {
		s.compareCall(c, fn, p)
	} else {
		s.library(c, fn, p)
	}
	for i := before; i < len(s.edits); i++ {
		if s.edits[i].start == s.file.Offset(fn.Pos()) {
			if s.edits[i].end == s.file.Offset(fn.End()) {
				s.edits[i].end = s.file.Offset(c.Fun.End())
			}
			return true
		}
	}
	return false
}
