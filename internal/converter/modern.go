package converter

import (
	"go/ast"
	"go/token"
	"go/types"
)

// Only actual captures are reported. This does not claim to fix Go 1.22
// per-iteration lifetime semantics for arbitrary three-clause loops.
func (s *state) loopCapture(body *ast.BlockStmt, vars []ast.Expr) {
	objects := map[types.Object]bool{}
	for _, x := range vars {
		if id, ok := x.(*ast.Ident); ok {
			if obj := s.info.Defs[id]; obj != nil {
				objects[obj] = true
			}
		}
	}
	if len(objects) == 0 {
		return
	}
	ast.Inspect(body, func(n ast.Node) bool {
		if f, ok := n.(*ast.FuncLit); ok {
			hit := false
			ast.Inspect(f.Body, func(x ast.Node) bool {
				if id, ok := x.(*ast.Ident); ok && objects[s.info.Uses[id]] {
					hit = true
				}
				return !hit
			})
			if hit {
				s.diag(f, "warning", "LOOP_CAPTURE", "Closure captures an iteration variable; review per-iteration lifetime semantics.")
			}
			return false
		}
		if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.AND {
			if id, ok := u.X.(*ast.Ident); ok && objects[s.info.Uses[id]] {
				s.diag(u, "warning", "LOOP_CAPTURE", "Address of iteration variable escapes; review lifetime semantics.")
			}
		}
		return true
	})
}

// A fresh counter and bound preserve one-time evaluation, continue, labels,
// assignment vs declaration, and Go 1.22 per-iteration variable identity.
func (s *state) rangeInt(v *ast.RangeStmt, t types.Type) bool {
	if v.Value != nil {
		return false
	}
	key, ok := v.Key.(*ast.Ident)
	if v.Key != nil && !ok {
		return false
	}
	if b, ok := t.Underlying().(*types.Basic); ok && b.Info()&types.IsUntyped != 0 {
		t = types.Typ[types.Int]
		if key != nil && key.Name != "_" {
			if v.Tok == token.ASSIGN {
				t = s.info.TypeOf(key)
			} else if o := s.info.Defs[key]; o != nil {
				t = o.Type()
			}
		}
	}
	typ, ok := s.typeText(t)
	if !ok {
		return false
	}
	if key != nil && key.Name != "_" && v.Tok != token.DEFINE && v.Tok != token.ASSIGN {
		return false
	}
	idx, bound := s.name("Index"), s.name("Bound")
	prefix := "for " + idx + ", " + bound + " := " + typ + "(0), " + typ + "("
	suffix := "); " + idx + " < " + bound + "; " + idx + "++ {"
	if key != nil && key.Name != "_" {
		op := " := "
		if v.Tok == token.ASSIGN {
			op = " = "
		}
		suffix += "\n" + key.Name + op + idx + "\n"
	}
	s.edits = append(s.edits, edit{s.file.Offset(v.For), s.file.Offset(v.X.Pos()), prefix}, edit{s.file.Offset(v.X.End()), s.file.Offset(v.Body.Lbrace) + 1, suffix})
	s.diag(v, "change", "RANGE_INT", "Converted integer range to a bounded loop with one-time evaluation and per-iteration variable scope.")
	return true
}

func unsupportedAPI(pkg, name string) bool {
	switch pkg {
	case "testing":
		return name == "AllocsPerRun"
	case "sort":
		return name == "Slice" || name == "SliceStable" || name == "SliceIsSorted" || name == "Find"
	case "time":
		switch name {
		case "Sleep", "After", "AfterFunc", "Tick", "NewTicker", "NewTimer":
			return true
		}
	case "math/rand":
		switch name {
		case "Int31", "Int31n", "Int63", "Int63n", "Intn", "Seed", "NewSource", "Read", "Int", "Uint32", "Uint64", "Float32", "Float64", "Perm", "Shuffle", "NormFloat64", "ExpFloat64":
			return true
		}
	case "encoding/binary":
		switch name {
		case "Read", "Write", "Size", "AppendUvarint", "AppendVarint", "PutUvarint", "PutVarint", "Uvarint", "Varint", "ReadVarint", "ReadUvarint":
			return true
		}
	case "errors":
		return name == "As" || name == "Join"
	case "crypto/sha256":
		return name != "Sum256" && name != "Size" && name != "BlockSize"
	case "io":
		return name == "Pipe" || name == "ErrClosedPipe"
	}
	return false
}
