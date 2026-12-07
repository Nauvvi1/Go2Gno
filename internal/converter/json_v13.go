package converter

import (
	"go/ast"
	"go/types"
	"sort"
	"strings"
)

// Collect only concrete types actually used as values in the source package.
// This is an observed-type dispatch, not reflection. Unknown values still fail.
func (s *state) jsonObservedShapes() []*jsonShape {
	if !s.executable {
		return nil
	}
	found := map[string]types.Type{}
	for e, tv := range s.info.Types {
		if !tv.IsValue() || tv.Type == nil || e.Pos() < s.file.Pos(0) || e.End() > s.file.Pos(s.file.Size()) {
			continue
		}
		t := types.Unalias(types.Default(tv.Type))
		switch t.Underlying().(type) {
		case *types.Pointer, *types.Slice, *types.Array, *types.Map, *types.Struct:
		case *types.Basic:
			if _, ok := t.(*types.Named); !ok {
				continue
			}
		default:
			continue
		}
		if txt, ok := s.typeText(t); ok {
			found[txt] = t
		}
	}
	names := make([]string, 0, len(found))
	for n := range found {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []*jsonShape
	var seenTypes []types.Type
	for _, n := range names {
		if len(out) >= 64 {
			break
		}
		duplicate := false
		for _, prior := range seenTypes {
			if types.Identical(prior, found[n]) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		seenTypes = append(seenTypes, found[n])
		if n == "[]uint8" || n == "[]byte" || n == "[]int" || n == "[]string" || n == "[]interface{}" || n == "[]any" || n == "map[string]interface{}" || n == "map[string]any" {
			continue
		}
		budget := 128
		if shape := s.jsonShape(found[n], map[types.Type]*jsonShape{}, &budget); shape != nil {
			out = append(out, shape)
		}
	}
	return out
}

// For non-pointer dynamic values encoding/json discards the old value and
// decodes into the generic JSON representation. A nonnil pointer, however,
// must be updated in place, except for JSON null which clears the interface.
func (s *state) jsonDynamicExisting(n *jsonShape, p, h string) string {
	var cases []string
	for _, x := range s.jsonObservedShapes() {
		if x.kind == "ptr" {
			if !jsonDecodable(x.elem, map[*jsonShape]bool{}) {
				continue
			}
			d := s.jsonDecoder(x.elem, p)
			cases = append(cases, "case "+x.typ+":if v!=nil&&j.kind!='n'{return "+d+"(j,v,depth+1)};")
		} else if !strings.HasPrefix(x.typ, "*") {
			cases = append(cases, "case "+x.typ+":;")
		}
	}
	return "if *dst!=nil{switch v:=(*dst).(type){case bool,string,float64,float32,int,int8,int16,int32,int64,uint,uint8,uint16,uint32,uint64,[]byte,[]int,[]string,[]interface{},map[string]interface{}: _=v;" + strings.Join(cases, "") + "default:return " + p + "Bad()}};v,e:=" + h + "(j,depth);if e==nil||v!=nil{*dst=v};return e"
}

// MarshalIndent preserves the raw JSON string tokens and only adjusts
// insignificant whitespace. It uses the same static encoder as Marshal.
func (s *state) jsonIndent(c *ast.CallExpr, fn *ast.SelectorExpr, pn *types.PkgName) bool {
	if fn.Sel.Name != "MarshalIndent" || len(c.Args) != 3 {
		return false
	}
	t := types.Default(s.info.TypeOf(c.Args[0]))
	budget := 128
	n := s.jsonShape(t, map[types.Type]*jsonShape{}, &budget)
	if n == nil || (n.kind == "dynamic" && !s.executable) {
		return false
	}
	p, ok := s.jsonRuntime()
	if !ok {
		return false
	}
	enc := s.jsonEncoder(n, p)
	indent := s.jsonIndentHelper()
	name := s.helper("json-v13-marshal-indent:"+n.typ, "JSONMarshalIndent", "func $NAME(v "+n.typ+",prefix,indent string)([]byte,error){data,e:="+enc+"(v,0);if e!=nil{return nil,e};return "+indent+"(data,prefix,indent),nil}")
	s.replace(fn, name)
	s.removed[pn]++
	s.diag(c, "change", "JSON_INDENT", "Generated deterministic JSON indentation for a statically known shape.")
	return true
}

func (s *state) jsonIndentHelper() string {
	indent := s.helper("json-v13-indent", "JSONIndent", `func $NAME(data []byte,prefix,indent string)[]byte{out:=[]byte{};depth:=0;quoted,escaped:=false,false;newline:=func(){out=append(out,'\n');out=append(out,[]byte(prefix)...);for i:=0;i<depth;i++{out=append(out,[]byte(indent)...)} };for i,b:=range data{if quoted{out=append(out,b);if escaped{escaped=false}else if b=='\\'{escaped=true}else if b=='"'{quoted=false};continue};switch b{case '"':quoted=true;out=append(out,b);case '{','[':out=append(out,b);depth++;if i+1<len(data)&&data[i+1]!='}'&&data[i+1]!=']'{newline()};case '}',']':depth--;if i>0&&data[i-1]!='{'&&data[i-1]!='['{newline()};out=append(out,b);case ',':out=append(out,b);newline();case ':':out=append(out,':',' ');default:out=append(out,b)}};return out}`)
	return indent
}

func jsonDecodable(n *jsonShape, seen map[*jsonShape]bool) bool {
	if n == nil {
		return false
	}
	if seen[n] {
		return true
	}
	seen[n] = true
	if n.kind == "customMarshal" {
		return false
	}
	if n.elem != nil && !jsonDecodable(n.elem, seen) {
		return false
	}
	for _, f := range n.fields {
		if !jsonDecodable(f.shape, seen) {
			return false
		}
	}
	return true
}

// Validate custom JSON before emitting it, preserving object key order, number
// spelling and existing escape sequences. Compact insignificant whitespace and
// apply Go's default HTML escaping.
func (s *state) jsonCompactCustom(p string) string {
	return s.helper("json-v13-compact:"+p, "JSONCompactCustom", `func $NAME(data []byte)([]byte,error){if _,e:=`+p+`Parse(data);e!=nil{return nil,e};out:=make([]byte,0,len(data));quoted,escaped:=false,false;for i:=0;i<len(data);i++{b:=data[i];if quoted{if escaped{out=append(out,b);escaped=false;continue};if b=='\\'{out=append(out,b);escaped=true;continue};if b=='"'{out=append(out,b);quoted=false;continue};switch b{case '<':out=append(out,[]byte("\\u003c")...);case '>':out=append(out,[]byte("\\u003e")...);case '&':out=append(out,[]byte("\\u0026")...);default:if b==0xe2&&i+2<len(data)&&data[i+1]==0x80&&(data[i+2]==0xa8||data[i+2]==0xa9){if data[i+2]==0xa8{out=append(out,[]byte("\\u2028")...)}else{out=append(out,[]byte("\\u2029")...)};i+=2}else{out=append(out,b)}};continue};switch b{case ' ','\r','\n','\t':case '"':quoted=true;out=append(out,b);default:out=append(out,b)}};return out,nil}`)
}

// The stream wrapper uses typed dispatch for concrete destination types observed
// in an executable. It supports repeated Encode/Decode and bounded buffering.
// This is not encoding/json's full streaming API (Token/UseNumber etc.).
func (s *state) jsonStream(c *ast.CallExpr, fn *ast.SelectorExpr, pn *types.PkgName) bool {
	if !s.executable || len(c.Args) != 1 || (fn.Sel.Name != "NewEncoder" && fn.Sel.Name != "NewDecoder") {
		return false
	}
	p, ok := s.jsonRuntime()
	if !ok {
		return false
	}
	io, ok := s.helperImport("io", "JSONIO")
	if !ok {
		return false
	}
	var name string
	if fn.Sel.Name == "NewEncoder" {
		enc := s.jsonDynamicEncoder(p)
		ind := s.jsonIndentHelper()
		n := s.helper("json-v13-encoder-type", "JSONEncoder", `type $NAME struct{w `+io+`.Writer;prefix,indent string};func(e *$NAME)SetIndent(prefix,indent string){e.prefix=prefix;e.indent=indent};func(e *$NAME)Encode(v interface{})error{raw,err:=`+enc+`(v,0);if err!=nil{return err};if e.prefix!=""||e.indent!=""{raw=`+ind+`(raw,e.prefix,e.indent)};raw=append(raw,'\n');n,err:=e.w.Write(raw);if err==nil&&n!=len(raw){return `+io+`.ErrShortWrite};return err}`)
		name = s.helper("json-v13-new-encoder", "JSONNewEncoder", "func $NAME(w "+io+".Writer)*"+n+"{return &"+n+"{w:w}}")
	} else {
		var cases []string
		seen := map[string]bool{}
		for _, shape := range s.jsonObservedShapes() {
			if shape.kind != "ptr" || !jsonDecodable(shape.elem, map[*jsonShape]bool{}) || seen[shape.typ] {
				continue
			}
			seen[shape.typ] = true
			if shape.typ == "*byte" {
				seen["*uint8"] = true
			}
			if shape.typ == "*rune" {
				seen["*int32"] = true
			}
			if shape.typ == "*any" {
				seen["*interface{}"] = true
			}
			d := s.jsonDecoder(shape.elem, p)
			cases = append(cases, "case "+shape.typ+":if v==nil{return "+p+"Bad()};return "+d+"(j,v,0);")
		}
		// Primitive destinations may enter through a typed function parameter.
		for _, k := range []types.BasicKind{types.Int, types.Int8, types.Int16, types.Int32, types.Int64, types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64, types.Bool, types.String, types.Float32, types.Float64} {
			t := types.NewPointer(types.Typ[k])
			budget := 128
			shape := s.jsonShape(t, map[types.Type]*jsonShape{}, &budget)
			if shape == nil || seen[shape.typ] {
				continue
			}
			seen[shape.typ] = true
			if shape.typ == "*byte" {
				seen["*uint8"] = true
			}
			if shape.typ == "*rune" {
				seen["*int32"] = true
			}
			if shape.typ == "*any" {
				seen["*interface{}"] = true
			}
			d := s.jsonDecoder(shape.elem, p)
			cases = append(cases, "case "+shape.typ+":if v==nil{return "+p+"Bad()};return "+d+"(j,v,0);")
		}
		// Empty interface destination uses the normal dynamic decoder semantics.
		budget := 128
		shape := s.jsonShape(types.NewPointer(types.NewInterfaceType(nil, nil).Complete()), map[types.Type]*jsonShape{}, &budget)
		if shape != nil && !seen[shape.typ] {
			d := s.jsonDecoder(shape.elem, p)
			cases = append(cases, "case "+shape.typ+":if v==nil{return "+p+"Bad()};return "+d+"(j,v,0);")
		}
		n := s.helper("json-v13-decoder-type", "JSONDecoder", `type $NAME struct{r `+io+`.Reader;buf []byte;terminal error};func(d *$NAME)Decode(dst interface{})error{emptyReads:=0;for{parser:=`+p+`Parser{data:d.buf};parser.ws();start:=parser.i;j,ok:=parser.value(0);if ok&&(j.kind!='#'||parser.i<len(d.buf)||d.terminal!=nil){d.buf=d.buf[parser.i:];switch v:=dst.(type){`+strings.Join(cases, "")+`default:return `+p+`Bad()}};if d.terminal!=nil{if start==len(d.buf){return d.terminal};if d.terminal==`+io+`.EOF{return `+io+`.ErrUnexpectedEOF};return d.terminal};if len(d.buf)>4194304{return `+p+`Bad()};var raw [512]byte;n,e:=d.r.Read(raw[:]);if n>0{d.buf=append(d.buf,raw[:n]...);emptyReads=0}else{emptyReads++;if emptyReads>100{return `+p+`Bad()}};if e!=nil{d.terminal=e}}}`)
		name = s.helper("json-v13-new-decoder", "JSONNewDecoder", "func $NAME(r "+io+".Reader)*"+n+"{return &"+n+"{r:r}}")
	}
	s.replace(fn, name)
	s.removed[pn]++
	s.diag(c, "change", "JSON_STREAM", "Generated typed JSON stream wrapper for observed executable types.")
	s.diag(c, "warning", "JSON_STREAM_LIMITS", "Stream wrapper supports Encode/Decode and SetIndent; concrete errors, buffering, unsupported dynamic values and a 4 MiB pending-input limit differ from Go.")
	return true
}

// json.Number and RawMessage are source-level types, not generic interfaces.
// A file-local port is used only in an executable and only when the package's
// uses are confined to this file (avoiding independent named-type identities).
func (s *state) jsonNamedType(t *types.Named) (string, bool) {
	if !s.executable {
		return "", false
	}
	kind := jsonNamedKind(t)
	if kind != "Number" && kind != "RawMessage" {
		return "", false
	}
	for id, obj := range s.info.Uses {
		if _, ok := obj.(*types.TypeName); ok && types.Identical(types.Unalias(obj.Type()), t) && (id.Pos() < s.file.Pos(0) || id.Pos() > s.file.Pos(s.file.Size())) {
			return "", false
		}
	}
	if kind == "Number" {
		sc, ok := s.helperImport("strconv", "JSONNumberStrconv")
		if !ok {
			return "", false
		}
		return s.helper("json-v13-number-type", "JSONNumber", `type $NAME string;func(n $NAME)String()string{return string(n)};func(n $NAME)Float64()(float64,error){return `+sc+`.ParseFloat(string(n),64)};func(n $NAME)Int64()(int64,error){return `+sc+`.ParseInt(string(n),10,64)}`), true
	}
	er, ok := s.helperImport("errors", "JSONRawErrors")
	if !ok {
		return "", false
	}
	rawString := ""
	if t.Obj().Pkg().Path() == "encoding/json/jsontext" {
		rawString = `;func(m $NAME)String()string{return string(m)}`
	}
	return s.helper("json-v13-raw-type", "JSONRawMessage", `type $NAME []byte;func(m $NAME)MarshalJSON()([]byte,error){if m==nil{return []byte("null"),nil};return []byte(m),nil};func(m *$NAME)UnmarshalJSON(data []byte)error{if m==nil{return `+er+`.New("nil RawMessage")};*m=append((*m)[:0],data...);return nil}`+rawString), true
}
func (s *state) jsonNamedSelector(v *ast.SelectorExpr, pn *types.PkgName) bool {
	if pn.Imported().Path() != "encoding/json" {
		return false
	}
	obj, ok := s.info.Uses[v.Sel].(*types.TypeName)
	if !ok {
		return false
	}
	t, ok := types.Unalias(obj.Type()).(*types.Named)
	if !ok {
		return false
	}
	name, ok := s.jsonNamedType(t)
	if !ok {
		return false
	}
	s.replace(v, name)
	s.removed[pn]++
	s.diag(v, "change", "JSON_NAMED_VALUE", "Adapted JSON named value type in executable; public type identity changes.")
	return true
}
