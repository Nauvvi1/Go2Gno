package converter

import (
	"fmt"
	"go/ast"
	"go/types"
	"reflect"
	"strconv"
	"strings"
	"unicode"
)

// A reflection-free codec for statically known shapes. Reject custom
// marshalers, embedded fields, interface values and ambiguous fields.
// Concrete encoding/json error types are not preserved; callers receive error.
type jsonShape struct {
	typ, kind string
	elem, key *jsonShape
	fields    []jsonField
	bits      int
	bytes     bool
}
type jsonField struct {
	name, tag string
	shape     *jsonShape
	omit      bool
	quoted    bool
}

func (s *state) jsonShape(t types.Type, stack map[types.Type]*jsonShape, budget *int) *jsonShape {
	if t == nil || *budget <= 0 {
		return nil
	}
	*budget--
	t = types.Unalias(t)
	if named, ok := t.(*types.Named); ok && named.Obj().Pkg() != nil && (jsonNamedKind(named) != "" || named.Obj().Pkg().Path() == bigModule) {
		if typ, ok := s.jsonNamedType(named); ok {
			kind := "number"
			if jsonNamedKind(named) == "RawMessage" {
				kind = "customMarshal"
			}
			return &jsonShape{typ: typ, kind: kind}
		}
		return nil
	}
	if prev := stack[t]; prev != nil {
		return prev
	}
	for _, x := range []types.Type{t, types.NewPointer(t)} {
		ms := types.NewMethodSet(x)
		for i := 0; i < ms.Len(); i++ {
			switch ms.At(i).Obj().Name() {
			case "MarshalJSON":
				// Executable-scope values can call their explicit MarshalJSON.
				// Never guess behavior of pointer-only or text marshalers.
				if s.executable && types.NewMethodSet(t).Lookup(nil, "MarshalJSON") != nil {
					sel := types.NewMethodSet(t).Lookup(nil, "MarshalJSON")
					if sig, ok := sel.Obj().Type().(*types.Signature); ok && sig.Params().Len() == 0 && sig.Results().Len() == 2 && types.Identical(sig.Results().At(0).Type(), types.NewSlice(types.Typ[types.Byte])) && types.Identical(sig.Results().At(1).Type(), types.Universe.Lookup("error").Type()) {
						if txt, ok := s.typeText(t); ok {
							return &jsonShape{typ: txt, kind: "customMarshal"}
						}
					}
				}
				return nil
			case "UnmarshalJSON", "MarshalText", "UnmarshalText":
				return nil
			}
		}
	}
	txt, ok := s.typeText(t)
	if !ok {
		return nil
	}
	n := &jsonShape{typ: txt}
	stack[t] = n
	defer delete(stack, t)
	switch x := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case x.Info()&types.IsBoolean != 0:
			n.kind = "bool"
		case x.Info()&types.IsString != 0:
			n.kind = "string"
		case x.Info()&types.IsInteger != 0:
			n.kind = "int"
			if x.Info()&types.IsUnsigned != 0 {
				n.kind = "uint"
			}
			switch x.Kind() {
			case types.Int8, types.Uint8:
				n.bits = 8
			case types.Int16, types.Uint16:
				n.bits = 16
			case types.Int32, types.Uint32:
				n.bits = 32
			case types.Int64, types.Uint64:
				n.bits = 64
			case types.Int, types.Uint:
				n.bits = 0
			default:
				return nil
			}
		case x.Info()&types.IsFloat != 0:
			n.kind = "float"
			n.bits = 64
			if x.Kind() == types.Float32 {
				n.bits = 32
			}
		default:
			return nil
		}
	case *types.Interface:
		if x.NumMethods() != 0 || !x.IsMethodSet() {
			return nil
		}
		n.kind = "dynamic"
	case *types.Pointer:
		n.kind = "ptr"
		n.elem = s.jsonShape(x.Elem(), stack, budget)
	case *types.Slice:
		n.kind = "slice"
		n.elem = s.jsonShape(x.Elem(), stack, budget)
		b, ok := x.Elem().Underlying().(*types.Basic)
		n.bytes = ok && b.Kind() == types.Uint8
	case *types.Array:
		n.kind = "array"
		n.elem = s.jsonShape(x.Elem(), stack, budget)
	case *types.Map:
		n.kind = "map"
		n.elem = s.jsonShape(x.Elem(), stack, budget)
		n.key = s.jsonShape(x.Key(), stack, budget)
		if n.key == nil || (n.key.kind != "string" && n.key.kind != "int" && n.key.kind != "uint") {
			return nil
		}
	case *types.Struct:
		n.kind = "struct"
		seen := map[string]bool{}
		for i := 0; i < x.NumFields(); i++ {
			f := x.Field(i)
			if f.Embedded() {
				if !s.executable || !f.Exported() {
					return nil
				}
				tag := reflect.StructTag(x.Tag(i)).Get("json")
				if tag == "-" {
					continue
				}
				if tag == "" {
					if _, ok := f.Type().Underlying().(*types.Struct); !ok {
						return nil
					}
					sub := s.jsonShape(f.Type(), stack, budget)
					if sub == nil || sub.kind != "struct" {
						return nil
					}
					for _, field := range sub.fields {
						if seen[field.tag] {
							return nil
						}
						seen[field.tag] = true
						field.name = f.Name() + "." + field.name
						n.fields = append(n.fields, field)
					}
					continue
				}
			}
			if !f.Exported() {
				continue
			}
			tag := reflect.StructTag(x.Tag(i)).Get("json")
			if tag == "-" {
				continue
			}
			parts := strings.Split(tag, ",")
			name := parts[0]
			if name == "" {
				name = f.Name()
			}
			for _, r := range name {
				if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r) {
					return nil
				}
			}
			if seen[name] {
				return nil
			}
			seen[name] = true
			omit, quoted := false, false
			for _, p := range parts[1:] {
				if p == "omitzero" {
					return nil
				}
				if p == "string" {
					quoted = true
				}
				if p == "omitempty" {
					omit = true
				}
			}
			field := s.jsonShape(f.Type(), stack, budget)
			if field == nil {
				return nil
			}
			if quoted {
				q := field
				if q.kind == "ptr" {
					q = q.elem
				}
				switch q.kind {
				case "bool", "int", "uint", "float", "string":
				default:
					return nil
				}
			}
			n.fields = append(n.fields, jsonField{f.Name(), name, field, omit, quoted})
		}
	default:
		return nil
	}
	if (n.kind == "ptr" || n.kind == "slice" || n.kind == "array" || n.kind == "map") && n.elem == nil {
		return nil
	}
	return n
}

