package converter

import (
	"compress/zlib"
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A narrow audited adapter for the unidecode v1.0.1 decoder and lookup body.
// Match canonical token hashes, never execute a user program, and bound inflation.
// The literal data itself is validated independently (not assumed trusted).
func staticASTHash(src string) string {
	fs := token.NewFileSet()
	f := fs.AddFile("input.go", -1, len(src))
	var sc scanner.Scanner
	sc.Init(f, []byte(src), nil, 0)
	h := sha256.New()
	for {
		_, tok, lit := sc.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON {
			lit = ";"
		}
		if tok == token.STRING {
			var e error
			lit, e = strconv.Unquote(lit)
			if e != nil {
				return ""
			}
		}
		fmt.Fprintf(h, "%d:%q\n", tok, lit)
	}
	if sc.ErrorCount != 0 {
		return ""
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func prepareStaticData(req Request, sources map[string]string, modules map[string]string, selected map[string]bool) (Request, map[string]string) {
	originals := map[string]string{}
	replacements := map[string]string{}
	for dir, mod := range modules {
		if mod != "github.com/gosimple/unidecode" || len(selected) > 0 && !selected[dir] {
			continue
		}
		decode, lookup, table := path.Join(dir, "decode.go"), path.Join(dir, "unidecode.go"), path.Join(dir, "table.go")
		if staticASTHash(sources[decode]) != "6657c965ef205b3b7a18a2137fcfff1e157e3d3976f37bf18a02a00d5d546316" || staticASTHash(sources[lookup]) != "c8a49c5343c6fae501d898c09cdef236de15e42f04ffd486c06e3326d137bcbe" || staticASTHash(sources[table]) != "1ee1ca3b24b08e6c71ec9b1b2fb58b4af8cfb51e8708f53747f8cd484c244315" {
			continue
		}
		safe := true
		for n := range sources {
			if path.Dir(n) == dir && strings.HasSuffix(n, ".go") && n != decode && n != lookup && n != table && path.Base(n) != "make_table.go" {
				safe = false
			}
			if path.Dir(n) == dir && path.Base(n) == "make_table.go" && !strings.HasPrefix(sources[n], "//go:build none\n") {
				safe = false
			}
		}
		if !safe {
			continue
		}
		// Refuse unknown compiler directives or build constraints in the matched sources.
		for _, n := range []string{decode, lookup, table} {
			for _, line := range strings.Split(sources[n], "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "//go:") && line != "//go:generate go run make_table.go" || strings.HasPrefix(line, "// +build") {
					safe = false
				}
			}
		}
		if !safe {
			continue
		}
		f, e := parser.ParseFile(token.NewFileSet(), table, sources[table], 0)
		if e != nil {
			continue
		}
		var compressed string
		ast.Inspect(f, func(n ast.Node) bool {
			v, ok := n.(*ast.ValueSpec)
			if ok && len(v.Names) == 1 && v.Names[0].Name == "tableData" && len(v.Values) == 1 {
				if lit, ok := v.Values[0].(*ast.BasicLit); ok {
					compressed, _ = strconv.Unquote(lit.Value)
				}
			}
			return true
		})
		data, idx, ok := inflateTransliterations(compressed)
		if !ok {
			continue
		}
		replacements[decode] = "package unidecode\n// The checked decoder was evaluated during migration.\n"
		replacements[table] = "package unidecode\n// Immutable transliteration data derived from the supplied source.\nconst tableData = " + strconv.Quote(data) + "\nconst tableOffsets = " + strconv.Quote(idx) + "\n"
		replacements[lookup] = `package unidecode
// Unidecode replaces Unicode characters with their ASCII approximations.
func Unidecode(s string) string {
 var out []rune
 for _,c:=range s {
  if c<=127 {out=append(out,c);continue}
  if c>=65536 {continue}
  b:=int(c)/256*3
  p:=int(tableOffsets[b])*65536+int(tableOffsets[b+1])*256+int(tableOffsets[b+2])
  for i:=0;i<int(c)%256;i++ {n:=int(tableData[p]);p++;if n!=255 {p+=n}}
  n:=int(tableData[p]);p++
  if n!=255 {out=append(out,[]rune(tableData[p:p+n])...)}
 }
 return string(out)
}
`
		for _, n := range []string{decode, lookup, table} {
			originals[n] = sources[n]
		}
	}
	if len(originals) == 0 {
		return req, nil
	}
	next := req
	next.Files = append([]File(nil), req.Files...)
	total := 0
	for i, f := range next.Files {
		if v, ok := replacements[f.Name]; ok {
			next.Files[i].Content = v
		}
		total += len(next.Files[i].Content)
	}
	if total > MaxBytes {
		return req, nil
	}
	return next, originals
}

func inflateTransliterations(compressed string) (string, string, bool) {
	rd, e := zlib.NewReader(strings.NewReader(compressed))
	if e != nil {
		return "", "", false
	}
	defer rd.Close()
	raw, e := io.ReadAll(io.LimitReader(rd, 2<<20))
	if e != nil || len(raw) >= 2<<20 {
		return "", "", false
	}
	var data, idx []byte
	p := 0
	for i := 0; i < 65536; i++ {
		if i%256 == 0 {
			n := len(data)
			idx = append(idx, byte(n>>16), byte(n>>8), byte(n))
		}
		if p == len(raw) {
			data = append(data, 255)
			continue
		}
		n := int(raw[p])
		p++
		data = append(data, byte(n))
		if n == 255 {
			continue
		}
		if p+n > len(raw) || !utf8.Valid(raw[p:p+n]) {
			return "", "", false
		}
		data = append(data, raw[p:p+n]...)
		p += n
	}
	if p != len(raw) {
		return "", "", false
	}
	return string(data), string(idx), true
}
