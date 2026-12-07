package converter

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	compatbig "go2gno/internal/compatbig"
	"sort"
	"strconv"
	"strings"
)

const bigModule = "go2gno.invalid/compat/big"
const bigDir = "go2gno_compat/big"

var bigAPI = map[string]bool{"Float": true, "NewFloat": true, "SetPrec": true, "Prec": true, "Signbit": true, "Acc": true, "Accuracy": true, "Below": true, "Exact": true, "Above": true, "Float64": true, "Float32": true, "SetFloat64": true, "MarshalText": true, "UnmarshalText": true, "MarshalJSON": true, "UnmarshalJSON": true, "And": true, "Or": true, "Xor": true, "AndNot": true, "Not": true, "Int": true, "NewInt": true, "Set": true, "SetInt64": true, "SetUint64": true, "Sign": true, "Cmp": true, "CmpAbs": true, "Abs": true, "Neg": true, "Add": true, "Sub": true, "Mul": true, "Quo": true, "Rem": true, "QuoRem": true, "Div": true, "Mod": true, "DivMod": true, "String": true, "Text": true, "SetString": true, "Int64": true, "Uint64": true, "IsInt64": true, "IsUint64": true, "Bytes": true, "SetBytes": true, "BitLen": true, "Lsh": true, "Rsh": true, "Bit": true, "SetBit": true, "TrailingZeroBits": true, "FillBytes": true, "Append": true, "GCD": true, "ModInverse": true, "Exp": true, "Sqrt": true, "Rat": true, "NewRat": true, "SetFrac": true, "SetFrac64": true, "SetInt": true, "Num": true, "Denom": true, "IsInt": true, "Inv": true, "RatString": true, "FloatString": true}

// Only explicit closed-world migration can change the ABI of an imported
// named type. Require every active math/big use to be in the implemented API.
// A package using Float or other unsupported APIs is left intact and diagnosed normally.
func prepareBigInt(req Request, fs *token.FileSet, groups map[string]*group, sources map[string]string) (Request, map[string]string) {
	if !req.ClosedWorld {
		return req, nil
	}
	for n, src := range sources {
		if strings.HasPrefix(n, bigDir+"/") || strings.Contains(src, bigModule) {
			return req, nil
		}
	}
	edits := map[string][]edit{}
	floatNeeded := false
	for _, g := range groups {
		found := false
		for _, f := range g.files {
			for _, imp := range f.Imports {
				ip, _ := strconv.Unquote(imp.Path.Value)
				if ip != "math/big" {
					continue
				}
				if imp.Name != nil && (imp.Name.Name == "." || imp.Name.Name == "_") {
					return req, nil
				}
				found = true
				tf := fs.File(imp.Pos())
				edits[tf.Name()] = append(edits[tf.Name()], edit{tf.Offset(imp.Path.Pos()), tf.Offset(imp.Path.End()), strconv.Quote(bigModule)})
			}
		}
		if !found {
			continue
		}
		if g.pkg == nil || len(g.typeErr) > 0 {
			return req, nil
		}
		// Restrict Float APIs by their actual receiver, not just method name.
		for _, f := range g.files {
			safe := true
			ast.Inspect(f, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := c.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				fn, ok := g.info.Uses[sel.Sel].(*types.Func)
				if !ok || !isBigFloatMethod(fn) {
					return true
				}
				if fn.Name() == "Text" {
					if len(c.Args) != 2 {
						safe = false
						return false
					}
					v := g.info.Types[c.Args[0]].Value
					prec := g.info.Types[c.Args[1]].Value
					if v == nil || prec == nil {
						safe = false
						return false
					}
					fmtVal, ok := constant.Int64Val(v)
					p, ok2 := constant.Int64Val(prec)
					if !ok || !ok2 || fmtVal != 'f' || p < 0 || p > 4096 {
						safe = false
						return false
					}
				}
				return true
			})
			if !safe {
				return req, nil
			}
		}
		for _, obj := range g.info.Uses {
			if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "math/big" {
				continue
			}
			if obj.Name() == "Float" || obj.Name() == "NewFloat" {
				floatNeeded = true
			}
			if fn, ok := obj.(*types.Func); ok && isBigFloatMethod(fn) {
				floatNeeded = true
				if !bigFloatMethods[fn.Name()] {
					return req, nil
				}
			}
			switch obj.(type) {
			case *types.TypeName, *types.Func, *types.Const:
				if !bigAPI[obj.Name()] {
					return req, nil
				}
			default:
				return req, nil
			}
		}
	}
	if len(edits) == 0 {
		return req, nil
	}
	files := append([]File(nil), req.Files...)
	originals := map[string]string{}
	bigSource := compatbig.Source
	if floatNeeded {
		bigSource += "\n" + strings.TrimPrefix(compatbig.FloatSource, "package big\n\nimport \"math\"\n")
	}
	total := len(bigSource)
	for i, f := range files {
		if es := edits[f.Name]; len(es) > 0 {
			originals[f.Name] = f.Content
			files[i].Content = patched(f.Content, es)
		}
		total += len(files[i].Content)
	}
	if len(files)+2 > MaxFiles || total+100 > MaxBytes {
		return req, nil
	}
	files = append(files, File{bigDir + "/go.mod", "module " + bigModule + "\n"}, File{bigDir + "/int.go", bigSource})
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	req.Files = files
	return req, originals
}

// Count type-check blockers independently from target-language diagnostics.
func goTypeErrors(ds []Diagnostic) map[string]int {
	m := map[string]int{}
	for _, d := range ds {
		if d.Severity == "error" && (d.Rule == "GO_TYPE" || d.Rule == "GO_DEPENDENCY" || d.Rule == "GO_SYNTAX" || strings.HasPrefix(d.Rule, "OUTPUT_GO_")) {
			m[d.File+"|"+d.Rule+"|"+d.Message]++
		}
	}
	return m
}
func addsGoTypeErrors(before, after []Diagnostic) bool {
	a, b := goTypeErrors(before), goTypeErrors(after)
	for k, n := range b {
		if n > a[k] {
			return true
		}
	}
	return false
}

var bigFloatMethods = map[string]bool{"Prec": true, "SetPrec": true, "Sign": true, "Signbit": true, "Cmp": true, "Acc": true, "SetInt64": true, "SetUint64": true, "SetInt": true, "SetRat": true, "SetFloat64": true, "Set": true, "Abs": true, "Neg": true, "Add": true, "Sub": true, "Mul": true, "Quo": true, "Sqrt": true, "Float64": true, "Float32": true, "Text": true}

func isBigFloatMethod(fn *types.Func) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	t := sig.Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "math/big" && n.Obj().Name() == "Float"
}