// One runtime per source file, with names reserved against all package symbols.
func (s *state) jsonRuntime() (string, bool) {
	if p := s.helperNames["json-wire-v09"]; p != "" {
		return p, true
	}
	// Preflight so rejecting a dot/blank import cannot leave stray generated imports.
	for id, obj := range s.info.Defs {
		if pn, ok := obj.(*types.PkgName); ok && id.Pos() >= s.file.Pos(0) && id.Pos() <= s.file.Pos(s.file.Size()) && (id.Name == "." || id.Name == "_") {
			switch pn.Imported().Path() {
			case "strconv", "errors", "strings", "encoding/base64":
				return "", false
			}
		}
	}
	sc, ok := s.helperImport("strconv", "JSONStrconv")
	if !ok {
		return "", false
	}
	er, ok := s.helperImport("errors", "JSONErrors")
	if !ok {
		return "", false
	}
	st, ok := s.helperImport("strings", "JSONStrings")
	if !ok {
		return "", false
	}
	ba, ok := s.helperImport("encoding/base64", "JSONBase64")
	if !ok {
		return "", false
	}
	suffixes := []string{"Node", "Field", "Parser", "Bad", "Quote", "Float", "Parse", "Fold", "Base64", "Unbase64", "Int", "Uint", "ParseInt", "ParseUint", "ParseFloat"}
	var p string
	for {
		p = s.name("JSONWire")
		safe := true
		for _, a := range suffixes {
			if s.used[p+a] {
				safe = false
			}
		}
		if safe {
			break
		}
	}
	for _, a := range suffixes {
		s.used[p+a] = true
	}
	s.helperNames["json-wire-v09"] = p
	s.helpers[p] = strings.NewReplacer("$P", p, "$SC", sc, "$ER", er, "$ST", st, "$BA", ba).Replace(jsonProfileWire(jsonWireV09, jsonLiteralReplacement))
	return p, true
}

