package converter

import (
	"go/types"
	"sort"
	"strconv"
	"strings"
)

// Dynamic formatting dispatch is available in observed executable projects.
// A closed set of primitives plus local concrete values is supported. An
// unexpected dynamic value stops execution rather than reporting false output.
func (s *state) fmtDynamicTypes() []types.Type {
	found := map[string]types.Type{}
	for _, k := range []types.BasicKind{types.Bool, types.String, types.Int, types.Int8, types.Int16, types.Int32, types.Int64, types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64, types.Float32, types.Float64} {
		t := types.Typ[k]
		found[t.Name()] = t
	}
	for e, tv := range s.info.Types {
		if !tv.IsValue() || tv.Type == nil || e.Pos() < s.file.Pos(0) || e.End() > s.file.Pos(s.file.Size()) {
			continue
		}
		t := types.Unalias(types.Default(tv.Type))
		switch t.Underlying().(type) {
		case *types.Basic, *types.Array, *types.Slice, *types.Map, *types.Struct:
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
	var out []types.Type
	for _, n := range names {
		if len(out) >= 96 {
			break
		}
		t := found[n]
		duplicate := false
		for _, p := range out {
			if types.Identical(t, p) {
				duplicate = true
				break
			}
		}
		if !duplicate {
			out = append(out, t)
		}
	}
	return out
}
func (s *state) fmtDynamicValue(plus bool) string {
	key := "fmt-v13-dynamic:" + strconv.FormatBool(plus)
	if n := s.helperNames[key]; n != "" {
		return n
	}
	n := s.name("FormatDynamic")
	s.helperNames[key] = n
	var cases []string
	for _, t := range s.fmtDynamicTypes() {
		txt, ok := s.typeText(t)
		if !ok {
			continue
		}
		rollback := s.fmtSnapshot()
		h, ok := s.fmtValueMode(t, 0, plus)
		if !ok {
			rollback()
			continue
		}
		cases = append(cases, "case "+txt+":return "+h+"(v);")
	}
	s.helpers[n] = "func " + n + "(x interface{})string{switch v:=x.(type){case nil:return \"<nil>\";" + strings.Join(cases, "") + "default:panic(\"unsupported dynamic fmt value\")}}"
	s.r.note(s.file.Name(), "warning", "FMT_DYNAMIC_TYPES", "Dynamic formatting covers observed concrete values and primitive types; unexpected types panic. Review custom formatters.")
	return n
}
func (s *state) fmtDynamicType() string {
	var cases []string
	for _, t := range s.fmtDynamicTypes() {
		txt, ok := s.typeText(t)
		if ok {
			v := types.TypeString(t, func(p *types.Package) string { return p.Name() })
			cases = append(cases, "case "+txt+":return "+strconv.Quote(v)+";")
		}
	}
	s.r.note(s.file.Name(), "warning", "FMT_DYNAMIC_TYPES", "Dynamic type rendering covers observed concrete values and primitive types; unknown types panic.")
	return s.helper("fmt-v13-dynamic-type", "FormatDynamicType", "func $NAME(x interface{})string{switch x.(type){case nil:return \"<nil>\";"+strings.Join(cases, "")+"default:panic(\"unsupported dynamic fmt type\")}}")
}
