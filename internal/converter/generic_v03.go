package converter

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strconv"
	"strings"
)

// Closed-world specialization of related generic declarations in one package.
// A complete group is planned atomically. Unsupported escaping type parameters,
// uninstantiated exported APIs, imports from other groups, and excessive expansion
// leave the original code and diagnostics intact.
type genericUnit struct {
	node     ast.Node
	name     *ast.Ident
	obj      types.Object
	params   []*types.TypeParam
	remove   ast.Node
	methods  []*genericUnit
	owner    *genericUnit
	variants map[string]*genericVariant
}
type genericVariant struct {
	name string
	args []types.Type
	text []string
}

func planStructured(req Request, fs *token.FileSet, groups map[string]*group, keys []string, sources map[string]string, used map[*group]map[string]bool, external []*group) (map[string][]edit, map[string]string, []specialization) {
	changes := map[string][]edit{}
	appended := map[string]string{}
	var notes []specialization
	for _, k := range keys {
		g := groups[k]
		if g.pkg == nil || len(g.typeErr) > 0 {
			continue
		}
		// No cross-package generic ABI rewriting in this profile.
		if len(groups) > 1 {
			continue
		}
		units := map[types.Object]*genericUnit{}
		var ordered []*genericUnit
		var methods []*ast.FuncDecl
		hasType := false
		valid := true
		getParams := func(list *types.TypeParamList) []*types.TypeParam {
			var out []*types.TypeParam
			if list != nil {
				for i := 0; i < list.Len(); i++ {
					out = append(out, list.At(i))
				}
			}
			return out
		}
		for _, f := range g.files {
			for _, d := range f.Decls {
				switch x := d.(type) {
				case *ast.GenDecl:
					if x.Tok != token.TYPE {
						continue
					}
					for _, sp := range x.Specs {
						ts := sp.(*ast.TypeSpec)
						if ts.TypeParams == nil {
							continue
						}
						hasType = true
						// Avoid multi-spec declarations and aliases until their formatting and semantics are modeled.
						if len(x.Specs) != 1 || ts.Assign.IsValid() {
							valid = false
							continue
						}
						obj := g.info.Defs[ts.Name]
						if obj == nil {
							valid = false
							continue
						}
						named, ok := obj.Type().(*types.Named)
						if !ok {
							valid = false
							continue
						}
						// Defined maps, slices, arrays and method-only interfaces are also
						// valid concrete types. Type-set interfaces are constraints, not values.
						if it, ok := named.Underlying().(*types.Interface); ok && !it.IsMethodSet() && !req.ClosedWorld {
							valid = false
							continue
						}
						u := &genericUnit{node: x, name: ts.Name, obj: obj, params: getParams(named.TypeParams()), remove: ts.TypeParams, variants: map[string]*genericVariant{}}
						units[obj] = u
						ordered = append(ordered, u)
					}
				case *ast.FuncDecl:
					if x.Recv != nil {
						methods = append(methods, x)
						continue
					}
					if x.Type.TypeParams == nil {
						continue
					}
					obj := g.info.Defs[x.Name]
					if obj == nil || x.Body == nil {
						valid = false
						continue
					}
					sig := obj.Type().(*types.Signature)
					u := &genericUnit{node: x, name: x.Name, obj: obj, params: getParams(sig.TypeParams()), remove: x.Type.TypeParams, variants: map[string]*genericVariant{}}
					units[obj] = u
					ordered = append(ordered, u)
				}
			}
		}
		if !valid || len(ordered) == 0 || len(ordered) > genericComponentLimit(req) {
			continue
		}
		for _, fn := range methods {
			obj := g.info.Defs[fn.Name]
			if obj == nil {
				continue
			}
			sig := obj.Type().(*types.Signature)
			t := sig.Recv().Type()
			if p, ok := t.(*types.Pointer); ok {
				t = p.Elem()
			}
			named, ok := t.(*types.Named)
			if !ok {
				continue
			}
			owner := units[named.Origin().Obj()]
			if owner == nil {
				continue
			}
			ps := getParams(sig.RecvTypeParams())
			if len(ps) != len(owner.params) || fn.Body == nil {
				valid = false
				break
			}
			owner.methods = append(owner.methods, &genericUnit{node: fn, name: fn.Name, obj: obj, params: ps, owner: owner})
		}
		if !valid {
			continue
		}
		// Preserve the original exported generic API unless the caller opted into
		// structured specialization by using a generic type in this closed package.
		if !hasType {

			for _, u := range ordered {
				if u.name.IsExported() && !req.ClosedWorld {
					valid = false
				}
			}
			if !valid {
				continue
			}
		}
		// Index AST parents and reference ownership once; avoid overlapping edits.
		parents := map[ast.Node]ast.Node{}
		for _, f := range g.files {
			var stack []ast.Node
			ast.Inspect(f, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				if len(stack) > 0 {
					parents[n] = stack[len(stack)-1]
				}
				stack = append(stack, n)
				return true
			})
		}
		unitByNode := map[ast.Node]*genericUnit{}
		for _, u := range ordered {
			unitByNode[u.node] = u
			for _, m := range u.methods {
				unitByNode[m.node] = m
			}
		}
		owning := func(n ast.Node) *genericUnit {
			for n != nil {
				if u := unitByNode[n]; u != nil {
					return u
				}
				n = parents[n]
			}
			return nil
		}
		shadowed := map[string]bool{}
		for id, def := range g.info.Defs {
			if def != nil && owning(id) != nil {
				shadowed[id.Name] = true
			}
		}
		type paramUse struct {
			id *ast.Ident
			tp *types.TypeParam
		}
		paramUses := map[*genericUnit][]paramUse{}
		for id, obj := range g.info.Uses {
			tn, ok := obj.(*types.TypeName)
			if !ok {
				continue
			}
			tp, ok := tn.Type().(*types.TypeParam)
			if !ok {
				continue
			}
			if u := owning(id); u != nil {
				paramUses[u] = append(paramUses[u], paramUse{id, tp})
			}
		}
		type ref struct {
			id     *ast.Ident
			node   ast.Node
			target *genericUnit
			in     types.Instance
			prefix string
		}
		var roots []ref
		refs := map[*genericUnit][]ref{}
		for id, obj := range g.info.Uses {
			if parents[id] == nil {
				continue
			}
			target := units[obj]
			if target == nil {
				continue
			}
			in, ok := g.info.Instances[id]
			if !ok {
				valid = false
				break
			}
			n := ast.Node(id)
			switch p := parents[id].(type) {
			case *ast.IndexExpr:
				if p.X == id {
					n = p
				}
			case *ast.IndexListExpr:
				if p.X == id {
					n = p
				}
			}
			// Generic function values are left unsupported, unlike type instantiations.
			if _, ok := target.node.(*ast.FuncDecl); ok {
				call, ok := parents[n].(*ast.CallExpr)
				if (!ok || call.Fun != n) && !req.ClosedWorld {
					valid = false
					break
				}
			}
			rr := ref{id: id, node: n, target: target, in: in}
			if owner := owning(id); owner != nil {
				// Constraints vanish with the type parameter list. A nested edit
				// there would overlap its deletion and leave a generic signature.
				if owner.remove != nil && id.Pos() >= owner.remove.Pos() && id.End() <= owner.remove.End() {
					continue
				}
				refs[owner] = append(refs[owner], rr)
			} else {
				roots = append(roots, rr)
			}
		}
		// A qualified reference in a different package must retain its qualifier.
		// Rewrite only closed, concrete uses; unresolved references block the component.
		for _, other := range external {
			if other.info == nil {
				valid = false
				break
			}
			op := map[ast.Node]ast.Node{}
			for _, f := range other.files {
				var stack []ast.Node
				ast.Inspect(f, func(n ast.Node) bool {
					if n == nil {
						stack = stack[:len(stack)-1]
						return true
					}
					if len(stack) > 0 {
						op[n] = stack[len(stack)-1]
					}
					stack = append(stack, n)
					return true
				})
			}
			for id, obj := range other.info.Uses {
				target := units[obj]
				if target == nil {
					continue
				}
				sel, ok := op[id].(*ast.SelectorExpr)
				if !ok || sel.Sel != id {
					valid = false
					break
				}
				qualifier, ok := sel.X.(*ast.Ident)
				if !ok {
					valid = false
					break
				}
				in, ok := other.info.Instances[id]
				if !ok {
					valid = false
					break
				}
				var n ast.Node = sel
				switch p := op[sel].(type) {
				case *ast.IndexExpr:
					if p.X == sel {
						n = p
					}
				case *ast.IndexListExpr:
					if p.X == sel {
						n = p
					}
				}
				// Edits inside generic declarations are deferred until those declarations
				// have concrete variants. This avoids rewriting a polymorphic ABI.
				for a := ast.Node(n); a != nil; a = op[a] {
					switch d := a.(type) {
					case *ast.FuncDecl:
						if d.Type.TypeParams != nil {
							valid = false
						}
						if d.Recv != nil {
							ast.Inspect(d.Recv, func(x ast.Node) bool {
								switch x.(type) {
								case *ast.IndexExpr, *ast.IndexListExpr:
									valid = false
								}
								return valid
							})
						}
					case *ast.TypeSpec:
						if d.TypeParams != nil {
							valid = false
						}
					}
				}
				if !valid {
					break
				}
				roots = append(roots, ref{id: id, node: n, target: target, in: in, prefix: qualifier.Name + "."})
			}
			if !valid {
				break
			}
		}
		// A recursive specialization is finite when its concrete argument vector
		// repeats. The variant queue deduplicates it before expanding the body;
		// the existing per-declaration, total variant and byte caps remain.

		if !valid || (len(roots) == 0 && !req.PruneUnusedGenerics) {
			continue
		}
		bypos := func(a []ref) { sort.Slice(a, func(i, j int) bool { return a[i].id.Pos() < a[j].id.Pos() }) }
		outermost := func(a []ref) []ref {
			bypos(a)
			var out []ref
			var end token.Pos
			for _, r := range a {
				if r.node.Pos() < end {
					continue
				}
				out = append(out, r)
				end = r.node.End()
			}
			return out
		}
		roots = outermost(roots)
		for u, a := range refs {
			refs[u] = outermost(a)
		}
		// Concrete type arguments: basic types, package-local named non-generic types,
		// slices, maps, arrays, pointers, and instantiated named types in this component.
		st := state{pkg: g.pkg}
		// A specialization may use an exported concrete standard-library type
		// that is not imported in the declaration's original file (e.g. time.Duration).
		// Render aliases in the destination file, not in the caller's file.
		originalNames := map[string]bool{}
		for id := range g.info.Defs {
			originalNames[id.Name] = true
		}
		for id := range g.info.Uses {
			originalNames[id.Name] = true
		}
		fileAST := map[string]*ast.File{}
		for _, f := range g.files {
			fileAST[fs.File(f.Pos()).Name()] = f
		}
		fileImports := map[string]map[string]string{}
		for file, f := range fileAST {
			m := map[string]string{}
			for _, imp := range f.Imports {
				ip, _ := strconv.Unquote(imp.Path.Value)
				if imp.Name != nil {
					m[ip] = imp.Name.Name
				} else if pn, ok := g.info.Implicits[imp].(*types.PkgName); ok {
					m[ip] = pn.Name()
				}
			}
			fileImports[file] = m
		}
		neededImports := map[string]map[string]string{}
		renderFile := ""
		// A type from a package already in this package's dependency graph
		// cannot create a new import cycle when rendered into a specialization.
		reachable := map[*types.Package]bool{}
		var visitImport func(*types.Package)
		visitImport = func(p *types.Package) {
			if p == nil || reachable[p] {
				return
			}
			reachable[p] = true
			for _, q := range p.Imports() {
				visitImport(q)
			}
		}
		for _, p := range g.pkg.Imports() {
			visitImport(p)
		}
		foreignName := func(n *types.Named) (string, bool) {
			o := n.Obj()
			if o.Pkg() == nil || o.Pkg() == g.pkg || !o.Exported() || o.Parent() != o.Pkg().Scope() || (!supported[o.Pkg().Path()] && !reachable[o.Pkg()]) || o.Pkg().Path() == "fmt" || o.Pkg().Path() == "testing" {
				return "", false
			}
			ip := o.Pkg().Path()
			if renderFile == "" {
				return o.Pkg().Name() + "." + o.Name(), true
			}
			alias := fileImports[renderFile][ip]
			if alias == "." || alias == "_" {
				return "", false
			}
			if alias == "" {
				sum := sha256.Sum256([]byte(ip))
				base := fmt.Sprintf("go2gnoType%x", sum[:6])
				alias = base
				for i := 2; originalNames[alias]; i++ {
					alias = base + strconv.Itoa(i)
				}
				if neededImports[renderFile] == nil {
					neededImports[renderFile] = map[string]string{}
				}
				neededImports[renderFile][ip] = alias
			}
			return alias + "." + o.Name(), true
		}
		var substitute func(types.Type, map[*types.TypeParam]types.Type) (types.Type, bool)
		substitute = func(t types.Type, env map[*types.TypeParam]types.Type) (types.Type, bool) {
			switch x := types.Unalias(t).(type) {
			case *types.Named:
				if x.TypeArgs().Len() == 0 {
					if _, ok := st.typeText(x); ok {
						return x, true
					}
					if _, ok := foreignName(x); ok {
						return x, true
					}
					return nil, false
				}
				if units[x.Origin().Obj()] == nil {
					return nil, false
				}
				var args []types.Type
				for i := 0; i < x.TypeArgs().Len(); i++ {
					a, ok := substitute(x.TypeArgs().At(i), env)
					if !ok {
						return nil, false
					}
					args = append(args, a)
				}
				v, e := types.Instantiate(nil, x.Origin(), args, true)
				return v, e == nil
			case *types.Struct:
				var fields []*types.Var
				var tags []string
				for i := 0; i < x.NumFields(); i++ {
					f := x.Field(i)
					if !f.Exported() && f.Pkg() != g.pkg {
						return nil, false
					}
					v, ok := substitute(f.Type(), env)
					if !ok {
						return nil, false
					}
					fields = append(fields, types.NewField(f.Pos(), f.Pkg(), f.Name(), v, f.Embedded()))
					tags = append(tags, x.Tag(i))
				}
				return types.NewStruct(fields, tags), true
			case *types.Interface:
				if !x.IsMethodSet() {
					return nil, false
				}
				methods := make([]*types.Func, 0, x.NumMethods())
				for i := 0; i < x.NumMethods(); i++ {
					m := x.Method(i)
					if !m.Exported() && m.Pkg() != g.pkg {
						return nil, false
					}
					v, ok := substitute(m.Type(), env)
					if !ok {
						return nil, false
					}
					sig, ok := v.(*types.Signature)
					if !ok {
						return nil, false
					}
					methods = append(methods, types.NewFunc(m.Pos(), m.Pkg(), m.Name(), sig))
				}
				return types.NewInterfaceType(methods, nil).Complete(), true
			case *types.Signature:
				if x.TypeParams().Len() != 0 {
					return nil, false
				}
				tuple := func(a *types.Tuple) (*types.Tuple, bool) {
					var vars []*types.Var
					for i := 0; i < a.Len(); i++ {
						v := a.At(i)
						t, ok := substitute(v.Type(), env)
						if !ok {
							return nil, false
						}
						vars = append(vars, types.NewVar(v.Pos(), v.Pkg(), "", t))
					}
					return types.NewTuple(vars...), true
				}
				p, ok := tuple(x.Params())
				r, ok2 := tuple(x.Results())
				if ok && ok2 {
					return types.NewSignatureType(nil, nil, nil, p, r, x.Variadic()), true
				}
				return nil, false
			case *types.TypeParam:
				v, ok := env[x]
				return v, ok
			case *types.Slice:
				v, ok := substitute(x.Elem(), env)
				if ok {
					return types.NewSlice(v), true
				}
			case *types.Pointer:
				v, ok := substitute(x.Elem(), env)
				if ok {
					return types.NewPointer(v), true
				}
			case *types.Array:
				v, ok := substitute(x.Elem(), env)
				if ok {
					return types.NewArray(v, x.Len()), true
				}
			case *types.Map:
				a, ok := substitute(x.Key(), env)
				b, ok2 := substitute(x.Elem(), env)
				if ok && ok2 {
					return types.NewMap(a, b), true
				}
			default:
				if _, ok := st.typeText(t); ok {
					return t, true
				}
			}
			return nil, false
		}
		type task struct {
			u *genericUnit
			v *genericVariant
		}
		var queue []task
		names := map[string]bool{}
		for n := range used[g] {
			names[n] = true
		}
		typeArgs := func(l *types.TypeList) []types.Type {
			a := make([]types.Type, l.Len())
			for i := range a {
				a[i] = l.At(i)
			}
			return a
		}
		var variant func(*genericUnit, []types.Type, map[*types.TypeParam]types.Type) *genericVariant
		var render func(types.Type) (string, bool)
		depth := 0
		render = func(t types.Type) (string, bool) {
			depth++
			defer func() { depth-- }()
			if depth > 32 {
				return "", false
			}
			switch x := types.Unalias(t).(type) {
			case *types.Named:
				if x.TypeArgs().Len() == 0 && x.Obj().Pkg() != g.pkg {
					if text, ok := foreignName(x); ok {
						return text, true
					}
				}
				if x.TypeArgs().Len() > 0 {
					u := units[x.Origin().Obj()]
					if u == nil {
						return "", false
					}
					v := variant(u, typeArgs(x.TypeArgs()), nil)
					if v == nil {
						return "", false
					}
					return v.name, true
				}
			case *types.Struct:
				var fields []string
				for i := 0; i < x.NumFields(); i++ {
					f := x.Field(i)
					if !f.Exported() && f.Pkg() != g.pkg {
						return "", false
					}
					t, ok := render(f.Type())
					if !ok {
						return "", false
					}
					s := t
					if !f.Embedded() {
						s = f.Name() + " " + t
					}
					if x.Tag(i) != "" {
						s += " " + strconv.Quote(x.Tag(i))
					}
					fields = append(fields, s)
				}
				return "struct{" + strings.Join(fields, ";") + "}", true
			case *types.Interface:
				if !x.IsMethodSet() {
					return "", false
				}
				var methods []string
				for i := 0; i < x.NumMethods(); i++ {
					m := x.Method(i)
					if !m.Exported() && m.Pkg() != g.pkg {
						return "", false
					}
					txt, ok := render(m.Type())
					if !ok {
						return "", false
					}
					methods = append(methods, m.Name()+strings.TrimPrefix(txt, "func"))
				}
				return "interface{" + strings.Join(methods, ";") + "}", true
			case *types.Signature:
				tuple := func(a *types.Tuple, variadic bool) (string, bool) {
					var texts []string
					for i := 0; i < a.Len(); i++ {
						t := a.At(i).Type()
						prefix := ""
						if variadic && i == a.Len()-1 {
							sl, ok := t.(*types.Slice)
							if !ok {
								return "", false
							}
							t = sl.Elem()
							prefix = "..."
						}
						txt, ok := render(t)
						if !ok {
							return "", false
						}
						texts = append(texts, prefix+txt)
					}
					return strings.Join(texts, ","), true
				}
				p, ok := tuple(x.Params(), x.Variadic())
				r, ok2 := tuple(x.Results(), false)
				if !ok || !ok2 {
					return "", false
				}
				if r != "" {
					r = " (" + r + ")"
				}
				return "func(" + p + ")" + r, true
			case *types.Slice:
				a, ok := render(x.Elem())
				return "[]" + a, ok
			case *types.Pointer:
				a, ok := render(x.Elem())
				return "*" + a, ok
			case *types.Array:
				a, ok := render(x.Elem())
				return fmt.Sprintf("[%d]%s", x.Len(), a), ok
			case *types.Map:
				a, ok := render(x.Key())
				b, ok2 := render(x.Elem())
				return "map[" + a + "]" + b, ok && ok2
			}
			return st.typeText(t)
		}
		variant = func(u *genericUnit, input []types.Type, env map[*types.TypeParam]types.Type) *genericVariant {
			savedFile := renderFile
			renderFile = ""
			defer func() { renderFile = savedFile }()
			if len(input) != len(u.params) {
				valid = false
				return nil
			}
			var args []types.Type
			var texts []string
			for _, arg := range input {
				t, ok := substitute(arg, env)
				if !ok {
					valid = false
					return nil
				}
				text, ok := render(t)
				if !ok {
					valid = false
					return nil
				} // reject shadowing of concrete type names in cloned declarations
				if shadowed[text] {
					valid = false
					return nil
				}
				args = append(args, t)
				texts = append(texts, text)
			}
			var canonical []string
			for _, t := range args {
				canonical = append(canonical, types.TypeString(t, func(p *types.Package) string { return p.Path() }))
			}
			key := strings.Join(canonical, "|")
			if v := u.variants[key]; v != nil {
				return v
			}
			if len(queue) >= 512 || len(u.variants) >= 64 {
				valid = false
				return nil
			}
			base := "go2gnoSpec" + strings.Title(u.name.Name)
			if u.name.IsExported() {
				base = u.name.Name + "Spec"
			}
			n := base
			for i := 2; names[n]; i++ {
				n = fmt.Sprintf("%s%d", base, i)
			}
			names[n] = true
			v := &genericVariant{n, args, texts}
			u.variants[key] = v
			queue = append(queue, task{u, v})
			return v
		}
		localChanges := map[string][]edit{}
		localAppend := map[string]string{}
		size := 0
		for _, r := range roots {
			v := variant(r.target, typeArgs(r.in.TypeArgs), nil)
			if !valid {
				break
			}
			tf := fs.File(r.node.Pos())
			localChanges[tf.Name()] = append(localChanges[tf.Name()], edit{tf.Offset(r.node.Pos()), tf.Offset(r.node.End()), r.prefix + v.name})
		}
		// Process dependency closure: constructor body references, method receivers,
		// and nested generic calls acquire concrete type arguments from the current clone.
		for i := 0; valid && i < len(queue); i++ {
			q := queue[i]
			all := append([]*genericUnit{q.u}, q.u.methods...)
			for _, u := range all {
				tf := fs.File(u.node.Pos())
				renderFile = tf.Name()
				start, end := tf.Offset(u.node.Pos()), tf.Offset(u.node.End())
				if end-start > 32768 {
					valid = false
					break
				}
				var es []edit
				put := func(n ast.Node, text string) {
					es = append(es, edit{tf.Offset(n.Pos()) - start, tf.Offset(n.End()) - start, text})
				}
				env := map[*types.TypeParam]types.Type{}
				for j, p := range u.params {
					env[p] = q.v.args[j]
				}
				if u.owner == nil {
					put(u.name, q.v.name)
					put(u.remove, " ")
				}
				covered := []ast.Node{}
				if u.remove != nil {
					covered = append(covered, u.remove)
				}
				for _, r := range refs[u] {
					v := variant(r.target, typeArgs(r.in.TypeArgs), env)
					if !valid {
						break
					}
					put(r.node, v.name)
					covered = append(covered, r.node)
				}
				if !valid {
					break
				}
				// Receiver type instantiation is included in refs; if go/types did not
				// report it, reject rather than emit a generic receiver.
				if u.owner != nil {
					fn := u.node.(*ast.FuncDecl)
					coveredRecv := false
					for _, r := range refs[u] {
						if r.target == u.owner && r.node.Pos() >= fn.Recv.Pos() && r.node.End() <= fn.Recv.End() {
							coveredRecv = true
						}
					}
					if !coveredRecv {
						valid = false
						break
					}
				}
				for _, use := range paramUses[u] {
					id, tp := use.id, use.tp
					skip := false
					for _, n := range covered {
						if id.Pos() >= n.Pos() && id.End() <= n.End() {
							skip = true
							break
						}
					}
					if skip {
						continue
					}

					t, ok := env[tp]
					if !ok {
						valid = false
						break
					}
					txt, ok := render(t)
					if !ok {
						valid = false
						break
					}
					put(id, txt)
				}
				if !valid {
					break
				}
				clone := patched(sources[tf.Name()][start:end], es)
				size += len(clone)
				if size > 1<<20 {
					valid = false
					break
				}
				localAppend[tf.Name()] += "\n\n" + clone
			}
		}
		if !valid {
			continue
		}
		for _, u := range ordered {
			if len(u.variants) == 0 && !req.PruneUnusedGenerics {
				// A constraint referred to exclusively by erased type-parameter
				// lists has no runtime representation. Only erase it in explicit
				// closed-world mode; public open-world API stays untouched.
				if req.ClosedWorld {
					if _, ok := u.node.(*ast.GenDecl); ok {
						if _, yes := u.obj.Type().Underlying().(*types.Interface); yes {
							continue
						}
					}
				}
				valid = false
				break
			}
		}
		if !valid {
			continue
		}
		for _, u := range ordered {
			for _, d := range append([]*genericUnit{u}, u.methods...) {
				tf := fs.File(d.node.Pos())
				a, b := tf.Offset(d.node.Pos()), tf.Offset(d.node.End())
				b = declarationEnd(sources[tf.Name()], b)
				localChanges[tf.Name()] = append(localChanges[tf.Name()], edit{a, b, "/* Specialized by Go2Gno. */" + strings.Repeat("\n", strings.Count(sources[tf.Name()][a:b], "\n"))})
			}
			notes = append(notes, specialization{fs.Position(u.name.Pos()).Filename, fs.Position(u.name.Pos()), len(u.variants), u.name.Name})
		}
		// Commit new imports only when the component has been accepted.
		for file, imports := range neededImports {
			f := fileAST[file]
			if f == nil {
				continue
			}
			tf := fs.File(f.Pos())
			pos := tf.Offset(f.Name.End())
			j := pos
			for j < len(sources[file]) && (sources[file][j] == ' ' || sources[file][j] == '\t') {
				j++
			}
			if j < len(sources[file]) && sources[file][j] == ';' {
				pos = j + 1
			}
			ips := make([]string, 0, len(imports))
			for ip := range imports {
				ips = append(ips, ip)
			}
			sort.Strings(ips)
			for _, ip := range ips {
				localChanges[file] = append(localChanges[file], edit{pos, pos, "\nimport " + imports[ip] + " " + strconv.Quote(ip) + "\n"})
			}
		}
		for n := range names {
			used[g][n] = true
		}
		for f, e := range localChanges {
			changes[f] = append(changes[f], e...)
		}
		for f, a := range localAppend {
			appended[f] += a
		}
	}
	return changes, appended, notes
}
