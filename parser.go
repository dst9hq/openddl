package openddl

import (
	"bytes"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const MaxInputSize = 32 << 20
const MaxOutputSize = 32 << 20
const MaxDepth = 256
const MaxArraySize = 1 << 20
const MaxValues = 1 << 20
const MaxStructures = 1 << 18
const MaxProperties = 1 << 18

type ParseOptions struct {
	PropertyTypes map[string]map[string]Kind
}

type parseBudget struct{ structures, values, properties int }

func Parse(r io.Reader) (*Document, error) {
	return ParseWithOptions(r, ParseOptions{})
}

func ParseWithOptions(r io.Reader, options ParseOptions) (*Document, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxInputSize+1))
	if err != nil {
		return nil, err
	}
	return ParseBytesWithOptions(b, options)
}

func ParseBytes(b []byte) (*Document, error) {
	return ParseBytesWithOptions(b, ParseOptions{})
}

func ParseBytesWithOptions(b []byte, options ParseOptions) (*Document, error) {
	if len(b) > MaxInputSize {
		return nil, fmt.Errorf("OpenDDL input exceeds %d bytes", MaxInputSize)
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, fmt.Errorf("OpenDDL source must be UTF-8 without raw NUL bytes")
	}
	// Identifiers and property literals can outlive the caller's buffer.
	s := scanner{src: string(b), options: options, budget: &parseBudget{}}
	d := &Document{}
	for {
		if err := s.skip(); err != nil {
			return nil, err
		}
		if s.eof() {
			break
		}
		n, err := s.structure(0)
		if err != nil {
			return nil, err
		}
		d.Roots = append(d.Roots, n)
	}
	if _, err := d.index(parsedNames); err != nil {
		return nil, err
	}
	return d, nil
}

func reserved(t string) bool {
	if len(t) == 0 || t[0] < 'a' || t[0] > 'z' {
		return false
	}
	for i := 1; i < len(t); i++ {
		if !digit(t[i]) {
			return false
		}
	}
	return true
}

func (s *scanner) structure(depth int) (*Structure, error) {
	if depth >= MaxDepth {
		return nil, s.fail("nesting exceeds %d", MaxDepth)
	}
	s.budget.structures++
	if s.budget.structures > MaxStructures {
		return nil, s.fail("structure count exceeds %d", MaxStructures)
	}
	pos := s.position()
	t, err := s.identifier()
	if err != nil {
		return nil, err
	}
	n := &Structure{Type: t, Position: pos}
	k, isPrimitive := kinds[t]
	if isPrimitive {
		n.Data = &Primitive{Kind: k}
	} else if reserved(t) {
		return nil, s.fail("reserved structure type %q", t)
	}
	if err = s.skip(); err != nil {
		return nil, err
	}
	if isPrimitive && s.take('[') {
		if err = s.skip(); err != nil {
			return nil, err
		}
		size, neg, e := s.integer()
		if e != nil {
			return nil, e
		}
		if neg || size == 0 || size > uint64(MaxArraySize) {
			return nil, s.fail("invalid or unsupported subarray size")
		}
		n.Data.ArraySize = int(size)
		if err = s.skip(); err != nil {
			return nil, err
		}
		if err = s.expect(']'); err != nil {
			return nil, err
		}
		if err = s.skip(); err != nil {
			return nil, err
		}
		n.Data.Stateful = s.take('*')
		if err = s.skip(); err != nil {
			return nil, err
		}
	}
	if s.peek() == '$' || s.peek() == '%' {
		n.Name, err = s.name()
		if err != nil {
			return nil, err
		}
		if err = s.skip(); err != nil {
			return nil, err
		}
	}
	if !isPrimitive && s.take('(') {
		n.Properties, err = s.properties(t)
		if err != nil {
			return nil, err
		}
		if err = s.skip(); err != nil {
			return nil, err
		}
	}
	if err = s.expect('{'); err != nil {
		return nil, err
	}
	if isPrimitive {
		if err = s.primitive(n.Data); err != nil {
			return nil, err
		}
	} else {
		for {
			if err = s.skip(); err != nil {
				return nil, err
			}
			if s.take('}') {
				break
			}
			child, e := s.structure(depth + 1)
			if e != nil {
				return nil, e
			}
			n.Children = append(n.Children, child)
		}
	}
	return n, nil
}

func (s *scanner) dataSpace(k Kind) error {
	if k == Base64 {
		s.ws()
		return nil
	}
	return s.skip()
}

func (s *scanner) list(k Kind, allowEmpty bool, maxCount int) ([]Value, error) {
	var vals sequence[Value]
	if err := s.dataSpace(k); err != nil {
		return nil, err
	}
	if allowEmpty && s.take('}') {
		return nil, nil
	}
	for {
		if maxCount > 0 && vals.len() >= maxCount {
			return nil, s.fail("subarray exceeds %d elements", maxCount)
		}
		s.budget.values++
		if s.budget.values > MaxValues {
			return nil, s.fail("primitive value count exceeds %d", MaxValues)
		}
		v, err := s.value(k)
		if err != nil {
			return nil, err
		}
		vals.add(v)
		if err = s.dataSpace(k); err != nil {
			return nil, err
		}
		if s.take('}') {
			return vals.finish(), nil
		}
		if err = s.expect(','); err != nil {
			return nil, err
		}
		if err = s.dataSpace(k); err != nil {
			return nil, err
		}
	}
}

