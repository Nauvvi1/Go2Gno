package converter

import (
	"go/ast"
	"go/types"
)

// Adapt the modern text API without replacing the identities of Reader,
// Buffer, Builder, etc. Functions can also be used as first-class values.
func (s *state) textCompat(v *ast.SelectorExpr, p *types.PkgName) bool {
	pkg := p.Imported().Path()
	if pkg != "strings" && pkg != "bytes" {
		return false
	}
	typ := "string"
	empty := `""`
	eq := `s[:len(sep)]==sep`
	suffix := `s[len(s)-len(sep):]==sep`
	if pkg == "bytes" {
		typ = "[]byte"
		empty = "nil"
		eq = `string(s[:len(sep)])==string(sep)`
		suffix = `string(s[len(s)-len(sep):])==string(sep)`
	}
	var body string
	usesImport := false
	switch v.Sel.Name {
	case "Cut":
		body = "func $NAME(s,sep " + typ + ")(" + typ + "," + typ + ",bool){i:=" + p.Name() + ".Index(s,sep);if i<0{return s," + empty + ",false};return s[:i],s[i+len(sep):],true}"
		usesImport = true
	case "CutPrefix":
		body = "func $NAME(s,sep " + typ + ")(" + typ + ",bool){if len(s)>=len(sep)&&" + eq + "{return s[len(sep):],true};return s,false}"
	case "CutSuffix":
		body = "func $NAME(s,sep " + typ + ")(" + typ + ",bool){if len(s)>=len(sep)&&" + suffix + "{return s[:len(s)-len(sep)],true};return s,false}"
	case "Clone":
		if pkg == "bytes" {
			body = `func $NAME(s []byte)[]byte{if s==nil{return nil};return append([]byte{},s...)}`
		} else {
			body = `func $NAME(s string)string{return s}`
		}
	case "ContainsFunc":
		body = "func $NAME(s " + typ + ",f func(rune)bool)bool{return " + p.Name() + ".IndexFunc(s,f)>=0}"
		usesImport = true
	default:
		return false
	}
	name := s.helper("text-v11:"+pkg+":"+p.Name()+":"+v.Sel.Name, "Text"+v.Sel.Name, body)
	s.replace(v, name)
	if !usesImport {
		s.removed[p]++
	}
	s.diag(v, "change", "TEXT_API_PORT", "Adapted "+pkg+"."+v.Sel.Name+" to baseline operations.")
	return true
}
