// Package ical reads and writes iCalendar data (RFC 5545) as a tree of
// components with their properties in the order they came in. It knows the
// syntax only: content lines, folding, parameters and text escaping. What the
// properties mean is up to the caller.
package ical

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrSyntax is returned for data that isn't iCalendar.
var ErrSyntax = errors.New("ical: invalid syntax")

// maxDepth bounds how deeply components nest.
const maxDepth = 16

// Param is a property parameter with its values, unquoted.
type Param struct {
	Name   string
	Values []string
}

// Prop is a property. Name and parameter names are upper case. Value is the
// raw value: text values are still escaped (see Text and SetText).
type Prop struct {
	Name   string
	Params []Param
	Value  string
}

// Component is a component with its properties and sub-components, in their
// order.
type Component struct {
	Name     string
	Props    []Prop
	Children []*Component
}

// Param returns the first value of the parameter name, or "".
func (p *Prop) Param(name string) string {
	for _, x := range p.Params {
		if x.Name == name && len(x.Values) > 0 {
			return x.Values[0]
		}
	}
	return ""
}

// HasParam reports whether the property has the parameter name.
func (p *Prop) HasParam(name string) bool {
	for _, x := range p.Params {
		if x.Name == name {
			return true
		}
	}
	return false
}

// SetParam replaces the parameter name with one value.
func (p *Prop) SetParam(name, value string) {
	for i, x := range p.Params {
		if x.Name == name {
			p.Params[i].Values = []string{value}
			return
		}
	}
	p.Params = append(p.Params, Param{Name: name, Values: []string{value}})
}

// DelParam removes the parameter name.
func (p *Prop) DelParam(name string) {
	out := p.Params[:0]
	for _, x := range p.Params {
		if x.Name != name {
			out = append(out, x)
		}
	}
	p.Params = out
}

// Text returns the value unescaped as TEXT.
func (p *Prop) Text() string { return UnescapeText(p.Value) }

// Get returns the first property name, or nil.
func (c *Component) Get(name string) *Prop {
	for i := range c.Props {
		if c.Props[i].Name == name {
			return &c.Props[i]
		}
	}
	return nil
}

// All returns the properties name.
func (c *Component) All(name string) []Prop {
	var out []Prop
	for _, p := range c.Props {
		if p.Name == name {
			out = append(out, p)
		}
	}
	return out
}

// Del removes every property name and reports whether there was one.
func (c *Component) Del(name string) bool {
	out := c.Props[:0]
	removed := false
	for _, p := range c.Props {
		if p.Name == name {
			removed = true
			continue
		}
		out = append(out, p)
	}
	c.Props = out
	return removed
}

// Set replaces the properties p.Name with p, in the place of the first one,
// or adds it at the end.
func (c *Component) Set(p Prop) {
	for i := range c.Props {
		if c.Props[i].Name == p.Name {
			c.Props[i] = p
			rest := c.Props[:i+1]
			for _, q := range c.Props[i+1:] {
				if q.Name != p.Name {
					rest = append(rest, q)
				}
			}
			c.Props = rest
			return
		}
	}
	c.Props = append(c.Props, p)
}

// SetText sets the property name to the text value.
func (c *Component) SetText(name, value string) {
	c.Set(Prop{Name: name, Value: EscapeText(value)})
}

// Add adds a property at the end.
func (c *Component) Add(p Prop) {
	c.Props = append(c.Props, p)
}

// Clone returns a deep copy of c.
func (c *Component) Clone() *Component {
	out := &Component{Name: c.Name, Props: make([]Prop, len(c.Props))}
	for i, p := range c.Props {
		out.Props[i] = p.clone()
	}
	for _, ch := range c.Children {
		out.Children = append(out.Children, ch.Clone())
	}
	return out
}

func (p Prop) clone() Prop {
	out := Prop{Name: p.Name, Value: p.Value}
	for _, x := range p.Params {
		out.Params = append(out.Params, Param{Name: x.Name, Values: append([]string(nil), x.Values...)})
	}
	return out
}

// Decode reads every top-level component of data. Lines may end in CRLF or
// LF; empty lines are skipped.
func Decode(data []byte) ([]*Component, error) {
	lines, err := unfold(data)
	if err != nil {
		return nil, err
	}
	var top []*Component
	var stack []*Component
	for _, line := range lines {
		p, err := parseLine(line)
		if err != nil {
			return nil, err
		}
		switch p.Name {
		case "BEGIN":
			name := strings.ToUpper(strings.TrimSpace(p.Value))
			if !validName(name) || len(stack) >= maxDepth {
				return nil, ErrSyntax
			}
			stack = append(stack, &Component{Name: name})
		case "END":
			if len(stack) == 0 || !strings.EqualFold(strings.TrimSpace(p.Value), stack[len(stack)-1].Name) {
				return nil, ErrSyntax
			}
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				top = append(top, c)
			} else {
				parent := stack[len(stack)-1]
				parent.Children = append(parent.Children, c)
			}
		default:
			if len(stack) == 0 {
				return nil, ErrSyntax
			}
			c := stack[len(stack)-1]
			c.Props = append(c.Props, p)
		}
	}
	if len(stack) > 0 {
		return nil, ErrSyntax
	}
	return top, nil
}

