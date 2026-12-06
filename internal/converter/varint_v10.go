package converter

import (
	"go/ast"
	"go/types"
)

// Keep fixed-width byte order native while replacing missing varint functions.
func (s *state) binaryVarint(c *ast.CallExpr, fn *ast.SelectorExpr, p *types.PkgName) bool {
	var body string
	switch fn.Sel.Name {
	case "AppendUvarint":
		body = `func $NAME(b []byte,x uint64)[]byte{for x>=128{b=append(b,byte(x)|128);x>>=7};return append(b,byte(x))}`
	case "PutUvarint":
		body = `func $NAME(b []byte,x uint64)int{i:=0;for x>=128{b[i]=byte(x)|128;x>>=7;i++};b[i]=byte(x);return i+1}`
	case "Uvarint":
		body = `func $NAME(b []byte)(uint64,int){var x uint64;var shift uint;for i,v:=range b{if i==10{return 0,-(i+1)};if v<128{if i==9&&v>1{return 0,-(i+1)};return x|uint64(v)<<shift,i+1};x|=uint64(v&127)<<shift;shift+=7};return 0,0}`
	case "AppendVarint":
		body = `func $NAME(b []byte,x int64)[]byte{u:=uint64(x)<<1;if x<0{u=^u};for u>=128{b=append(b,byte(u)|128);u>>=7};return append(b,byte(u))}`
	case "PutVarint":
		body = `func $NAME(b []byte,x int64)int{u:=uint64(x)<<1;if x<0{u=^u};i:=0;for u>=128{b[i]=byte(u)|128;u>>=7;i++};b[i]=byte(u);return i+1}`
	case "Varint":
		u := s.helper("binary-varint:Uvarint", "Uvarint", `func $NAME(b []byte)(uint64,int){var x uint64;var shift uint;for i,v:=range b{if i==10{return 0,-(i+1)};if v<128{if i==9&&v>1{return 0,-(i+1)};return x|uint64(v)<<shift,i+1};x|=uint64(v&127)<<shift;shift+=7};return 0,0}`)
		body = `func $NAME(b []byte)(int64,int){u,n:=` + u + `(b);x:=int64(u>>1);if u&1!=0{x=^x};return x,n}`
	default:
		return false
	}
	name := s.helper("binary-varint:"+fn.Sel.Name, fn.Sel.Name, body)
	s.replace(fn, name)
	s.removed[p]++
	s.diag(c, "change", "BINARY_VARINT", "Generated deterministic variable-length integer codec.")
	return true
}