func jsonTagLiteral(tag string) string { return strings.ReplaceAll(strconv.Quote(tag), "$", "\\x24") }
func jsonEmpty(n *jsonShape, v string) string {
	switch n.kind {
	case "bool":
		return "!" + v
	case "int", "uint", "float":
		return v + "==0"
	case "ptr", "dynamic":
		return v + "==nil"
	case "string", "slice", "map", "array":
		return "len(" + v + ")==0"
	}
	return "false"
}
func (s *state) jsonEncoder(n *jsonShape, p string) string {
	key := "json-enc:" + n.typ
	if existing := s.helperNames[key]; existing != "" {
		return existing
	}
	name := s.name("JSONEncode")
	s.helperNames[key] = name
	var b strings.Builder
	if n.kind != "string" && n.kind != "int" && n.kind != "uint" && n.kind != "float" && n.kind != "bool" {
		b.WriteString("if depth>512{" + "return nil," + p + "Bad()};")
	}
	child := ""
	if n.elem != nil {
		child = s.jsonEncoder(n.elem, p)
	}
	switch n.kind {
	case "number":
		fmt.Fprintf(&b, "raw:=string(v);if raw==\"\"{raw=\"0\"};j,e:=%sParse([]byte(raw));if e!=nil||j.kind!='#'||j.text!=raw{return nil,%sBad()};return []byte(raw),nil", p, p)
	case "customMarshal":
		h := s.jsonCompactCustom(p)
		if strings.HasPrefix(n.typ, "*") {
			b.WriteString(`if v==nil{return []byte("null"),nil};`)
		}
		fmt.Fprintf(&b, "raw,e:=v.MarshalJSON();if e!=nil{return nil,e};return %s(raw)", h)
	case "bool":
		b.WriteString(`if v{return []byte("true"),nil};return []byte("false"),nil`)
	case "string":
		fmt.Fprintf(&b, "return %sQuote(string(v)),nil", p)
	case "int":
		fmt.Fprintf(&b, "return %sInt(int64(v)),nil", p)
	case "uint":
		fmt.Fprintf(&b, "return %sUint(uint64(v)),nil", p)
	case "float":
		fmt.Fprintf(&b, "return %sFloat(float64(v),%d)", p, n.bits)
	case "dynamic":
		h := s.jsonDynamicEncoder(p)
		fmt.Fprintf(&b, "return %s(v,depth)", h)
	case "ptr":
		fmt.Fprintf(&b, "if v==nil{return []byte(\"null\"),nil};return %s(*v,depth+1)", child)
	case "slice", "array":
		if n.kind == "slice" {
			b.WriteString(`if v==nil{return []byte("null"),nil};`)
		}
		if n.bytes {
			fmt.Fprintf(&b, "raw:=make([]byte,len(v));for i,x:=range v{raw[i]=byte(x)};return %sQuote(%sBase64(raw)),nil", p, p)
			break
		}
		fmt.Fprintf(&b, "out:=[]byte{'['};for i,x:=range v{if i>0{out=append(out,',')};part,e:=%s(x,depth+1);if e!=nil{return nil,e};out=append(out,part...)};return append(out,']'),nil", child)
	case "map":
		keyText := "string(k)"
		if n.key.kind == "int" {
			keyText = "string(" + p + "Int(int64(k)))"
		}
		if n.key.kind == "uint" {
			keyText = "string(" + p + "Uint(uint64(k)))"
		}
		fmt.Fprintf(&b, "if v==nil{return []byte(\"null\"),nil};type entry struct{k %s;text string};keys:=make([]entry,0,len(v));for k:=range v{keys=append(keys,entry{k,%s})};for i:=1;i<len(keys);i++{for j:=i;j>0&&keys[j].text<keys[j-1].text;j--{keys[j],keys[j-1]=keys[j-1],keys[j]}};out:=[]byte{'{'};for i,k:=range keys{if i>0{out=append(out,',')};out=append(out,%sQuote(k.text)...);out=append(out,':');part,e:=%s(v[k.k],depth+1);if e!=nil{return nil,e};out=append(out,part...)};return append(out,'}'),nil", n.key.typ, keyText, p, child)
	case "struct":
		b.WriteString("out:=[]byte{'{'};")
		for _, f := range n.fields {
			fn := s.jsonEncoder(f.shape, p)
			if f.omit {
				fmt.Fprintf(&b, "if !(%s){", jsonEmpty(f.shape, "v."+f.name))
			} else {
				b.WriteString("{")
			}
			fmt.Fprintf(&b, "if len(out)>1{out=append(out,',')};out=append(out,%sQuote(%s)...);out=append(out,':');part,e:=%s(v.%s,depth+1);if e!=nil{return nil,e};", p, jsonTagLiteral(f.tag), fn, f.name)
			if f.quoted {
				fmt.Fprintf(&b, "if string(part)!=\"null\"{part=%sQuote(string(part))};", p)
			}
			b.WriteString("out=append(out,part...)};")
		}
		b.WriteString("return append(out,'}'),nil")
	}
	s.helpers[name] = "func " + name + "(v " + n.typ + ",depth int)([]byte,error){" + b.String() + "}"
	return name
}
func (s *state) jsonDecoder(n *jsonShape, p string) string {
	key := "json-dec:" + n.typ
	if existing := s.helperNames[key]; existing != "" {
		return existing
	}
	name := s.name("JSONDecode")
	s.helperNames[key] = name
	var b strings.Builder
	if n.kind != "string" && n.kind != "int" && n.kind != "uint" && n.kind != "float" && n.kind != "bool" {
		b.WriteString("if depth>512{" + "return " + p + "Bad()};")
	}
	child := ""
	if n.elem != nil {
		child = s.jsonDecoder(n.elem, p)
	}
	switch n.kind {
	case "bool":
		fmt.Fprintf(&b, "if j.kind=='n'{return nil};if j.kind!='t'&&j.kind!='f'{return %sBad()};*dst=(%s)(j.kind=='t');return nil", p, n.typ)
	case "string":
		fmt.Fprintf(&b, "if j.kind=='n'{return nil};if j.kind!='s'{return %sBad()};*dst=(%s)(j.text);return nil", p, n.typ)
	case "int", "uint", "float":
		method := map[string]string{"int": "ParseInt", "uint": "ParseUint", "float": "ParseFloat"}[n.kind]
		fmt.Fprintf(&b, "if j.kind=='n'{return nil};if j.kind!='#'{return %sBad()};v,e:=%s%s(j.text,%d);if e!=nil{return e};*dst=(%s)(v);return nil", p, p, method, n.bits, n.typ)
	case "number":
		fmt.Fprintf(&b, "if j.kind=='n'{return nil};if j.kind!='#'&&j.kind!='s'{return %sBad()};raw:=j.text;v,e:=%sParse([]byte(raw));if e!=nil||v.kind!='#'||v.text!=raw{return %sBad()};*dst=(%s)(raw);return nil", p, p, p, n.typ)
	case "dynamic":
		h := s.jsonDynamicDecoder(p)
		b.WriteString(s.jsonDynamicExisting(n, p, h))
	case "ptr":
		fmt.Fprintf(&b, "if j.kind=='n'{*dst=nil;return nil};if *dst==nil{*dst=(%s)(new(%s))};return %s(j,(*%s)(*dst),depth+1)", n.typ, n.elem.typ, child, n.elem.typ)
	case "slice", "array":
		if n.kind == "slice" {
			b.WriteString("if j.kind=='n'{*dst=nil;return nil};")
			if n.bytes {
				fmt.Fprintf(&b, "if j.kind=='s'{v,e:=%sUnbase64(j.text);if e==nil{out:=make(%s,len(v));for i,x:=range v{out[i]=(%s)(x)};*dst=out};return e};", p, n.typ, n.elem.typ)
			}
		} else {
			b.WriteString("if j.kind=='n'{return nil};")
		}
		fmt.Fprintf(&b, "if j.kind!='a'{return %sBad()};var first error;", p)
		if n.kind == "slice" {
			fmt.Fprintf(&b, "if len(j.arr)==0{*dst=make(%s,0);return nil};", n.typ)
		}
		if n.kind == "slice" {
			// Decode incrementally, as Go does: existing aliases see writes before growth.
			fmt.Fprintf(&b, "for i,v:=range j.arr{if i>=len(*dst){if i<cap(*dst){*dst=(*dst)[:i+1]}else{var zero %s;*dst=append(*dst,zero)}};if e:=%s(v,&(*dst)[i],depth+1);e!=nil&&first==nil{first=e}};*dst=(*dst)[:len(j.arr)];", n.elem.typ, child)
		} else {
			fmt.Fprintf(&b, "for i,v:=range j.arr{if i>=len(*dst){break};if e:=%s(v,&(*dst)[i],depth+1);e!=nil&&first==nil{first=e}};", child)
		}
		if n.kind == "array" {
			fmt.Fprintf(&b, "for i:=len(j.arr);i<len(*dst);i++{var zero %s;(*dst)[i]=zero};", n.elem.typ)
		}
		b.WriteString("return first")
	case "map":
		key := "(" + n.key.typ + ")(f.key)"
		pre := ""
		if n.key.kind != "string" {
			method := "ParseInt"
			if n.key.kind == "uint" {
				method = "ParseUint"
			}
			pre = fmt.Sprintf("k,err:=%s%s(f.key,%d);if err!=nil{if first==nil{first=err};continue};", p, method, n.key.bits)
			key = "(" + n.key.typ + ")(k)"
		}
		fmt.Fprintf(&b, "if j.kind=='n'{*dst=nil;return nil};if j.kind!='o'{return %sBad()};if *dst==nil{*dst=make(%s)};var first error;for _,f:=range j.fields{%svar v %s;if e:=%s(f.value,&v,depth+1);e!=nil&&first==nil{first=e};(*dst)[%s]=v};return first", p, n.typ, pre, n.elem.typ, child, key)
	case "struct":
		fmt.Fprintf(&b, "if j.kind=='n'{return nil};if j.kind!='o'{return %sBad()};var first error;for _,f:=range j.fields{var e error;switch f.key{", p)
		for _, f := range n.fields {
			fn := s.jsonFieldDecoder(f, p)
			fmt.Fprintf(&b, "case %s:e=%s(f.value,&dst.%s,depth+1);", jsonTagLiteral(f.tag), fn, f.name)
		}
		b.WriteString("default:")
		if len(n.fields) > 0 {
			for i, f := range n.fields {
				fn := s.jsonFieldDecoder(f, p)
				if i > 0 {
					b.WriteString("else ")
				}
				fmt.Fprintf(&b, "if %sFold(f.key,%s){e=%s(f.value,&dst.%s,depth+1)}", p, jsonTagLiteral(f.tag), fn, f.name)
			}
			b.WriteString(";")
		}
		b.WriteString("};if e!=nil&&first==nil{first=e}};return first")
	}
	s.helpers[name] = "func " + name + "(j " + p + "Node,dst *" + n.typ + ",depth int)error{" + b.String() + "}"
	return name
}
func (s *state) jsonFieldDecoder(f jsonField, p string) string {
	fn := s.jsonDecoder(f.shape, p)
	if !f.quoted {
		return fn
	}
	// Go's string option decodes a JSON token from the unquoted field value.
	return s.helper("json-quoted:"+f.shape.typ, "JSONDecodeQuoted", "func $NAME(j "+p+"Node,dst *"+f.shape.typ+",depth int)error{if j.kind=='n'{return "+fn+"(j,dst,depth)};if j.kind!='s'{return "+p+"Bad()};inner,e:="+p+"Parse([]byte(j.text));if e!=nil{return e};return "+fn+"(inner,dst,depth)}")
}

