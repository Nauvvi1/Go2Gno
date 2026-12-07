package converter

import "strings"

// JSON-shaped dynamic values are common in AI-generated examples. They can be
// handled without reflect by using an explicit type switch. Do not silently
// stringify unknown named types or arbitrary pointers.
func (s *state) jsonDynamicEncoder(p string) string {
	key := "json-dynamic-encoder:" + p
	if n := s.helperNames[key]; n != "" {
		return n
	}
	name := s.name("JSONDynamicEncode")
	s.helperNames[key] = name
	var extra []string
	for _, n := range s.jsonObservedShapes() {
		h := s.jsonEncoder(n, p)
		extra = append(extra, "case "+n.typ+":return "+h+"(x,depth+1)\n")
	}
	s.helpers[name] = strings.ReplaceAll(`func $NAME(v interface{},depth int)([]byte,error){
 if depth>512{return nil,`+p+`Bad()}
 switch x:=v.(type){
 case nil:return []byte("null"),nil
 case bool:if x{return []byte("true"),nil};return []byte("false"),nil
 case string:return `+p+`Quote(x),nil
 case int:return `+p+`Int(int64(x)),nil
 case int8:return `+p+`Int(int64(x)),nil
 case int16:return `+p+`Int(int64(x)),nil
 case int32:return `+p+`Int(int64(x)),nil
 case int64:return `+p+`Int(x),nil
 case uint:return `+p+`Uint(uint64(x)),nil
 case uint8:return `+p+`Uint(uint64(x)),nil
 case uint16:return `+p+`Uint(uint64(x)),nil
 case uint32:return `+p+`Uint(uint64(x)),nil
 case uint64:return `+p+`Uint(x),nil
 case float32:return `+p+`Float(float64(x),32)
 case float64:return `+p+`Float(x,64)
 case []byte:if x==nil{return []byte("null"),nil};return `+p+`Quote(`+p+`Base64(x)),nil
 case []string:if x==nil{return []byte("null"),nil};out:=[]byte{'['};for i,e:=range x{if i>0{out=append(out,',')};out=append(out,`+p+`Quote(e)...)};return append(out,']'),nil
 case []int:if x==nil{return []byte("null"),nil};out:=[]byte{'['};for i,e:=range x{if i>0{out=append(out,',')};out=append(out,`+p+`Int(int64(e))...)};return append(out,']'),nil
 case []interface{}:if x==nil{return []byte("null"),nil};out:=[]byte{'['};for i,e:=range x{if i>0{out=append(out,',')};b,err:=$NAME(e,depth+1);if err!=nil{return nil,err};out=append(out,b...)};return append(out,']'),nil
 case map[string]interface{}:if x==nil{return []byte("null"),nil};keys:=make([]string,0,len(x));for k:=range x{keys=append(keys,k)};for i:=1;i<len(keys);i++{for j:=i;j>0&&keys[j]<keys[j-1];j--{keys[j],keys[j-1]=keys[j-1],keys[j]}};out:=[]byte{'{'};for i,k:=range keys{if i>0{out=append(out,',')};out=append(out,`+p+`Quote(k)...);out=append(out,':');b,err:=$NAME(x[k],depth+1);if err!=nil{return nil,err};out=append(out,b...)};return append(out,'}'),nil
 `+strings.Join(extra, "")+`default:return nil,`+p+`Bad()}}
`, "$NAME", name)
	return name
}
func (s *state) jsonDynamicDecoder(p string) string {
	overflow := "nil"
	if jsonOverflowAllocates {
		overflow = "float64(0)"
	}
	return s.helper("json-dynamic-decoder:"+p, "JSONDynamicDecode", `func $NAME(j `+p+`Node,depth int)(interface{},error){if depth>512{return nil,`+p+`Bad()};switch j.kind{
 case 'n':return nil,nil
 case 't':return true,nil
 case 'f':return false,nil
 case 's':return j.text,nil
 case '#':v,e:=`+p+`ParseFloat(j.text,64);if e!=nil{return `+overflow+`,e};return v,nil
 case 'a':a:=make([]interface{},len(j.arr));var first error;for i,child:=range j.arr{v,e:=$NAME(child,depth+1);if e!=nil&&first==nil{first=e};a[i]=v};return a,first
 case 'o':m:=make(map[string]interface{},len(j.fields));var first error;for _,field:=range j.fields{v,e:=$NAME(field.value,depth+1);if e!=nil&&first==nil{first=e};m[field.key]=v};return m,first
 default:return nil,`+p+`Bad()}}
`)
}
