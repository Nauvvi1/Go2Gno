package converter

import (
	"go/ast"
	"go/types"
	"strings"
)

// Concrete operations for modern Go collections. All helpers retain the
// instantiated container type. Unsupported types leave the original diagnostic.
func (s *state) libraryV07(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	name := p.Imported().Path() + "." + fn.Sel.Name
	sig, ok := s.info.TypeOf(c.Fun).(*types.Signature)
	if !ok || sig.Params().Len() == 0 {
		return false
	}
	var t types.Type = sig.Params().At(0).Type()
	if name == "slices.Concat" {
		a, ok := t.Underlying().(*types.Slice)
		if !ok {
			return false
		}
		t = a.Elem()
	}
	typ, ok := s.typeText(t)
	if !ok {
		return false
	}
	sl, ok := t.Underlying().(*types.Slice)
	if !ok {
		return false
	}
	el, ok := s.typeText(sl.Elem())
	if !ok {
		return false
	}
	params, result, body := "a "+typ, "", ""
	switch name {
	case "slices.Concat":
		params = "a ..." + typ
		result = typ
		body = `n:=0;for _,x:=range a{if len(x)>int(^uint(0)>>1)-n{panic("len out of range")};n+=len(x)};if n==0{return nil};r:=make(` + typ + `,0,n);for _,x:=range a{r=append(r,x...)};return r`
	case "slices.Repeat":
		params += ", count int"
		result = typ
		body = `if count<0{panic("cannot be negative")};if len(a)>0&&count>int(^uint(0)>>1)/len(a){panic("repeat size overflow")};r:=make(` + typ + `,len(a)*count);n:=copy(r,a);for n<len(r){n+=copy(r[n:],r[:n])};return r`
	case "slices.Sort", "slices.IsSorted", "slices.Min", "slices.Max":
		b, ok := sl.Elem().Underlying().(*types.Basic)
		if !ok || b.Info()&types.IsFloat == 0 {
			return false
		}
		// Match cmp.Less: NaNs sort before non-NaNs, including multiple NaNs.
		less := `less:=func(x,y ` + el + `)bool{return x<y||(x!=x&&y==y)};`
		switch name {
		case "slices.Sort":
			body = less + `sift:=func(root,end int){for root<end/2{child:=2*root+1;if child+1<end&&less(a[child],a[child+1]){child++};if !less(a[root],a[child]){return};a[root],a[child]=a[child],a[root];root=child}};for i:=len(a)/2;i>0;i--{sift(i-1,len(a))};for end:=len(a);end>1;end--{a[0],a[end-1]=a[end-1],a[0];sift(0,end-1)}`
		case "slices.IsSorted":
			result = "bool"
			body = less + `for i:=len(a)-1;i>0;i--{if less(a[i],a[i-1]){return false}};return true`
		default:
			m, ok := s.helperImport("math", "Math")
			if !ok {
				return false
			}
			result = el
			op := "<"
			zero := m + ".Signbit(float64(x))"
			if name == "slices.Max" {
				op = ">"
				zero = "!" + zero
			}
			body = `if len(a)==0{panic("empty slice")};v:=a[0];for _,x:=range a[1:]{if v!=v{return v};if x!=x{return x};if x` + op + `v||(x==0&&v==0&&` + zero + `){v=x}};return v`
		}
	default:
		return false
	}
	n := s.helper(name+":"+params, "V07"+strings.ReplaceAll(name, ".", ""), "func $NAME("+params+") "+result+" {"+body+"}")
	s.replace(c.Fun, n)
	s.removed[p]++
	s.diag(c, "change", "STDLIB_"+strings.ToUpper(strings.ReplaceAll(name, ".", "_")), "Specialized "+name+" with a concrete sequential helper; verify gas and capacity-sensitive behavior.")
	return true
}

// Go sort.Slice helpers depend on reflection. Use a typed slice and the original
// index comparator instead, with no reflection. Comparator invocation order is
// deliberately unspecified, as it is in Go's sorting API.
func (s *state) sortV07(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	if len(c.Args) != 2 {
		return false
	}
	name := fn.Sel.Name
	params, result, body := "", "", ""
	if name == "Find" {
		params = "n int, cmp func(int) int"
		result = "(int,bool)"
		body = `i,j:=0,n;for i<j{h:=i+(j-i)/2;if cmp(h)>0{i=h+1}else{j=h}};return i,i<n&&cmp(i)==0`
	} else {
		t := s.info.TypeOf(c.Args[0])
		if t == nil {
			return false
		}
		if _, ok := t.Underlying().(*types.Slice); !ok {
			return false
		}
		typ, ok := s.typeText(t)
		if !ok {
			return false
		}
		params = "a " + typ + ", less func(int,int)bool"
		switch name {
		case "Slice":
			body = `sift:=func(root,end int){for root<end/2{child:=2*root+1;if child+1<end&&less(child,child+1){child++};if !less(root,child){return};a[root],a[child]=a[child],a[root];root=child}};for i:=len(a)/2;i>0;i--{sift(i-1,len(a))};for end:=len(a);end>1;end--{a[0],a[end-1]=a[end-1],a[0];sift(0,end-1)}`
		case "SliceStable":
			body = `for i:=1;i<len(a);i++{for j:=i;j>0&&less(j,j-1);j--{a[j],a[j-1]=a[j-1],a[j]}}`
		case "SliceIsSorted":
			result = "bool"
			body = `for i:=len(a)-1;i>0;i--{if less(i,i-1){return false}};return true`
		default:
			return false
		}
	}
	n := s.helper("sort."+name+":"+params, "V07Sort"+name, "func $NAME("+params+") "+result+" {"+body+"}")
	s.replace(fn, n)
	s.removed[p]++
	s.diag(c, "change", "SORT_TYPED", "Replaced reflection-based sort helper with typed sequential implementation.")
	if name == "Slice" || name == "SliceStable" {
		s.diag(c, "warning", "SORT_ORDER", "Comparator invocation order may differ from Go; unstable tie order is unspecified and stable sorting uses a quadratic insertion algorithm.")
	}
	return true
}