func (s *state) jsonStatic(c *ast.CallExpr, fn *ast.SelectorExpr, pn *types.PkgName) bool {
	mode := fn.Sel.Name
	if s.jsonStream(c, fn, pn) || s.jsonIndent(c, fn, pn) {
		return true
	}
	if mode == "Valid" && len(c.Args) == 1 {
		p, ok := s.jsonRuntime()
		if !ok {
			return false
		}
		name := s.helper("json-valid", "JSONValid", "func $NAME(data []byte)bool{_,e:="+p+"Parse(data);return e==nil}")
		s.replace(fn, name)
		s.removed[pn]++
		s.diag(c, "change", "JSON_VALID", "Generated deterministic JSON syntax validation.")
		return true
	}
	var t types.Type
	if mode == "Marshal" && len(c.Args) == 1 {
		t = s.info.TypeOf(c.Args[0])
		if t != nil {
			t = types.Default(t)
		}
	} else if mode == "Unmarshal" && len(c.Args) == 2 {
		if pt, ok := s.info.TypeOf(c.Args[1]).(*types.Pointer); ok {
			t = pt.Elem()
		}
	} else {
		return false
	}
	budget := 128
	n := s.jsonShape(t, map[types.Type]*jsonShape{}, &budget)
	if n == nil || (n.kind == "dynamic" && mode == "Marshal" && !s.executable) || (mode == "Unmarshal" && !jsonDecodable(n, map[*jsonShape]bool{})) {
		return false
	}
	p, ok := s.jsonRuntime()
	if !ok {
		return false
	}
	var name string
	if mode == "Marshal" {
		enc := s.jsonEncoder(n, p)
		name = s.helper("json-marshal:"+n.typ, "JSONMarshal", "func $NAME(v "+n.typ+")([]byte,error){return "+enc+"(v,0)}")
	} else {
		dec := s.jsonDecoder(n, p)
		name = s.helper("json-unmarshal:"+n.typ, "JSONUnmarshal", "func $NAME(data []byte,dst *"+n.typ+")error{if dst==nil{return "+p+"Bad()};j,e:="+p+"Parse(data);if e!=nil{return e};return "+dec+"(j,dst,0)}")
	}
	s.replace(fn, name)
	s.removed[pn]++
	s.diag(c, "change", "JSON_STATIC", "Generated reflection-free JSON codec for a statically known data shape.")
	s.diag(c, "warning", "JSON_ERROR_ABI", "JSON error types/messages and some partial-update edge cases differ; recursive encoding is depth-bounded; custom marshalers and embedded fields require manual review. Dynamic JSON containers accept only the documented primitive runtime types and JSON-shaped containers; other values return errors.")
	return true
}

