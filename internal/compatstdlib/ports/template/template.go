// Package template implements a deterministic, explicitly limited text/template
// profile: literal text, dot actions, comments, trim markers and simple
// if/with/range blocks over primitive values and supported slices. It does not
// attempt reflection, function calls, arbitrary pipelines or field traversal.
package template

import (
	"errors"
	"io"
	"strconv"
	"strings"
)

type Template struct {
	name  string
	body  []node
	ready bool
}
type node struct {
	kind        string
	text        string
	body, other []node
}

func New(name string) *Template  { return &Template{name: name} }
func (t *Template) Name() string { return t.name }
func Must(t *Template, err error) *Template {
	if err != nil {
		panic(err)
	}
	return t
}
func unsupported() error {
	return errors.New("template: unsupported syntax in Go2Gno text template profile")
}
func space(b byte) bool { return b == ' ' || b == '\t' || b == '\r' || b == '\n' }
func trimLeft(s string) string {
	for len(s) > 0 && space(s[0]) {
		s = s[1:]
	}
	return s
}
func trimRight(s string) string {
	for len(s) > 0 && space(s[len(s)-1]) {
		s = s[:len(s)-1]
	}
	return s
}

type parser struct {
	text string
	pos  int
	trim bool
}

// Parse only a bounded subset. Unsupported actions return an error instead of
// being treated as literal text. The source analyzer also validates constant
// templates with the official Go parser before selecting this runtime.
func (p *parser) sequence(depth int) ([]node, string, error) {
	if depth > 64 {
		return nil, "", unsupported()
	}
	out := []node{}
	for p.pos < len(p.text) {
		rest := p.text[p.pos:]
		i := strings.Index(rest, "{{")
		if i < 0 {
			if p.trim {
				rest = trimLeft(rest)
			}
			if rest != "" {
				out = append(out, node{kind: "text", text: rest})
			}
			p.pos = len(p.text)
			return out, "", nil
		}
		chunk := rest[:i]
		if p.trim {
			chunk = trimLeft(chunk)
			p.trim = false
		}
		p.pos += i + 2
		if p.pos+1 < len(p.text) && p.text[p.pos] == '-' && space(p.text[p.pos+1]) {
			chunk = trimRight(chunk)
			p.pos += 2
		}
		if chunk != "" {
			out = append(out, node{kind: "text", text: chunk})
		}
		// Comments must begin immediately after the delimiter (or trim marker).
		if strings.HasPrefix(p.text[p.pos:], "/*") {
			closeAt := strings.Index(p.text[p.pos+2:], "*/")
			if closeAt < 0 {
				return nil, "", unsupported()
			}
			p.pos += closeAt + 4
			if strings.HasPrefix(p.text[p.pos:], "}}") {
				p.pos += 2
				continue
			}
			if p.pos+3 < len(p.text) && space(p.text[p.pos]) && p.text[p.pos+1:p.pos+4] == "-}}" {
				p.pos += 4
				p.trim = true
				continue
			}
			return nil, "", unsupported()
		}
		j := strings.Index(p.text[p.pos:], "}}")
		if j < 0 {
			return nil, "", unsupported()
		}
		action := p.text[p.pos : p.pos+j]
		p.pos += j + 2
		if len(action) >= 2 && action[len(action)-1] == '-' && space(action[len(action)-2]) {
			action = action[:len(action)-2]
			p.trim = true
		}
		parts := strings.Fields(action)
		if len(parts) == 1 && parts[0] == "." {
			out = append(out, node{kind: "dot"})
			continue
		}
		if len(parts) == 1 && (parts[0] == "else" || parts[0] == "end") {
			if depth == 0 {
				return nil, "", unsupported()
			}
			return out, parts[0], nil
		}
		if len(parts) != 2 || parts[1] != "." || (parts[0] != "if" && parts[0] != "with" && parts[0] != "range") {
			return nil, "", unsupported()
		}
		body, stop, err := p.sequence(depth + 1)
		if err != nil {
			return nil, "", err
		}
		var other []node
		if stop == "else" {
			other, stop, err = p.sequence(depth + 1)
			if err != nil {
				return nil, "", err
			}
		}
		if stop != "end" {
			return nil, "", unsupported()
		}
		out = append(out, node{kind: parts[0], body: body, other: other})
	}
	return out, "", nil
}
func (t *Template) Parse(text string) (*Template, error) {
	if len(text) > 1<<20 {
		return nil, unsupported()
	}
	p := parser{text: text}
	body, stop, err := p.sequence(0)
	if err != nil || stop != "" {
		return nil, unsupported()
	}
	t.body = body
	t.ready = true
	return t, nil
}
func supportedList(v interface{}) ([]interface{}, bool) {
	var out []interface{}
	switch x := v.(type) {
	case []string:
		for _, e := range x {
			out = append(out, e)
		}
	case []int:
		for _, e := range x {
			out = append(out, e)
		}
	case []int64:
		for _, e := range x {
			out = append(out, e)
		}
	case []uint64:
		for _, e := range x {
			out = append(out, e)
		}
	case []float64:
		for _, e := range x {
			out = append(out, e)
		}
	case []bool:
		for _, e := range x {
			out = append(out, e)
		}
	default:
		return nil, false
	}
	return out, true
}
func scalar(v interface{}) (string, bool) {
	switch x := v.(type) {
	case nil:
		return "<no value>", true
	case string:
		return x, true
	case bool:
		return strconv.FormatBool(x), true
	case int:
		return strconv.Itoa(x), true
	case int8:
		return strconv.FormatInt(int64(x), 10), true
	case int16:
		return strconv.FormatInt(int64(x), 10), true
	case int32:
		return strconv.FormatInt(int64(x), 10), true
	case int64:
		return strconv.FormatInt(x, 10), true
	case uint:
		return strconv.FormatUint(uint64(x), 10), true
	case uint8:
		return strconv.FormatUint(uint64(x), 10), true
	case uint16:
		return strconv.FormatUint(uint64(x), 10), true
	case uint32:
		return strconv.FormatUint(uint64(x), 10), true
	case uint64:
		return strconv.FormatUint(x, 10), true
	case float32:
		return strconv.FormatFloat(float64(x), 'g', -1, 32), true
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64), true
	}
	return "", false
}
func display(v interface{}) (string, bool) {
	if s, ok := scalar(v); ok {
		return s, true
	}
	if a, ok := supportedList(v); ok {
		var b strings.Builder
		b.WriteByte('[')
		for i, x := range a {
			if i > 0 {
				b.WriteByte(' ')
			}
			s, yes := scalar(x)
			if !yes {
				return "", false
			}
			b.WriteString(s)
		}
		b.WriteByte(']')
		return b.String(), true
	}
	return "", false
}
func truth(v interface{}) (bool, bool) {
	switch x := v.(type) {
	case nil:
		return false, true
	case bool:
		return x, true
	case string:
		return x != "", true
	case int:
		return x != 0, true
	case int8:
		return x != 0, true
	case int16:
		return x != 0, true
	case int32:
		return x != 0, true
	case int64:
		return x != 0, true
	case uint:
		return x != 0, true
	case uint8:
		return x != 0, true
	case uint16:
		return x != 0, true
	case uint32:
		return x != 0, true
	case uint64:
		return x != 0, true
	case float32:
		return x != 0, true
	case float64:
		return x != 0, true
	}
	if a, ok := supportedList(v); ok {
		return len(a) > 0, true
	}
	return false, false
}
func emit(w io.Writer, s string) error { _, err := io.WriteString(w, s); return err }
func render(w io.Writer, nodes []node, data interface{}) error {
	for _, n := range nodes {
		switch n.kind {
		case "text":
			if e := emit(w, n.text); e != nil {
				return e
			}
		case "dot":
			s, ok := display(data)
			if !ok {
				return unsupported()
			}
			if e := emit(w, s); e != nil {
				return e
			}
		case "if", "with":
			yes, ok := truth(data)
			if !ok {
				return unsupported()
			}
			body := n.other
			if yes {
				body = n.body
			}
			if e := render(w, body, data); e != nil {
				return e
			}
		case "range":
			items, ok := supportedList(data)
			if !ok {
				return unsupported()
			}
			if len(items) == 0 {
				if e := render(w, n.other, data); e != nil {
					return e
				}
			} else {
				for _, item := range items {
					if e := render(w, n.body, item); e != nil {
						return e
					}
				}
			}
		default:
			return unsupported()
		}
	}
	return nil
}
func (t *Template) Execute(w io.Writer, data interface{}) error {
	if !t.ready {
		return errors.New("template: incomplete template")
	}
	return render(w, t.body, data)
}