func (s *scanner) primitive(p *Primitive) error {
	if p.ArraySize == 0 {
		var err error
		p.Values, err = s.list(p.Kind, true, 0)
		return err
	}
	if err := s.skip(); err != nil {
		return err
	}
	if s.take('}') {
		return nil
	}
	var arrays sequence[Array]
	for {
		a := Array{}
		if p.Stateful && letter(s.peek()) {
			var err error
			a.State, err = s.identifier()
			if err != nil {
				return err
			}
			if err = s.skip(); err != nil {
				return err
			}
		}
		if err := s.expect('{'); err != nil {
			return err
		}
		vals, err := s.list(p.Kind, false, p.ArraySize)
		if err != nil {
			return err
		}
		if len(vals) != p.ArraySize {
			return s.fail("expected %d subarray values, got %d", p.ArraySize, len(vals))
		}
		a.Values = vals
		arrays.add(a)
		if err = s.skip(); err != nil {
			return err
		}
		if s.take('}') {
			p.Arrays = arrays.finish()
			return nil
		}
		if err = s.expect(','); err != nil {
			return err
		}
		if err = s.skip(); err != nil {
			return err
		}
	}
}

var propertyKinds = []Kind{Bool, Int64, Uint64, Double, String, Ref, Type}

type propertyMatch struct {
	begin, end, after int
}

func (s *scanner) matchProperty(k Kind, atEnd bool) (propertyMatch, bool) {
	try := scanner{src: s.src, i: s.i, trial: &s.comment}
	if try.dataSpace(k) != nil {
		return propertyMatch{}, false
	}
	begin := try.i
	if _, err := try.value(k); err != nil {
		return propertyMatch{}, false
	}
	end := try.i
	if try.dataSpace(k) != nil {
		return propertyMatch{}, false
	}
	if atEnd && !try.eof() || !atEnd && try.peek() != ',' && try.peek() != ')' {
		return propertyMatch{}, false
	}
	return propertyMatch{begin, end, try.i}, true
}

func (s *scanner) propertyLiteral(kind Kind, atEnd bool) (string, bool, error) {
	start := s.i
	if kind != "" {
		m, ok := s.matchProperty(kind, atEnd)
		if !ok {
			return "", false, s.fail("invalid %s property literal", kind)
		}
		s.i = m.after
		return strings.TrimSpace(s.src[m.begin:m.end]), kind == Base64, nil
	}
	var normal propertyMatch
	normalOK := false
	for _, k := range propertyKinds {
		if m, ok := s.matchProperty(k, atEnd); ok {
			normal, normalOK = m, true
			break
		}
	}
	binary, binaryOK := s.matchProperty(Base64, atEnd)
	if !normalOK && !binaryOK {
		return "", false, s.fail("invalid property literal")
	}
	if normalOK && binaryOK {
		if normal.after != binary.after {
			return "", false, s.fail("ambiguous property boundary: declare the property type")
		}
		s.i = normal.after
		end := max(normal.end, binary.end)
		return strings.TrimSpace(s.src[start:end]), true, nil
	}
	if normalOK {
		s.i = normal.after
		return strings.TrimSpace(s.src[normal.begin:normal.end]), false, nil
	}
	s.i = binary.after
	return strings.TrimSpace(s.src[binary.begin:binary.end]), true, nil
}

func (s *scanner) properties(structureType string) ([]Property, error) {
	var props sequence[Property]
	if err := s.skip(); err != nil {
		return nil, err
	}
	if s.take(')') {
		return props.finish(), nil
	}
	for {
		s.budget.properties++
		if s.budget.properties > MaxProperties {
			return nil, s.fail("property count exceeds %d", MaxProperties)
		}
		p := Property{Position: s.position()}
		var err error
		p.Name, err = s.identifier()
		if err != nil {
			return nil, err
		}
		p.Kind = s.options.PropertyTypes[structureType][p.Name]
		if p.Kind != "" && kinds[string(p.Kind)] != p.Kind {
			return nil, s.fail("invalid declared property kind %q", p.Kind)
		}
		if err = s.skip(); err != nil {
			return nil, err
		}
		if s.take('=') {
			p.Literal, _, err = s.propertyLiteral(p.Kind, false)
			if err != nil {
				return nil, err
			}
		} else {
			if p.Kind != "" && p.Kind != Bool {
				return nil, s.fail("implicit property requires bool")
			}
			p.Implicit = true
		}
		props.add(p)
		if s.take(')') {
			return props.finish(), nil
		}
		if err = s.expect(','); err != nil {
			return nil, err
		}
		if err = s.skip(); err != nil {
			return nil, err
		}
	}
}

func (p Property) Decode(k Kind) (Value, error) {
	if p.Kind != "" && p.Kind != k {
		return Value{}, fmt.Errorf("property %s: declared %s, requested %s", p.Name, p.Kind, k)
	}
	if p.Implicit {
		if k != Bool {
			return Value{}, fmt.Errorf("property %s: implicit assignment requires bool", p.Name)
		}
		return Value{Kind: Bool, Data: true}, nil
	}
	if len(p.Literal) > MaxInputSize || !utf8.ValidString(p.Literal) || strings.ContainsRune(p.Literal, 0) {
		return Value{}, fmt.Errorf("invalid property source")
	}
	s := scanner{src: p.Literal}
	if err := s.dataSpace(k); err != nil {
		return Value{}, err
	}
	v, err := s.value(k)
	if err != nil {
		return Value{}, err
	}
	if err = s.dataSpace(k); err != nil {
		return Value{}, err
	}
	if !s.eof() {
		return Value{}, s.fail("unexpected text after property value")
	}
	return v, nil
}