const jsonWireV09 = `
type $PNode struct {kind byte; text string; arr []$PNode; fields []$PField}
type $PField struct {key string; value $PNode}
type $PParser struct {data []byte; i int}
func $PBad() error {return $ER.New("invalid JSON or incompatible destination")}
func $PInt(v int64)[]byte{return []byte($SC.FormatInt(v,10))}
func $PUint(v uint64)[]byte{return []byte($SC.FormatUint(v,10))}
func $PParseInt(v string,b int)(int64,error){return $SC.ParseInt(v,10,b)}
func $PParseUint(v string,b int)(uint64,error){return $SC.ParseUint(v,10,b)}
func $PParseFloat(v string,b int)(float64,error){return $SC.ParseFloat(v,b)}
func $PFold(a,b string)bool{return $ST.EqualFold(a,b)}
func $PBase64(v []byte)string{return $BA.StdEncoding.EncodeToString(v)}
func $PUnbase64(v string)([]byte,error){return $BA.StdEncoding.DecodeString(v)}
func $PFloat(v float64,bits int)([]byte,error){if v!=v||v>1.7976931348623157e308||v< -1.7976931348623157e308{return nil,$PBad()};a:=v;if a<0{a= -a};f:=byte('f');if a!=0&&((bits==64&&(a<1e-6||a>=1e21))||(bits==32&&(float32(a)<1e-6||float32(a)>=1e21))){f='e'};s:=$SC.FormatFloat(v,f,-1,bits);if f=='e'{i:=len(s)-4;if i>=0&&s[i]=='e'&&s[i+1]=='-'&&s[i+2]=='0'{s=s[:i+2]+s[i+3:]}};return []byte(s),nil}
func $PQuote(s string)[]byte{out:=[]byte{'"'};const hex="0123456789abcdef";for i:=0;i<len(s);{b:=s[i];if b<128{i++;switch b{case '"','\\':out=append(out,'\\',b);case '\b':out=append(out,'\\','b');case '\f':out=append(out,'\\','f');case '\n':out=append(out,'\\','n');case '\r':out=append(out,'\\','r');case '\t':out=append(out,'\\','t');default:if b<32||b=='<'||b=='>'||b=='&'{out=append(out,'\\','u','0','0',hex[b>>4],hex[b&15])}else{out=append(out,b)}};continue};var r rune;var size int;for _,x:=range s[i:]{r=x;size=len(string(r));break};if r==0xfffd&&(i+3>len(s)||s[i:i+3]!="\xef\xbf\xbd"){out=append(out,'\\','u','f','f','f','d');i++;continue};i+=size;if r==0x2028||r==0x2029{out=append(out,'\\','u','2','0','2',hex[r&15])}else{out=append(out,[]byte(string(r))...)}};return append(out,'"')}
func (p *$PParser) ws(){for p.i<len(p.data){switch p.data[p.i]{case ' ','\t','\n','\r':p.i++;default:return}}}
func (p *$PParser) take(b byte)bool{if p.i<len(p.data)&&p.data[p.i]==b{p.i++;return true};return false}
func (p *$PParser) literal(s string)bool{if len(p.data)-p.i<len(s)||string(p.data[p.i:p.i+len(s)])!=s{return false};p.i+=len(s);return true}
func (p *$PParser) hex()(rune,bool){if len(p.data)-p.i<4{return 0,false};var r rune;for j:=0;j<4;j++{b:=p.data[p.i+j];r*=16;switch{case b>='0'&&b<='9':r+=rune(b-'0');case b>='a'&&b<='f':r+=rune(b-'a'+10);case b>='A'&&b<='F':r+=rune(b-'A'+10);default:return 0,false}};p.i+=4;return r,true}
func (p *$PParser) str()(string,bool){if !p.take('"'){return "",false};var out []byte;for p.i<len(p.data){b:=p.data[p.i];p.i++;if b=='"'{return string(out),true};if b<32{return "",false};if b!='\\'{start:=p.i-1;for p.i<len(p.data)&&p.data[p.i]!='"'&&p.data[p.i]!='\\'&&p.data[p.i]>=32{p.i++};for _,r:=range string(p.data[start:p.i]){out=append(out,[]byte(string(r))...)};continue};if p.i>=len(p.data){return "",false};b=p.data[p.i];p.i++;switch b{case '"','\\','/':out=append(out,b);case 'b':out=append(out,'\b');case 'f':out=append(out,'\f');case 'n':out=append(out,'\n');case 'r':out=append(out,'\r');case 't':out=append(out,'\t');case 'u':r,ok:=p.hex();if !ok{return "",false};if r>=0xd800&&r<=0xdbff{save:=p.i;if p.literal("\\u"){r2,yes:=p.hex();if yes&&r2>=0xdc00&&r2<=0xdfff{r=0x10000+(r-0xd800)*0x400+(r2-0xdc00)}else{p.i=save;r=0xfffd}}else{r=0xfffd}}else if r>=0xdc00&&r<=0xdfff{r=0xfffd};out=append(out,[]byte(string(r))...);default:return "",false}};return "",false}
func (p *$PParser) digits()bool{start:=p.i;for p.i<len(p.data)&&p.data[p.i]>='0'&&p.data[p.i]<='9'{p.i++};return p.i>start}
func (p *$PParser) number()(string,bool){start:=p.i;p.take('-');if !p.take('0')&&!p.digits(){return "",false};if p.take('.')&&!p.digits(){return "",false};if p.take('e')||p.take('E'){if !p.take('+'){p.take('-')};if !p.digits(){return "",false}};return string(p.data[start:p.i]),true}
func (p *$PParser) value(depth int)($PNode,bool){p.ws();var j $PNode;if depth>10000||p.i>=len(p.data){return j,false};switch p.data[p.i]{case 'n':j.kind='n';return j,p.literal("null");case 't':j.kind='t';return j,p.literal("true");case 'f':j.kind='f';return j,p.literal("false");case '"':j.kind='s';v,ok:=p.str();j.text=v;return j,ok;case '[':if depth>=10000{return j,false};p.i++;j.kind='a';p.ws();if p.take(']'){return j,true};for {v,ok:=p.value(depth+1);if !ok{return j,false};j.arr=append(j.arr,v);p.ws();if p.take(']'){return j,true};if !p.take(','){return j,false}};case '{':if depth>=10000{return j,false};p.i++;j.kind='o';p.ws();if p.take('}'){return j,true};for {p.ws();k,ok:=p.str();if !ok{return j,false};p.ws();if !p.take(':'){return j,false};v,ok:=p.value(depth+1);if !ok{return j,false};j.fields=append(j.fields,$PField{key:k,value:v});p.ws();if p.take('}'){return j,true};if !p.take(','){return j,false}};default:j.kind='#';v,ok:=p.number();j.text=v;return j,ok}}
func $PParse(data []byte)($PNode,error){p:=$PParser{data:data};j,ok:=p.value(0);p.ws();if !ok||p.i!=len(data){return j,$PBad()};return j,nil}
`
