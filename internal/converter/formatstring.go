package converter

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strconv"
	"strings"
)

// Statically typed literal formatting; no dynamic width, Stringer, reflection,
// wrapping or nonliteral format strings.
func (s *state) formatString(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) (success bool) {
	oldHelpers := map[string]bool{}
	for k := range s.helpers {
		oldHelpers[k] = true
	}
	defer func() {
		if !success {
			for k := range s.helpers {
				if !oldHelpers[k] {
					delete(s.helpers, k)
					delete(s.used, k)
					for key, n := range s.helperNames {
						if n == k {
							delete(s.helperNames, key)
						}
					}
				}
			}
		}
	}()
	if len(c.Args) < 1 || c.Ellipsis.IsValid() {
		return false
	}
	tv := s.info.Types[c.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return false
	}
	format := constant.StringVal(tv.Value)
	if len(format) > 4096 {
		return false
	}
	var params, parts []string
	var literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			parts = append(parts, strconv.Quote(literal.String()))
			literal.Reset()
		}
	}
	index := 0
	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			literal.WriteByte(format[i])
			continue
		}
		i++
		if i == len(format) {
			return false
		}
		verb := format[i]
		if verb == '%' {
			literal.WriteByte('%')
			continue
		}
		left, zero := false, false
		for i < len(format) && (format[i] == '-' || format[i] == '0') {
			if format[i] == '-' {
				left = true
			} else {
				zero = true
			}
			i++
		}
		width := 0
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			width = width*10 + int(format[i]-'0')
			if width > 256 {
				return false
			}
			i++
		}
		if i >= len(format) {
			return false
		}
		verb = format[i]
		if index+1 >= len(c.Args) {
			return false
		}
		t := s.info.TypeOf(c.Args[index+1])
		if t == nil {
			return false
		}
		b, ok := types.Unalias(t).(*types.Basic)
		if !ok {
			return false
		}
		typ := b.Name()
		if b.Info()&types.IsUntyped != 0 {
			b = types.Default(b).(*types.Basic)
			typ = b.Name()
		}
		arg := fmt.Sprintf("a%d", index)
		params = append(params, arg+" "+typ)
		index++
		flush()
		startPart := len(parts)
		switch {
		case (verb == 's' || verb == 'v') && b.Info()&types.IsString != 0:
			parts = append(parts, arg)
		case strings.ContainsRune("dvxXob", rune(verb)) && b.Info()&types.IsInteger != 0 && b.Kind() != types.Uintptr:
			if verb != 'd' && verb != 'v' {
				base := 16
				digits := "0123456789abcdef"
				if verb == 'X' {
					digits = "0123456789ABCDEF"
				}
				if verb == 'o' {
					base = 8
				}
				if verb == 'b' {
					base = 2
				}
				h := s.helper("fmt-base", "FormatBase", `func $NAME(v uint64,base uint64,digits string)string{if v==0{return "0"};var a [64]byte;i:=len(a);for v>0{i--;a[i]=digits[int(v%base)];v/=base};return string(a[i:])}`)
				if b.Info()&types.IsUnsigned != 0 {
					parts = append(parts, h+"(uint64("+arg+"),"+strconv.Itoa(base)+","+strconv.Quote(digits)+")")
				} else {
					hs := s.helper("fmt-signed-base", "FormatSignedBase", `func $NAME(v int64,base uint64,digits string)string{if v<0{return "-"+`+h+`(uint64(-(v+1))+1,base,digits)};return `+h+`(uint64(v),base,digits)}`)
					parts = append(parts, hs+"(int64("+arg+"),"+strconv.Itoa(base)+","+strconv.Quote(digits)+")")
				}
				break
			}
			// Convert via magnitude without overflowing signed minimum values.
			h := s.helper("fmt-unsigned-decimal", "FormatUnsigned", `func $NAME(v uint64) string { if v==0 {return "0"};var a [20]byte;i:=len(a);for v>0{i--;a[i]=byte(v%10)+'0';v/=10};return string(a[i:]) }`)
			if b.Info()&types.IsUnsigned != 0 {
				parts = append(parts, h+"(uint64("+arg+"))")
			} else {
				hs := s.helper("fmt-signed-decimal", "FormatSigned", `func $NAME(v int64) string { if v<0 {return "-"+`+h+`(uint64(-(v+1))+1)};return `+h+`(uint64(v)) }`)
				parts = append(parts, hs+"(int64("+arg+"))")
			}
		case (verb == 't' || verb == 'v') && b.Info()&types.IsBoolean != 0:
			h := s.helper("fmt-bool", "FormatBool", `func $NAME(v bool) string { if v {return "true"};return "false" }`)
			parts = append(parts, h+"("+arg+")")
		default:
			return false
		}
		if width > 0 {
			// Go pads by rune count, not byte length. Numeric zero padding
			// belongs after a negative sign; minus overrides zero.
			pad := s.helper("fmt-pad", "FormatPad", `func $NAME(s string,width int,left,zero,numeric bool)string{n:=len([]rune(s));if n>=width{return s};c:=" ";if zero&&!left{c="0"};p:="";for i:=n;i<width;i++{p+=c};if left{return s+p};if zero&&numeric&&len(s)>0&&s[0]=='-'{return "-"+p+s[1:]};return p+s}`)
			numeric := b.Info()&types.IsInteger != 0
			parts[startPart] = pad + "(" + parts[startPart] + "," + strconv.Itoa(width) + "," + strconv.FormatBool(left) + "," + strconv.FormatBool(zero) + "," + strconv.FormatBool(numeric) + ")"
		}
	}
	if index != len(c.Args)-1 {
		return false
	}
	flush()
	if len(parts) == 0 {
		parts = append(parts, `""`)
	}
	expr := strings.Join(parts, " + ")
	ret := "string"
	if fn.Sel.Name == "Errorf" {
		err := s.helper("fmt-error", "FormattedError", `type $NAME struct { message string }
func (e *$NAME) Error() string {return e.message}`)
		expr = "&" + err + "{message: " + expr + "}"
		ret = "error"
	}
	key := "fmt:" + fn.Sel.Name + ":" + format + ":" + strings.Join(params, ",")
	name := s.helper(key, "Format", "func $NAME("+strings.Join(params, ",")+") "+ret+" {return "+expr+"}")
	// The format expression is a compile-time constant, so omitting it has no
	// side effects. Keep argument expressions and evaluate each exactly once.
	s.replace(fn, name)
	start := s.file.Offset(c.Args[0].Pos())
	end := s.file.Offset(c.Args[0].End())
	if len(c.Args) > 1 {
		end = s.file.Offset(c.Args[1].Pos())
	} else {
		end = s.file.Offset(c.Rparen)
	}
	s.edits = append(s.edits, edit{start, end, ""})
	s.removed[p]++
	s.diag(c, "change", "FMT_LITERAL", "Replaced literal fmt formatting with typed deterministic helper; complex formatting remains unsupported.")
	return true
}
