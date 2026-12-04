package converter

import (
	"go/ast"
	"go/types"
)

// A narrow JSON string decoder. This deliberately does not pretend to implement
// encoding/json's reflection, arbitrary values, or concrete error types.
func (s *state) jsonString(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	if len(c.Args) != 2 {
		return false
	}
	dest, ok := s.info.TypeOf(c.Args[1]).(*types.Pointer)
	if !ok || !types.Identical(dest.Elem(), types.Typ[types.String]) {
		return false
	}
	src := s.info.TypeOf(c.Args[0])
	if src == nil {
		return false
	}
	a, ok := src.Underlying().(*types.Slice)
	if !ok || !types.Identical(a.Elem(), types.Typ[types.Uint8]) {
		return false
	}
	// Only rewrite calls whose result is explicitly discarded. Other users may
	// depend on encoding/json's concrete errors and offsets.
	if !s.discarded[c] {
		return false
	}
	errName := s.helper("json-string-error", "JSONStringError", `type $NAME struct{}
func (e $NAME) Error() string { return "invalid JSON string or destination" }`)
	name := s.helper("json-string-unmarshal", "DecodeJSONString", `func $NAME(data []byte, dst *string) error {
 bad := func() error { return `+errName+`{} }
 if dst == nil { return bad() }
 ws := func(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }
 start, end := 0, len(data)
 for start < end && ws(data[start]) { start++ }
 for end > start && ws(data[end-1]) { end-- }
 data = data[start:end]
 if string(data) == "null" { return nil }
 if len(data) < 2 || data[0] != '"' || data[len(data)-1] != '"' { return bad() }
 end = len(data)-1
 var out []byte
 hex := func(i int) (rune,bool) {
  if i+4 > end { return 0,false }
  var x rune
  for j:=0;j<4;j++ { b:=data[i+j]; x*=16; switch {case b>='0'&&b<='9': x+=rune(b-'0');case b>='a'&&b<='f': x+=rune(b-'a'+10);case b>='A'&&b<='F':x+=rune(b-'A'+10);default:return 0,false} }
  return x,true
 }
 for i:=1;i<end; {
  if data[i]=='"'||data[i]<32 {return bad()}
  if data[i]!='\\' {
   j:=i;for i<end&&data[i]!='\\'&&data[i]!='"'&&data[i]>=32 {i++}
   for _,r:=range string(data[j:i]) {out=append(out,[]byte(string(r))...)}
   continue
  }
  i++;if i>=end{return bad()};b:=data[i];i++
  switch b {
  case '"','\\','/':out=append(out,b)
  case 'b':out=append(out,'\b')
  case 'f':out=append(out,'\f')
  case 'n':out=append(out,'\n')
  case 'r':out=append(out,'\r')
  case 't':out=append(out,'\t')
  case 'u':
   r,ok:=hex(i);if !ok{return bad()};i+=4
   if r>=0xd800&&r<=0xdbff {
    if i+6<=end&&data[i]=='\\'&&data[i+1]=='u' {r2,ok:=hex(i+2);if ok&&r2>=0xdc00&&r2<=0xdfff {r=0x10000+(r-0xd800)*0x400+(r2-0xdc00);i+=6}else{r=0xfffd}}else{r=0xfffd}
   }else if r>=0xdc00&&r<=0xdfff{r=0xfffd}
   out=append(out,[]byte(string(r))...)
  default:return bad()
  }
 }
 *dst=string(out);return nil
}`)
	s.replace(fn, name)
	s.removed[p]++
	s.diag(c, "change", "JSON_STRING", "Replaced ignored-result json.Unmarshal into *string with a dedicated deterministic JSON string decoder; validate against Gno.")
	return true
}