// unfold splits data into content lines and joins folded lines.
func unfold(data []byte) ([]string, error) {
	if !utf8.Valid(data) {
		return nil, ErrSyntax
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	raw := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	var out []string
	for _, l := range raw {
		l = strings.TrimSuffix(l, "\r")
		if l == "" {
			continue
		}
		if l[0] == ' ' || l[0] == '\t' {
			if len(out) == 0 {
				return nil, ErrSyntax
			}
			out[len(out)-1] += l[1:]
			continue
		}
		out = append(out, l)
	}
	return out, nil
}

func validName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}

// parseLine parses one unfolded content line.
func parseLine(line string) (Prop, error) {
	i := strings.IndexAny(line, ";:")
	if i <= 0 {
		return Prop{}, ErrSyntax
	}
	p := Prop{Name: strings.ToUpper(line[:i])}
	if !validName(p.Name) {
		return Prop{}, ErrSyntax
	}
	rest := line[i:]
	for rest != "" && rest[0] == ';' {
		rest = rest[1:]
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 {
			return Prop{}, ErrSyntax
		}
		param := Param{Name: strings.ToUpper(rest[:eq])}
		if !validName(param.Name) {
			return Prop{}, ErrSyntax
		}
		rest = rest[eq+1:]
		for {
			var v string
			if rest != "" && rest[0] == '"' {
				end := strings.IndexByte(rest[1:], '"')
				if end < 0 {
					return Prop{}, ErrSyntax
				}
				v, rest = rest[1:1+end], rest[2+end:]
			} else {
				end := strings.IndexAny(rest, ",;:")
				if end < 0 {
					return Prop{}, ErrSyntax
				}
				v, rest = rest[:end], rest[end:]
			}
			param.Values = append(param.Values, decodeParamValue(v))
			if rest != "" && rest[0] == ',' {
				rest = rest[1:]
				continue
			}
			break
		}
		p.Params = append(p.Params, param)
	}
	if rest == "" || rest[0] != ':' {
		return Prop{}, ErrSyntax
	}
	p.Value = rest[1:]
	return p, nil
}

// decodeParamValue resolves the caret escapes of RFC 6868.
func decodeParamValue(v string) string {
	if !strings.Contains(v, "^") {
		return v
	}
	return strings.NewReplacer("^n", "\n", "^^", "^", "^'", `"`).Replace(v)
}

func encodeParamValue(v string) string {
	v = strings.NewReplacer("^", "^^", "\r\n", "^n", "\n", "^n", "\r", "^n", `"`, "^'").Replace(v)
	if strings.ContainsAny(v, ":;,") {
		return `"` + v + `"`
	}
	return v
}

// Encode writes c and its sub-components with CRLF line ends, folded at 75
// octets.
func Encode(c *Component) []byte {
	var b bytes.Buffer
	encode(&b, c)
	return b.Bytes()
}

func encode(b *bytes.Buffer, c *Component) {
	writeLine(b, "BEGIN:"+c.Name)
	for _, p := range c.Props {
		writeLine(b, p.String())
	}
	for _, ch := range c.Children {
		encode(b, ch)
	}
	writeLine(b, "END:"+c.Name)
}

// String returns the property as one unfolded content line.
func (p Prop) String() string {
	var s strings.Builder
	s.WriteString(p.Name)
	for _, x := range p.Params {
		s.WriteString(";")
		s.WriteString(x.Name)
		s.WriteString("=")
		for i, v := range x.Values {
			if i > 0 {
				s.WriteString(",")
			}
			s.WriteString(encodeParamValue(v))
		}
	}
	s.WriteString(":")
	// A raw value never holds a line break: those are escaped in TEXT.
	s.WriteString(strings.NewReplacer("\r\n", `\n`, "\n", `\n`, "\r", `\n`).Replace(p.Value))
	return s.String()
}

// writeLine writes a content line folded at 75 octets, never inside a UTF-8
// sequence.
func writeLine(b *bytes.Buffer, line string) {
	const limit = 75
	first := true
	for len(line) > 0 {
		max := limit
		if !first {
			max = limit - 1
			b.WriteByte(' ')
		}
		if len(line) <= max {
			b.WriteString(line)
			break
		}
		cut := max
		for cut > 0 && !utf8.RuneStart(line[cut]) {
			cut--
		}
		b.WriteString(line[:cut])
		b.WriteString("\r\n")
		line = line[cut:]
		first = false
	}
	b.WriteString("\r\n")
}

// EscapeText escapes a TEXT value.
func EscapeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\n", `\n`, "\r", `\n`).Replace(s)
}

// UnescapeText resolves the escapes of a TEXT value.
func UnescapeText(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// SplitTextList splits a TEXT list at unescaped commas and unescapes the
// items.
func SplitTextList(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case ',':
			out = append(out, UnescapeText(s[start:i]))
			start = i + 1
		}
	}
	return append(out, UnescapeText(s[start:]))
}

// String is a debugging aid.
func (c *Component) String() string {
	return fmt.Sprintf("%s(%d props, %d children)", c.Name, len(c.Props), len(c.Children))
}
