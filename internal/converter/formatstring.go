package converter

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strconv"
	"strings"
)

// Statically typed literal formatting; selected dynamic width/precision, no Stringer, reflection,
// wrapping or nonliteral format strings.
func (s *state) formatString(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) (success bool) {
	oldImports := map[string]string{}
	for k, v := range s.generatedImports {
		oldImports[k] = v
	}
	oldHelpers := map[string]bool{}
	for k := range s.helpers {
		oldHelpers[k] = true
	}
	defer func() {
		if !success {
			for k, v := range s.generatedImports {
				if oldImports[k] == "" {
					delete(s.used, v)
				}
			}
			s.generatedImports = oldImports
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
	var params, parts, prelude, wrapped []string
	dynamicFormat := false
	var literal strings.Builder
	flush := func() {
		if literal.Len() > 0 {
			parts = append(parts, strings.ReplaceAll(strconv.Quote(literal.String()), "$", "\\x24"))
			literal.Reset()
		}
	}
	index := 0
	consumeInt := func() (string, bool) {
		if index+1 >= len(c.Args) {
			return "", false
		}
		t := s.info.TypeOf(c.Args[index+1])
		if t == nil || !types.Identical(types.Default(t), types.Typ[types.Int]) {
			return "", false
		}
		n := fmt.Sprintf("a%d", index)
		params = append(params, n+" int")
		index++
		return n, true
	}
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
		left, zero, plus := false, false, false
		for i < len(format) && (format[i] == '-' || format[i] == '0' || format[i] == '+') {
			if format[i] == '-' {
				left = true
			} else if format[i] == '+' {
				plus = true
			} else {
				zero = true
			}
			i++
		}
		width := 0
		widthExpr, leftExpr, zeroExpr := "0", strconv.FormatBool(left), strconv.FormatBool(zero)
		var badPrefixes []string
		dynamicWidth := false
		if i < len(format) && format[i] == '*' {
			v, ok := consumeInt()
			if !ok {
				return false
			}
			dynamicFormat = true
			dynamicWidth = true
			i++
			w, l, bad := "width"+v, "left"+v, "badWidth"+v
			prelude = append(prelude, w+":="+v+";"+l+":="+leftExpr+";"+bad+":=\"\";if "+w+">1000000||"+w+" < -1000000{"+bad+"=\"%!(BADWIDTH)\";"+w+"=0};if "+w+"<0{"+w+"=-"+w+";"+l+"=true}")
			widthExpr, leftExpr = w, l
			badPrefixes = append(badPrefixes, bad)
		}
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			width = width*10 + int(format[i]-'0')
			if width > 256 {
				return false
			}
			i++
		}
		if !dynamicWidth {
			widthExpr = strconv.Itoa(width)
		}
		if i >= len(format) {
			return false
		}
		precision := -1
		precisionExpr := "-1"
		dynamicPrecision := false
		if format[i] == '.' {
			i++
			precision = 0
			if i < len(format) && format[i] == '*' {
				v, ok := consumeInt()
				if !ok {
					return false
				}
				dynamicFormat = true
				dynamicPrecision = true
				i++
				p, bad := "precision"+v, "badPrec"+v
				prelude = append(prelude, p+":="+v+";"+bad+":=\"\";if "+p+"<0||"+p+">1000000{"+bad+"=\"%!(BADPREC)\";"+p+"=-1}")
				precisionExpr = p
				badPrefixes = append(badPrefixes, bad)
			}
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				precision = precision*10 + int(format[i]-'0')
				if precision > 256 {
					return false
				}
				i++
			}
			if i == len(format) {
				return false
			}
		}
		if !dynamicPrecision {
			precisionExpr = strconv.Itoa(precision)
		}
		verb = format[i]
		if plus && verb != 'v' {
			return false
		}
		if index+1 >= len(c.Args) {
			return false
		}
		t := s.info.TypeOf(c.Args[index+1])
		if t == nil {
			return false
		}
		if verb == 'w' && fn.Sel.Name == "Errorf" && !left && !zero && !plus && width == 0 && !dynamicWidth && precision < 0 && !dynamicPrecision {
			errType := types.Universe.Lookup("error").Type()
			if !types.AssignableTo(t, errType) || types.NewMethodSet(t).Lookup(nil, "Format") != nil {
				return false
			}
			arg := fmt.Sprintf("a%d", index)
			typ := "error"
			kn := "false"
			if _, ok := t.Underlying().(*types.Pointer); ok {
				var yes bool
				typ, yes = s.typeText(t)
				if !yes {
					return false
				}
				kn = arg + "==nil"
			} else {
				kn = s.knownErrorNil(arg)
			}
			h := s.helper("format-error-v10", "FormatError", `func $NAME(e error, knownNil bool)(m string){if e==nil{return "%!w(<nil>)"};defer func(){if p:=recover();p!=nil{if knownNil{m="<nil>";return};switch v:=p.(type){case string:m="%!w(PANIC=Error method: "+v+")";case error:m="%!w(PANIC=Error method: "+v.Error()+")";default:m="%!w(PANIC=Error method)"}}}();return e.Error()}`)
			params = append(params, arg+" "+typ)
			wrapped = append(wrapped, arg)
			index++
			flush()
			parts = append(parts, h+"("+arg+","+kn+")")
			continue
		}
		b, ok := types.Unalias(t).Underlying().(*types.Basic)
		if verb == 'v' && width == 0 && !dynamicWidth && precision < 0 && !dynamicPrecision && !left && !zero && (!ok || plus || !plainFmt(t) || t == types.Typ[types.UntypedNil]) {
			arg := fmt.Sprintf("a%d", index)
			typ := "interface{}"
			expr := `"<nil>"`
			if t != types.Typ[types.UntypedNil] {
				var yes bool
				typ, yes = s.typeText(types.Default(t))
				if !yes {
					return false
				}
				h, yes := s.fmtValueMode(t, 0, plus)
				if !yes {
					return false
				}
				expr = h + "(" + arg + ")"
			}
			params = append(params, arg+" "+typ)
			index++
			flush()
			parts = append(parts, badPrefixes...)
			parts = append(parts, expr)
			continue
		}
		if !ok {
			return false
		}

		typ := b.Name()
		named := false
		if n, ok := types.Unalias(t).(*types.Named); ok {
			// Formatting methods override primitive formatting; never strip them.
			for _, mt := range []types.Type{n, types.NewPointer(n)} {
				ms := types.NewMethodSet(mt)
				for j := 0; j < ms.Len(); j++ {
					switch ms.At(j).Obj().Name() {
					case "String", "Error", "Format", "GoString":
						return false
					}
				}
			}
			var ok bool
			typ, ok = s.typeText(t)
			if !ok {
				return false
			}
			named = true
		}
		if b.Info()&types.IsUntyped != 0 {
			b = types.Default(b).(*types.Basic)
			typ = b.Name()
		}
		arg := fmt.Sprintf("a%d", index)
		params = append(params, arg+" "+typ)
		if named {
			arg = b.Name() + "(" + arg + ")"
		}
		index++
		flush()
		parts = append(parts, badPrefixes...)
		startPart := len(parts)
		floating := b.Info()&types.IsFloat != 0
		intPrecision := b.Info()&types.IsInteger != 0 && strings.ContainsRune("dvxXob", rune(verb))
		if (precision >= 0 || dynamicPrecision) && !floating && !intPrecision && !(b.Info()&types.IsString != 0 && (verb == 's' || verb == 'q' || verb == 'v')) {
			return false
		}
		switch {
		case (verb == 's' || verb == 'v' || verb == 'q') && b.Info()&types.IsString != 0:
			expr := arg
			if precision >= 0 || dynamicPrecision {
				h := s.helper("fmt-truncate", "FormatTruncate", `func $NAME(s string,n int)string{for i:=range s{if n==0{return s[:i]};n--};return s}`)
				expr = h + "(" + expr + "," + precisionExpr + ")"
			}
			if verb == 'q' {
				alias, ok := s.formatStrconv()
				if !ok {
					return false
				}
				expr = alias + ".Quote(" + expr + ")"
			}
			parts = append(parts, expr)
		case strings.ContainsRune("fFeEgGv", rune(verb)) && floating:
			alias, ok := s.formatStrconv()
			if !ok {
				return false
			}
			bits := 64
			if b.Kind() == types.Float32 {
				bits = 32
			}
			prec := precision
			fmtVerb := verb
			if verb == 'v' {
				fmtVerb = 'g'
			}
			if verb == 'F' {
				fmtVerb = 'f'
			}
			if prec < 0 && strings.ContainsRune("fFeE", rune(verb)) {
				prec = 6
			}
			if prec == 0 && (verb == 'g' || verb == 'G') {
				prec = 1
			}
			fp := strconv.Itoa(prec)
			if dynamicPrecision {
				v := "floatPrec" + fmt.Sprint(index)
				stmt := v + ":=" + precisionExpr
				if strings.ContainsRune("fFeE", rune(verb)) {
					stmt += ";if " + v + "<0{" + v + "=6}"
				}
				if fmtVerb == 'g' || fmtVerb == 'G' {
					stmt += ";if " + v + "==0{" + v + "=1}"
				}
				prelude = append(prelude, stmt)
				fp = v
			}
			parts = append(parts, alias+".FormatFloat(float64("+arg+"),"+strconv.QuoteRune(rune(fmtVerb))+","+fp+","+strconv.Itoa(bits)+")")
		case verb == 'c' && b.Info()&types.IsInteger != 0 && b.Kind() != types.Uintptr:
			h := s.helper("fmt-char", "FormatChar", `func $NAME(v uint64)string{if v>0x10ffff{return "\ufffd"};return string(rune(v))}`)
			parts = append(parts, h+"(uint64("+arg+"))")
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
		if intPrecision && (precision >= 0 || dynamicPrecision) {
			h := s.helper("fmt-int-precision-v11", "FormatIntPrecision", `func $NAME(s string,n int)string{if n<0{return s};if n==0&&s=="0"{return ""};sign:="";if len(s)>0&&s[0]=='-'{sign="-";s=s[1:]};if n<=len(s){return sign+s};pad:=make([]byte,n-len(s));for i:=range pad{pad[i]='0'};return sign+string(pad)+s}`)
			parts[startPart] = h + "(" + parts[startPart] + "," + precisionExpr + ")"
			if dynamicPrecision {
				zeroExpr = "(" + zeroExpr + "&&" + precisionExpr + "<0)"
			} else {
				zeroExpr = "false"
			}
		}
		if width > 0 || dynamicWidth {
			// Go pads by rune count, not byte length. Numeric zero padding
			// belongs after a negative sign; minus overrides zero.
			pad := s.helper("fmt-pad", "FormatPad", `func $NAME(s string,width int,left,zero,numeric,floating bool)string{n:=len([]rune(s));if n>=width{return s};c:=" ";if zero&&!left&&(!floating||(s!="NaN"&&s!="+Inf"&&s!="-Inf")){c="0"};buf:=make([]byte,width-n);for i:=range buf{buf[i]=c[0]};p:=string(buf);if left{return s+p};if c=="0"&&numeric&&len(s)>0&&(s[0]=='-'||s[0]=='+'){return s[:1]+p+s[1:]};return p+s}`)
			numeric := (b.Info()&types.IsInteger != 0 && verb != 'c') || floating
			parts[startPart] = pad + "(" + parts[startPart] + "," + widthExpr + "," + leftExpr + "," + zeroExpr + "," + strconv.FormatBool(numeric) + "," + strconv.FormatBool(floating) + ")"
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
		switch len(wrapped) {
		case 0:
			err := s.helper("fmt-error", "FormattedError", `type $NAME struct { message string }
func (e *$NAME) Error() string {return e.message}`)
			expr = "&" + err + "{message: " + expr + "}"
		case 1:
			err := s.helper("wrapped-error-v09", "WrappedError", `type $NAME struct{message string; cause error};func(e *$NAME)Error()string{return e.message};func(e *$NAME)Unwrap()error{return e.cause}`)
			expr = "&" + err + "{message:" + expr + ",cause:" + wrapped[0] + "}"
		default:
			err := s.helper("multi-wrap-v10", "MultiWrappedError", `type $NAME struct{message string;causes []error};func(e *$NAME)Error()string{return e.message};func(e *$NAME)Unwrap()[]error{return e.causes}`)
			prelude = append(prelude, "message:="+expr+";var causes []error;for _,e:=range []error{"+strings.Join(wrapped, ",")+"}{if e!=nil{causes=append(causes,e)}}")
			expr = "&" + err + "{message:message,causes:causes}"
		}
		if len(wrapped) > 0 {
			s.diag(c, "warning", "FMT_WRAP_ABI", "Mixed literal formatting preserves the error chain; dynamic custom Formatter and external typed-nil behavior require review.")
		}
		ret = "error"
	}
	key := "fmt:" + fn.Sel.Name + ":" + format + ":" + strings.Join(params, ",")
	prefix := ""
	if len(prelude) > 0 {
		prefix = strings.Join(prelude, ";") + ";"
	}
	body := "return " + expr
	if fn.Sel.Name == "Printf" {
		ret = ""
		body = "print(" + expr + ")"
		s.diag(c, "warning", "PRINT_VM_OUTPUT", "Print output goes to VM output, not OS stdout; return values are not emulated.")
	}
	name := s.helper(key, "Format", "func $NAME("+strings.Join(params, ",")+") "+ret+" {"+prefix+body+"}")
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
	if dynamicFormat {
		s.diag(c, "warning", "FMT_DYNAMIC_WIDTH_COST", "Dynamic format width/precision can allocate large strings; verify Gno gas budget.")
	}
	s.diag(c, "change", "FMT_LITERAL", "Replaced literal fmt formatting with typed deterministic helper; complex formatting remains unsupported.")
	return true
}

// Import strconv only when a successfully generated helper needs it.
func (s *state) formatStrconv() (string, bool) { return s.helperImport("strconv", "Strconv") }
func (s *state) helperImport(ip, base string) (string, bool) {
	for _, obj := range s.info.Implicits {
		if p, ok := obj.(*types.PkgName); ok && p.Imported().Path() == ip && p.Pos() >= s.file.Pos(0) && p.Pos() <= s.file.Pos(s.file.Size()) {
			return p.Name(), true
		}
	}
	for id, obj := range s.info.Defs {
		if p, ok := obj.(*types.PkgName); ok && p.Imported().Path() == ip && id.Pos() >= s.file.Pos(0) && id.Pos() <= s.file.Pos(s.file.Size()) {
			if id.Name == "." || id.Name == "_" {
				return "", false
			}
			return id.Name, true
		}
	}
	if s.generatedImports == nil {
		s.generatedImports = map[string]string{}
	}
	if a := s.generatedImports[ip]; a != "" {
		return a, true
	}
	a := s.name(base)
	s.generatedImports[ip] = a
	return a, true
}
