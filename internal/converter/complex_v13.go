package converter

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// Closed executable subset: typed complex64/complex128 values, constructors,
// real/imag, equality, addition/subtraction/multiplication and unary signs.
// Untyped complex constants, named complex types, division and interface ABI
// are deliberately left as blockers rather than assigned approximate semantics.
func prepareComplex(req Request, fs *token.FileSet, groups map[string]*group, sources map[string]string) (Request, map[string]string) {
	if !req.executableScope || len(groups) != 1 {
		return req, nil
	}
	var g *group
	for _, v := range groups {
		g = v
	}
	if g == nil || g.name != "main" || len(g.files) != 1 || len(g.typeErr) > 0 {
		return req, nil
	}
	f := g.files[0]
	tf := fs.File(f.Pos())
	src := sources[tf.Name()]
	if src == "" {
		return req, nil
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			used[id.Name] = true
		}
		return true
	})
	base := "go2gnoComplex"
	for i := 2; used[base+"64"] || used[base+"128"] || used[base+"64Add"] || used[base+"128Mul"] || strings.Contains(src, base); i++ {
		base = "go2gnoComplex" + strconv.Itoa(i) + "_"
	}
	bitsOf := func(t types.Type) int {
		if t == nil {
			return 0
		}
		b, ok := types.Unalias(t).(*types.Basic)
		if !ok {
			return 0
		}
		switch b.Kind() {
		case types.Complex64:
			return 64
		case types.Complex128:
			return 128
		case types.UntypedComplex:
			return -1
		}
		return 0
	}
	has := false
	for _, tv := range g.info.Types {
		if tv.Type != nil {
			if b, ok := tv.Type.Underlying().(*types.Basic); ok && b.Info()&types.IsComplex != 0 {
				has = true
				if bitsOf(tv.Type) == 0 {
					return req, nil
				}
			}
		}
	}
	if !has {
		return req, nil
	}
	text := func(n ast.Node) string { return src[tf.Offset(n.Pos()):tf.Offset(n.End())] }
	name := func(bits int) string { return base + strconv.Itoa(bits) }
	floatName := func(bits int) string {
		if bits == 64 {
			return "float32"
		}
		return "float64"
	}
	supported := true
	needed := map[int]bool{}
	var render func(ast.Expr) string
	var special func(ast.Node) (string, bool)
	// Render topmost changed descendants of an expression recursively. This
	// avoids overlapping edits when an arithmetic expression contains another.
	render = func(e ast.Expr) string {
		if v, ok := special(e); ok {
			return v
		}
		var es []edit
		start := tf.Offset(e.Pos())
		ast.Inspect(e, func(n ast.Node) bool {
			if n == nil || n == e {
				return true
			}
			if v, ok := special(n); ok {
				es = append(es, edit{tf.Offset(n.Pos()) - start, tf.Offset(n.End()) - start, v})
				return false
			}
			return supported
		})
		return patched(text(e), es)
	}
	special = func(n ast.Node) (string, bool) {
		switch v := n.(type) {
		case *ast.GenDecl:
			if v.Tok == token.CONST || v.Tok == token.TYPE {
				ast.Inspect(v, func(x ast.Node) bool {
					if e, ok := x.(ast.Expr); ok && bitsOf(g.info.TypeOf(e)) != 0 {
						supported = false
					}
					return supported
				})
			}
		case *ast.InterfaceType:
			supported = false
		case *ast.Ident:
			obj := g.info.Uses[v]
			if obj == types.Universe.Lookup("any") {
				supported = false
			}
			if obj == types.Universe.Lookup("complex64") {
				needed[64] = true
				return name(64), true
			}
			if obj == types.Universe.Lookup("complex128") {
				needed[128] = true
				return name(128), true
			}
		case *ast.AssignStmt:
			if v.Tok != token.ASSIGN && v.Tok != token.DEFINE {
				for _, e := range v.Lhs {
					if bitsOf(g.info.TypeOf(e)) != 0 {
						supported = false
					}
				}
			}
		case *ast.CallExpr:
			if id, ok := v.Fun.(*ast.Ident); ok && len(v.Args) > 0 {
				obj := g.info.Uses[id]
				if obj == types.Universe.Lookup("complex") && len(v.Args) == 2 {
					bits := bitsOf(g.info.TypeOf(v))
					if bits <= 0 {
						supported = false
						return "", false
					} // require a typed real operand or runtime typed result
					if tv := g.info.Types[v]; tv.Value != nil {
						a, b := g.info.TypeOf(v.Args[0]), g.info.TypeOf(v.Args[1])
						ab, _ := a.Underlying().(*types.Basic)
						bb, _ := b.Underlying().(*types.Basic)
						if ab != nil && bb != nil && ab.Info()&types.IsUntyped != 0 && bb.Info()&types.IsUntyped != 0 {
							supported = false
							return "", false
						}
					}
					needed[bits] = true
					return name(bits) + "{Re:" + floatName(bits) + "(" + render(v.Args[0]) + "),Im:" + floatName(bits) + "(" + render(v.Args[1]) + ")}", true
				}
				if (obj == types.Universe.Lookup("real") || obj == types.Universe.Lookup("imag")) && len(v.Args) == 1 {
					bits := bitsOf(g.info.TypeOf(v.Args[0]))
					if bits <= 0 {
						supported = false
						return "", false
					}
					field := "Re"
					if id.Name == "imag" {
						field = "Im"
					}
					return "(" + render(v.Args[0]) + ")." + field, true
				}
				if g.info.Types[v.Fun].IsType() && bitsOf(g.info.TypeOf(v)) != 0 {
					bits := bitsOf(g.info.TypeOf(v))
					if bits <= 0 {
						supported = false
						return "", false
					}
					if value := g.info.Types[v].Value; value != nil {
						real, imag := constant.Real(value), constant.Imag(value)
						var r, i float64
						if bits == 64 {
							rr, _ := constant.Float32Val(real)
							ii, _ := constant.Float32Val(imag)
							r, i = float64(rr), float64(ii)
						} else {
							r, _ = constant.Float64Val(real)
							i, _ = constant.Float64Val(imag)
						}
						needed[bits] = true
						return name(bits) + "{Re:" + strconv.FormatFloat(r, 'g', -1, bits/2) + ",Im:" + strconv.FormatFloat(i, 'g', -1, bits/2) + "}", true
					}
					supported = false
					return "", false
				}
			}
			// Passing complex values through a foreign ABI or interface is unsafe.
			for _, arg := range v.Args {
				if bitsOf(g.info.TypeOf(arg)) != 0 {
					supported = false
					return "", false
				}
			}
		case *ast.BinaryExpr:
			bits := bitsOf(g.info.TypeOf(v))
			if bits != 0 {
				if bits < 0 {
					supported = false
					return "", false
				}
				op := ""
				switch v.Op {
				case token.ADD:
					op = "Add"
				case token.SUB:
					op = "Sub"
				case token.MUL:
					op = "Mul"
				default:
					supported = false
					return "", false
				}
				needed[bits] = true
				return name(bits) + op + "(" + render(v.X) + "," + render(v.Y) + ")", true
			}
		case *ast.UnaryExpr:
			bits := bitsOf(g.info.TypeOf(v))
			if bits > 0 && (v.Op == token.ADD || v.Op == token.SUB) {
				if v.Op == token.ADD {
					return "(" + render(v.X) + ")", true
				}
				needed[bits] = true
				return name(bits) + "Neg(" + render(v.X) + ")", true
			}
		case *ast.BasicLit:
			if v.Kind == token.IMAG {
				supported = false
			}
		}
		return "", false
	}
	var es []edit
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			return true
		}
		if !supported {
			return false
		}
		if v, ok := special(n); ok {
			es = append(es, edit{tf.Offset(n.Pos()), tf.Offset(n.End()), v})
			return false
		}
		return true
	})
	if !supported || len(es) == 0 {
		return req, nil
	}
	var helpers strings.Builder
	for _, bits := range []int{64, 128} {
		if !needed[bits] {
			continue
		}
		n, fl := name(bits), floatName(bits)
		fmt.Fprintf(&helpers, "\ntype %s struct{Re,Im %s}\nfunc %sAdd(a,b %s)%s{return %s{a.Re+b.Re,a.Im+b.Im}}\nfunc %sSub(a,b %s)%s{return %s{a.Re-b.Re,a.Im-b.Im}}\nfunc %sMul(a,b %s)%s{return %s{a.Re*b.Re-a.Im*b.Im,a.Re*b.Im+a.Im*b.Re}}\nfunc %sNeg(a %s)%s{return %s{-a.Re,-a.Im}}\n", n, fl, n, n, n, n, n, n, n, n, n, n, n, n, n, n, n, n)
	}
	files := append([]File(nil), req.Files...)
	for i, x := range files {
		if x.Name == tf.Name() {
			files[i].Content = patched(x.Content, es) + helpers.String()
			req.Files = files
			return req, map[string]string{x.Name: x.Content}
		}
	}
	return req, nil
}
