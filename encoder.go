package openddl

import (
	"encoding/base64"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

type boundedBuilder struct {
	strings.Builder
	err                error
	values, properties int
}

func (b *boundedBuilder) remaining() int { return MaxOutputSize - b.Len() }

func (b *boundedBuilder) permit(n int) bool {
	if b.err != nil {
		return false
	}
	if n > b.remaining() {
		b.err = fmt.Errorf("OpenDDL output exceeds %d bytes", MaxOutputSize)
		return false
	}
	return true
}

func (b *boundedBuilder) Write(p []byte) (int, error) {
	if !b.permit(len(p)) {
		return 0, b.err
	}
	return b.Builder.Write(p)
}

func (b *boundedBuilder) WriteString(s string) (int, error) {
	if !b.permit(len(s)) {
		return 0, b.err
	}
	return b.Builder.WriteString(s)
}

func (b *boundedBuilder) WriteByte(c byte) error {
	if !b.permit(1) {
		return b.err
	}
	return b.Builder.WriteByte(c)
}

func (b *boundedBuilder) WriteRune(r rune) (int, error) {
	if !b.permit(utf8.RuneLen(r)) {
		return 0, b.err
	}
	return b.Builder.WriteRune(r)
}

func validIdent(s string) bool {
	if len(s) == 0 || !letter(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !ident(s[i]) {
			return false
		}
	}
	return true
}

func validName(s string) bool { return len(s) > 1 && (s[0] == '$' || s[0] == '%') && validIdent(s[1:]) }

func Marshal(d *Document) ([]byte, error) {
	if d == nil {
		return nil, fmt.Errorf("nil document")
	}
	if _, err := d.index(validateTree); err != nil {
		return nil, err
	}
	var b boundedBuilder
	for _, n := range d.Roots {
		if err := encodeStructure(&b, n, 0); err != nil {
			return nil, err
		}
	}
	if b.err != nil {
		return nil, b.err
	}
	return []byte(b.String()), nil
}

func Encode(w io.Writer, d *Document) error {
	b, err := Marshal(d)
	if err != nil {
		return err
	}
	n, err := w.Write(b)
	if err == nil && n != len(b) {
		return io.ErrShortWrite
	}
	return err
}

func encodeStructure(b *boundedBuilder, n *Structure, depth int) error {
	if b.err != nil {
		return b.err
	}
	if !b.permit(len(n.Type)) {
		return b.err
	}
	if !validIdent(n.Type) {
		return fmt.Errorf("invalid structure type %q", n.Type)
	}
	k, primitive := kinds[n.Type]
	if primitive != (n.Data != nil) || !primitive && reserved(n.Type) {
		return fmt.Errorf("structure type/data mismatch: %q", n.Type)
	}
	b.WriteString(strings.Repeat("    ", depth))
	b.WriteString(n.Type)
	if primitive {
		p := n.Data
		if p.Kind != k || len(n.Children) != 0 || len(n.Properties) != 0 {
			return fmt.Errorf("invalid primitive structure %q", n.Type)
		}
		if p.ArraySize < 0 || p.ArraySize > MaxArraySize || p.ArraySize == 0 && (p.Stateful || len(p.Arrays) != 0) || p.ArraySize > 0 && len(p.Values) != 0 {
			return fmt.Errorf("invalid primitive array configuration")
		}
		if p.ArraySize > 0 {
			fmt.Fprintf(b, "[%d]", p.ArraySize)
			if p.Stateful {
				b.WriteByte('*')
			}
		}
	}
	if n.Name != "" {
		if !validName(n.Name) {
			return fmt.Errorf("invalid name %q", n.Name)
		}
		b.WriteByte(' ')
		b.WriteString(n.Name)
	}
	if len(n.Properties) > 0 {
		b.WriteString(" (")
		for j, p := range n.Properties {
			if b.err != nil {
				return b.err
			}
			b.properties++
			if b.properties > MaxProperties {
				return fmt.Errorf("property count exceeds %d", MaxProperties)
			}
			if j > 0 {
				b.WriteString(", ")
			}
			if !validIdent(p.Name) {
				return fmt.Errorf("invalid property name %q", p.Name)
			}
			b.WriteString(p.Name)
			if p.Kind != "" && kinds[string(p.Kind)] != p.Kind {
				return fmt.Errorf("invalid property kind %q", p.Kind)
			}
			if p.Implicit {
				if p.Kind != "" && p.Kind != Bool {
					return fmt.Errorf("implicit property requires bool")
				}
				if p.Literal != "" {
					return fmt.Errorf("implicit property contains literal")
				}
				continue
			}
			if len(p.Literal) > MaxInputSize || !utf8.ValidString(p.Literal) || strings.ContainsRune(p.Literal, 0) {
				return fmt.Errorf("invalid property source")
			}
			scan := scanner{src: p.Literal}
			raw, binary, err := scan.propertyLiteral(p.Kind, true)
			if err != nil {
				return fmt.Errorf("invalid property %q: %w", p.Name, err)
			}
			b.WriteString(" = ")
			b.WriteString(raw)
			if binary && strings.Contains(raw, "//") {
				b.WriteByte('\n')
			}

		}
		b.WriteByte(')')
	}
	if !primitive {
		b.WriteString(" {")
		if len(n.Children) > 0 {
			b.WriteByte('\n')
			for _, child := range n.Children {
				if err := encodeStructure(b, child, depth+1); err != nil {
					return err
				}
			}
			b.WriteString(strings.Repeat("    ", depth))
		}
		b.WriteString("}\n")
		return nil
	}
	b.WriteString(" {")
	p := n.Data
	if p.ArraySize == 0 {
		if k == Base64 && len(p.Values) == 1 {
			if data, ok := p.Values[0].Data.([]byte); ok && len(data) == 0 {
				return fmt.Errorf("single empty flat Base64 value has ambiguous representation")
			}
		}
		if err := encodeList(b, k, p.Values); err != nil {
			return err
		}
	} else {
		for j, a := range p.Arrays {
			if b.err != nil {
				return b.err
			}
			if j > 0 {
				b.WriteString(", ")
			}
			if len(a.Values) != p.ArraySize {
				return fmt.Errorf("incorrect subarray length")
			}
			if a.State != "" {
				if !p.Stateful || !validIdent(a.State) {
					return fmt.Errorf("invalid subarray state")
				}
				b.WriteString(a.State)
			}
			b.WriteByte('{')
			if err := encodeList(b, k, a.Values); err != nil {
				return err
			}
			b.WriteByte('}')
		}
	}
	b.WriteString("}\n")
	return nil
}

func encodeList(b *boundedBuilder, k Kind, values []Value) error {
	if len(values) > MaxValues-b.values {
		return fmt.Errorf("primitive value count exceeds %d", MaxValues)
	}
	b.values += len(values)
	for i, v := range values {
		if b.err != nil {
			return b.err
		}
		if i > 0 {
			b.WriteString(", ")
		}
		if v.Kind != k {
			return fmt.Errorf("primitive type mismatch")
		}
		if err := encodeValue(b, v); err != nil {
			return err
		}
	}
	return nil
}

func encodeValue(b *boundedBuilder, v Value) error {
	k := v.Kind
	switch k {
	case Bool:
		if x, ok := v.Data.(bool); ok {
			b.WriteString(strconv.FormatBool(x))
			return nil
		}
	case Int8, Int16, Int32, Int64:
		if x, ok := v.Data.(int64); ok {
			w := width(k)
			if w == 64 || x >= -(int64(1)<<(w-1)) && x < (int64(1)<<(w-1)) {
				fmt.Fprint(b, x)
				return nil
			}
		}
	case Uint8, Uint16, Uint32, Uint64:
		if x, ok := v.Data.(uint64); ok {
			w := width(k)
			if w == 64 || x < uint64(1)<<w {
				fmt.Fprint(b, x)
				return nil
			}
		}
	case Half:
		if x, ok := v.Data.(Float16); ok {
			fmt.Fprintf(b, "0x%04X", uint16(x))
			return nil
		}
	case Float:
		if x, ok := v.Data.(Float32); ok {
			fmt.Fprintf(b, "0x%08X", uint32(x))
			return nil
		}
	case Double:
		if x, ok := v.Data.(Float64); ok {
			fmt.Fprintf(b, "0x%016X", uint64(x))
			return nil
		}
	case String:
		if x, ok := v.Data.(string); ok && utf8.ValidString(x) {
			if !b.permit(len(x)) {
				return b.err
			}
			b.WriteByte('"')
			for _, c := range x {
				if b.err != nil {
					return b.err
				}
				switch {
				case c == '"' || c == '\\':
					b.WriteByte('\\')
					b.WriteRune(c)
				case c < 0x20 || c >= 0x7f && c < 0xa0:
					if c < 0x80 {
						fmt.Fprintf(b, "\\x%02X", c)
					} else {
						fmt.Fprintf(b, "\\u%04X", c)
					}
				case c == 0xfffe || c == 0xffff:
					fmt.Fprintf(b, "\\u%04X", c)
				default:
					b.WriteRune(c)
				}
			}
			b.WriteByte('"')
			return nil
		}
	case Ref:
		if x, ok := v.Data.(Reference); ok {
			if len(x.Parts) == 0 {
				b.WriteString("null")
				return nil
			}
			for i, p := range x.Parts {
				if !validName(p) || i > 0 && p[0] != '%' {
					return fmt.Errorf("invalid reference path")
				}
				b.WriteString(p)
			}
			return nil
		}
	case Type:
		if x, ok := v.Data.(Kind); ok && kinds[string(x)] == x {
			b.WriteString(string(x))
			return nil
		}
	case Base64:
		if x, ok := v.Data.([]byte); ok {
			if !b.permit(len(x)) || !b.permit(base64.StdEncoding.EncodedLen(len(x))) {
				return b.err
			}
			b.WriteString(base64.StdEncoding.EncodeToString(x))
			return nil
		}
	}
	return fmt.Errorf("invalid Go value for %s", k)
}
