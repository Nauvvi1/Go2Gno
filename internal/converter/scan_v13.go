package converter

import (
	"go/ast"
	"go/types"
	"strconv"
	"strings"
)

// A narrow statically typed Sscanf implementation: whitespace-separated %d
// and %s tokens, no newline formats, widths, or arbitrary format strings.
func (s *state) scanV13(c *ast.CallExpr, fn *ast.SelectorExpr, pn *types.PkgName) (success bool) {
	if fn.Sel.Name != "Sscanf" || len(c.Args) < 3 || c.Ellipsis.IsValid() {
		return false
	}
	format, ok := s.formatConstant(c.Args[1])
	if !ok {
		return false
	}
	verbs := strings.Split(format, " ")
	if len(verbs) != len(c.Args)-2 {
		return false
	}
	for _, v := range verbs {
		if v != "%d" && v != "%s" {
			return false
		}
	}
	rollback := s.fmtSnapshot()
	defer func() {
		if !success {
			rollback()
		}
	}()
	sc, ok := s.helperImport("strconv", "ScanStrconv")
	if !ok {
		return false
	}
	un, ok := s.helperImport("unicode", "ScanUnicode")
	if !ok {
		return false
	}
	io, ok := s.helperImport("io", "ScanIO")
	if !ok {
		return false
	}
	er, ok := s.helperImport("errors", "ScanErrors")
	if !ok {
		return false
	}
	params := []string{"input string", "format string"}
	body := `r:=[]rune(input);pos:=0;count:=0;skip:=func()bool{start:=pos;for pos<len(r)&&` + un + `.IsSpace(r[pos]){if r[pos]=='\n'{return false};pos++};return pos>start};_ = skip;`
	for i, v := range verbs {
		t, ok := s.info.TypeOf(c.Args[i+2]).Underlying().(*types.Pointer)
		if !ok {
			return false
		}
		b, ok := t.Elem().Underlying().(*types.Basic)
		if !ok {
			return false
		}
		typ, ok := s.typeText(t.Elem())
		if !ok {
			return false
		}
		a := "a" + strconv.Itoa(i)
		params = append(params, a+" *"+typ)
		body += `{old:=pos;spaced:=skip();if pos<len(r)&&r[pos]=='\n'{return count,` + er + `.New("unexpected newline")};if pos>=len(r){return count,` + io + `.EOF};`
		if i > 0 {
			body += `if !spaced||pos==old{return count,` + er + `.New("expected space")};`
		} else {
			body += `_ = old;_ = spaced;`
		}
		body += `start:=pos;`
		if v == "%s" {
			if b.Info()&types.IsString == 0 {
				return false
			}
			body += `for pos<len(r)&&!` + un + `.IsSpace(r[pos]){pos++};*` + a + `=(` + typ + `)(string(r[start:pos]));`
		}
		if v == "%d" {
			if b.Info()&types.IsInteger == 0 || b.Kind() == types.Uintptr {
				return false
			}
			fun := "ParseInt"
			signed := b.Info()&types.IsUnsigned == 0
			if !signed {
				fun = "ParseUint"
			}
			bits := 0
			switch b.Kind() {
			case types.Int8, types.Uint8:
				bits = 8
			case types.Int16, types.Uint16:
				bits = 16
			case types.Int32, types.Uint32:
				bits = 32
			case types.Int64, types.Uint64:
				bits = 64
			}
			if signed {
				body += `if r[pos]=='+'||r[pos]=='-'{pos++};`
			}
			body += `digits:=pos;for pos<len(r)&&r[pos]>='0'&&r[pos]<='9'{pos++};if pos==digits{return count,` + er + `.New("expected integer")};value,e:=` + sc + `.` + fun + `(string(r[start:pos]),10,` + strconv.Itoa(bits) + `);if e!=nil{return count,e};*` + a + `=(` + typ + `)(value);`
		}
		body += `count++};`
	}
	// strconv may otherwise be unused for a string-only format.
	body += `_ = ` + sc + `.FormatInt(0,10);return count,nil`
	h := s.helper("scan-v13:"+format+":"+strings.Join(params, ","), "Scan", "func $NAME("+strings.Join(params, ",")+")(int,error){"+body+"}")
	s.replace(fn, h)
	s.removed[pn]++
	s.diag(c, "change", "FMT_SCAN", "Specialized whitespace-delimited %d/%s scanning; concrete error messages can differ.")
	return true
}
