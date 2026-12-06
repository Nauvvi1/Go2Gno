package converter

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
)

type binaryShape struct {
	typ, kind string
	size      int
	elem      *binaryShape
	fields    []binaryField
	floating  bool
}
type binaryField struct {
	name string
	node *binaryShape
}

// Static binary codecs accept fixed-width data only. Slices may appear only
// at the top level, and unnamed padding fields are encoded as zero bytes.
func (s *state) binaryShape(t types.Type, top bool, budget *int) *binaryShape {
	if t == nil || *budget <= 0 {
		return nil
	}
	*budget--
	t = types.Unalias(t)
	txt, ok := s.typeText(t)
	if !ok {
		return nil
	}
	n := &binaryShape{typ: txt}
	switch x := t.Underlying().(type) {
	case *types.Basic:
		switch x.Kind() {
		case types.Bool:
			n.kind = "bool"
			n.size = 1
		case types.Int8, types.Uint8:
			n.size = 1
		case types.Int16, types.Uint16:
			n.size = 2
		case types.Int32, types.Uint32, types.Float32:
			n.size = 4
		case types.Int64, types.Uint64, types.Float64:
			n.size = 8
		default:
			return nil
		}
		if n.kind == "" {
			n.kind = "number"
		}
		n.floating = x.Info()&types.IsFloat != 0
	case *types.Struct:
		n.kind = "struct"
		for i := 0; i < x.NumFields(); i++ {
			f := x.Field(i)
			if !f.Exported() && f.Name() != "_" {
				return nil
			}
			a := s.binaryShape(f.Type(), false, budget)
			if a == nil || n.size > 1<<20-a.size {
				return nil
			}
			n.size += a.size
			n.fields = append(n.fields, binaryField{f.Name(), a})
		}
	case *types.Array:
		n.kind = "array"
		n.elem = s.binaryShape(x.Elem(), false, budget)
		if n.elem == nil || x.Len() > 1<<20 || int64(n.elem.size)*x.Len() > 1<<20 {
			return nil
		}
		n.size = int(x.Len()) * n.elem.size
	case *types.Slice:
		if !top {
			return nil
		}
		n.kind = "slice"
		n.elem = s.binaryShape(x.Elem(), false, budget)
		if n.elem == nil {
			return nil
		}
		n.size = n.elem.size
	case *types.Pointer:
		if !top {
			return nil
		}
		n.kind = "ptr"
		n.elem = s.binaryShape(x.Elem(), true, budget)
		if n.elem == nil || n.elem.kind == "ptr" {
			return nil
		}
		n.size = n.elem.size
	default:
		return nil
	}
	return n
}
func binarySizeExpr(n *binaryShape, v string) string {
	switch n.kind {
	case "slice":
		return fmt.Sprintf("len(%s)*%d", v, n.size)
	case "ptr":
		return binarySizeExpr(n.elem, "(*"+v+")")
	}
	return fmt.Sprint(n.size)
}
func binaryHasFloat(n *binaryShape) bool {
	if n.floating {
		return true
	}
	if n.elem != nil && binaryHasFloat(n.elem) {
		return true
	}
	for _, f := range n.fields {
		if binaryHasFloat(f.node) {
			return true
		}
	}
	return false
}
func binaryBody(n *binaryShape, v string, read bool, mathAlias string, counter *int, reflected bool) string {
	switch n.kind {
	case "ptr":
		return binaryBody(n.elem, "(*"+v+")", read, mathAlias, counter, reflected)
	case "slice", "array":
		*counter++
		i := fmt.Sprintf("idx%d", *counter)
		return "for " + i + ":=range " + v + "{" + binaryBody(n.elem, v+"["+i+"]", read, mathAlias, counter, reflected) + "};"
	case "struct":
		var b strings.Builder
		for _, f := range n.fields {
			if f.name == "_" {
				fmt.Fprintf(&b, "off+=%d;", f.node.size)
			} else {
				b.WriteString(binaryBody(f.node, v+"."+f.name, read, mathAlias, counter, reflected))
			}
		}
		return b.String()
	case "bool":
		if read {
			return v + "=(" + n.typ + ")(data[off]!=0);off++;"
		}
		return "if " + v + "{data[off]=1};off++;"
	case "number":
		bits := n.size * 8
		value := v
		var op string
		if n.floating && n.size == 4 && reflected {
			if read {
				return fmt.Sprintf("{u:=order.Uint32(data[off:]);if u&0x7f800000==0x7f800000&&u&0x007fffff!=0{u|=0x00400000};%s=(%s)(%s.Float32frombits(u));off+=4;};", v, n.typ, mathAlias)
			}
			return fmt.Sprintf("{u:=%s.Float32bits(float32(%s));if u&0x7f800000==0x7f800000&&u&0x007fffff!=0{u|=0x00400000};order.PutUint32(data[off:],u);off+=4;};", mathAlias, v)
		}
		if read {
			if n.size == 1 {
				op = "data[off]"
			} else {
				op = fmt.Sprintf("order.Uint%d(data[off:])", bits)
			}
			if n.floating {
				op = fmt.Sprintf("%s.Float%dfrombits(%s)", mathAlias, bits, op)
			}
			return fmt.Sprintf("%s=(%s)(%s);off+=%d;", v, n.typ, op, n.size)
		}
		if n.floating {
			value = fmt.Sprintf("%s.Float%dbits(float%d(%s))", mathAlias, bits, bits, v)
		}
		if n.size == 1 {
			return fmt.Sprintf("data[off]=byte(%s);off++;", value)
		}
		return fmt.Sprintf("order.PutUint%d(data[off:],uint%d(%s));off+=%d;", bits, bits, value, n.size)
	}
	return ""
}
func (s *state) binaryStatic(c *ast.CallExpr, fn *ast.SelectorExpr, pn *types.PkgName) bool {
	mode := fn.Sel.Name
	idx := 2
	if mode == "Size" && len(c.Args) == 1 {
		idx = 0
	} else if (mode != "Read" && mode != "Write") || len(c.Args) != 3 {
		return false
	}
	budget := 128
	n := s.binaryShape(s.info.TypeOf(c.Args[idx]), true, &budget)
	if n == nil {
		return false
	}
	if mode == "Read" && n.kind != "ptr" && n.kind != "slice" {
		return false
	}
	if n.kind == "ptr" && n.elem.kind == "slice" && mode != "Size" {
		return false
	}
	if mode == "Size" {
		body := ""
		if n.kind == "ptr" {
			body = "if v==nil{return -1};"
		}
		body += "return " + binarySizeExpr(n, "v")
		name := s.helper("binary-size:"+n.typ, "BinarySize", "func $NAME(v "+n.typ+")int{"+body+"}")
		s.replace(fn, name)
		s.removed[pn]++
		s.diag(c, "change", "BINARY_STATIC", "Generated static binary.Size for a fixed-width type.")
		return true
	}
	// Preflight aliases so failed generation cannot leave unused imports.
	for id, obj := range s.info.Defs {
		if pn, ok := obj.(*types.PkgName); ok && id.Pos() >= s.file.Pos(0) && id.Pos() <= s.file.Pos(s.file.Size()) && (id.Name == "." || id.Name == "_") {
			switch pn.Imported().Path() {
			case "math", "io", "errors":
				return false
			}
		}
	}
	read := mode == "Read"
	mathAlias := ""
	if binaryHasFloat(n) {
		var ok bool
		mathAlias, ok = s.helperImport("math", "BinaryMath")
		if !ok {
			return false
		}
	}
	er, ok := s.helperImport("errors", "BinaryErrors")
	if !ok {
		return false
	}
	order := "interface{Uint16([]byte)uint16;Uint32([]byte)uint32;Uint64([]byte)uint64;PutUint16([]byte,uint16);PutUint32([]byte,uint32);PutUint64([]byte,uint64);String()string}"
	body := ""
	if n.kind == "ptr" {
		body = "if v==nil{return " + er + ".New(\"nil binary destination or value\")};"
	}
	body += "size:=" + binarySizeExpr(n, "v") + ";if size<0{return " + er + ".New(\"binary size overflow\")};data:=make([]byte,size);off:=0;_ = off;"
	params := "w interface{Write([]byte)(int,error)},order " + order + ",v " + n.typ
	if read {
		ioAlias, ok := s.helperImport("io", "BinaryIO")
		if !ok {
			return false
		}
		params = "r interface{Read([]byte)(int,error)},order " + order + ",v " + n.typ
		body += "if _,e:=" + ioAlias + ".ReadFull(r,data);e!=nil{return e};"
	}
	count := 0
	// Go's reflection path quiets signaling float32 NaNs; exact scalar/slice
	// fast paths preserve their original bit patterns.
	t := types.Unalias(s.info.TypeOf(c.Args[idx]))
	f32 := types.Typ[types.Float32]
	fastFloat32 := types.Identical(t, f32) || types.Identical(t, types.NewPointer(f32)) || types.Identical(t, types.NewSlice(f32))
	body += binaryBody(n, "v", read, mathAlias, &count, !fastFloat32)
	if read {
		body += "return nil"
	} else {
		body += "_,e:=w.Write(data);return e"
	}
	name := s.helper("binary-"+mode+":"+n.typ, "Binary"+mode, "func $NAME("+params+")error{"+body+"}")
	s.replace(fn, name)
	s.removed[pn]++
	s.diag(c, "change", "BINARY_STATIC", "Generated reflection-free binary codec with original byte order and fixed-width field layout.")
	s.diag(c, "warning", "BINARY_ERROR_ABI", "Unsupported/nil types, error messages and custom Reader/Writer or byte-order behavior require review.")
	return true
}
