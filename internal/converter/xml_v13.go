package converter

import (
	"go/ast"
	"go/types"
	"reflect"
	"strconv"
	"strings"
)

// Statically known XML structs with simple element names, scalar attributes,
// chardata, nested structs, repeated slices and nil pointers. Reject namespace,
// XMLName, custom marshalers, ambiguous paths and unsupported shapes.
func (s *state) xmlMarshalCall(c *ast.CallExpr, fn *ast.SelectorExpr, pn *types.PkgName) (success bool) {
	if fn.Sel.Name != "Marshal" || len(c.Args) != 1 {
		return false
	}
	t := types.Default(s.info.TypeOf(c.Args[0]))
	if t == nil {
		return false
	}
	name := xmlTypeName(t)
	if name == "" {
		return false
	}
	rollback := s.fmtSnapshot()
	defer func() {
		if !success {
			rollback()
		}
	}()
	h, ok := s.xmlValue(t, map[types.Type]bool{})
	if !ok {
		return false
	}
	typ, ok := s.typeText(t)
	if !ok {
		return false
	}
	n := s.helper("xml-v13-marshal:"+typ, "XMLMarshal", "func $NAME(v "+typ+")([]byte,error){return []byte("+h+"(v,"+strconv.Quote(name)+")),nil}")
	s.replace(fn, n)
	s.removed[pn]++
	s.diag(c, "change", "XML_STATIC", "Generated reflection-free XML Marshal for a statically known supported shape.")
	return true
}
func xmlTypeName(t types.Type) string {
outer:
	for {
		switch x := t.Underlying().(type) {
		case *types.Pointer:
			t = x.Elem()
			continue
		case *types.Slice:
			t = x.Elem()
			continue
		case *types.Array:
			t = x.Elem()
			continue
		default:
			break outer
		}
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		return n.Obj().Name()
	}
	if b, ok := t.Underlying().(*types.Basic); ok {
		return b.Name()
	}
	return ""
}
func xmlSimpleName(n string) bool {
	if n == "" {
		return false
	}
	for i, r := range n {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || i > 0 && (r >= '0' && r <= '9' || r == '-' || r == '.')) {
			return false
		}
	}
	return true
}
func (s *state) xmlEscape() string {
	return s.helper("xml-v13-escape", "XMLEscape", `func $NAME(s string)string{out:="";for _,r:=range s{switch r{case '"':out+="&#34;";case '\'':out+="&#39;";case '&':out+="&amp;";case '<':out+="&lt;";case '>':out+="&gt;";case '\t':out+="&#x9;";case '\n':out+="&#xA;";case '\r':out+="&#xD;";default:if r<0x20||r>=0xd800&&r<=0xdfff||r==0xfffe||r==0xffff{out+="\ufffd"}else{out+=string(r)}}};return out}`)
}
func (s *state) xmlScalar(t types.Type, expr string) (string, bool) {
	b, ok := t.Underlying().(*types.Basic)
	if !ok || !plainFmt(t) {
		return "", false
	}
	if b.Info()&types.IsString != 0 {
		return s.xmlEscape() + "(string(" + expr + "))", true
	}
	sc, ok := s.formatStrconv()
	if !ok {
		return "", false
	}
	switch {
	case b.Info()&types.IsBoolean != 0:
		return sc + ".FormatBool(bool(" + expr + "))", true
	case b.Info()&types.IsInteger != 0 && b.Kind() != types.Uintptr:
		if b.Info()&types.IsUnsigned != 0 {
			return sc + ".FormatUint(uint64(" + expr + "),10)", true
		}
		return sc + ".FormatInt(int64(" + expr + "),10)", true
	case b.Info()&types.IsFloat != 0:
		bits := 64
		if b.Kind() == types.Float32 {
			bits = 32
		}
		return sc + ".FormatFloat(float64(" + expr + "),'g',-1," + strconv.Itoa(bits) + ")", true
	}
	return "", false
}
func xmlEmpty(t types.Type, v string) (string, bool) {
	switch x := t.Underlying().(type) {
	case *types.Pointer:
		return v + "==nil", true
	case *types.Slice, *types.Array:
		return "len(" + v + ")==0", true
	case *types.Basic:
		switch {
		case x.Info()&types.IsString != 0:
			return v + `==""`, true
		case x.Info()&types.IsBoolean != 0:
			return "!" + v, true
		case x.Info()&(types.IsInteger|types.IsFloat) != 0:
			return v + "==0", true
		}
	case *types.Struct:
		return "false", true
	}
	return "", false
}
func (s *state) xmlValue(t types.Type, stack map[types.Type]bool) (string, bool) {
	if stack[t] {
		return "", false
	}
	typ, ok := s.typeText(t)
	if !ok {
		return "", false
	}
	stack[t] = true
	defer delete(stack, t)
	for _, x := range []types.Type{t, types.NewPointer(t)} {
		ms := types.NewMethodSet(x)
		for i := 0; i < ms.Len(); i++ {
			switch ms.At(i).Obj().Name() {
			case "MarshalXML", "MarshalXMLAttr", "MarshalText":
				return "", false
			}
		}
	}
	body := ""
	switch x := t.Underlying().(type) {
	case *types.Basic:
		part, ok := s.xmlScalar(t, "v")
		if !ok {
			return "", false
		}
		body = `return "<"+tag+">"+` + part + `+"</"+tag+">"`
	case *types.Pointer:
		h, ok := s.xmlValue(x.Elem(), stack)
		if !ok {
			return "", false
		}
		body = `if v==nil{return ""};return ` + h + `(*v,tag)`
	case *types.Slice, *types.Array:
		var el types.Type
		switch y := x.(type) {
		case *types.Slice:
			el = y.Elem()
		case *types.Array:
			el = y.Elem()
		}
		if b, ok := el.Underlying().(*types.Basic); ok && b.Kind() == types.Uint8 {
			return "", false
		}
		h, ok := s.xmlValue(el, stack)
		if !ok {
			return "", false
		}
		body = `out:="";for _,e:=range v{out+=` + h + `(e,tag)};return out`
	case *types.Struct:
		attrs, fields := []string{}, []string{}
		seen := map[string]bool{}
		for i := 0; i < x.NumFields(); i++ {
			f := x.Field(i)
			if !f.Exported() {
				continue
			}
			if f.Embedded() || f.Name() == "XMLName" {
				return "", false
			}
			tag := reflect.StructTag(x.Tag(i)).Get("xml")
			if tag == "-" {
				continue
			}
			parts := strings.Split(tag, ",")
			name := parts[0]
			if name == "" {
				name = f.Name()
			}
			if !xmlSimpleName(name) {
				return "", false
			}
			flags := map[string]bool{}
			for _, p := range parts[1:] {
				if p != "attr" && p != "omitempty" && p != "chardata" && p != "" {
					return "", false
				}
				flags[p] = true
			}
			if flags["attr"] && flags["chardata"] {
				return "", false
			}
			k := name + ":" + strconv.FormatBool(flags["attr"])
			if seen[k] && !flags["chardata"] {
				return "", false
			}
			seen[k] = true
			expr := "v." + f.Name()
			stmt := ""
			if flags["attr"] || flags["chardata"] {
				v, ok := s.xmlScalar(f.Type(), expr)
				if !ok {
					return "", false
				}
				if flags["attr"] {
					stmt = `out+=` + strconv.Quote(" "+name+`="`) + `+` + v + `+"\"";`
				} else {
					stmt = "out+=" + v + ";"
				}
			} else {
				h, ok := s.xmlValue(f.Type(), stack)
				if !ok {
					return "", false
				}
				stmt = "out+=" + h + "(" + expr + "," + strconv.Quote(name) + ");"
			}
			if flags["omitempty"] {
				empty, ok := xmlEmpty(f.Type(), expr)
				if !ok {
					return "", false
				}
				stmt = "if !(" + empty + "){" + stmt + "};"
			}
			if flags["attr"] {
				attrs = append(attrs, stmt)
			} else {
				fields = append(fields, stmt)
			}
		}
		body = `out:="<"+tag;` + strings.Join(attrs, "") + `out+=">";` + strings.Join(fields, "") + `return out+"</"+tag+">"`
	default:
		return "", false
	}
	return s.helper("xml-v13-value:"+typ, "XMLValue", "func $NAME(v "+typ+",tag string)string{"+body+"}"), true
}
