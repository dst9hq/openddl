package openddl

import (
	"encoding/base64"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var decInt = regexp.MustCompile(`^[0-9](_?[0-9])*$`)
var decFloat = regexp.MustCompile(`^[+-]?([0-9](_?[0-9])*(\.([0-9](_?[0-9])*)?)?|\.[0-9](_?[0-9])*)([eE][+-]?[0-9](_?[0-9])*)?$`)
var radixInt = regexp.MustCompile(`^0([xX][0-9a-fA-F](_?[0-9a-fA-F])*|[oO][0-7](_?[0-7])*|[bB][01](_?[01])*)$`)

func (s *scanner) atom() string {
	start := s.i
	for !s.eof() {
		c := s.peek()
		if space(c) || strings.ContainsRune(",{}[]()/", rune(c)) {
			break
		}
		s.i++
	}
	return s.src[start:s.i]
}

func (s *scanner) integer() (uint64, bool, error) {
	neg := s.take('-')
	if !neg {
		s.take('+')
	}
	if s.peek() == '\'' {
		v, err := s.quoted('\'')
		if err != nil {
			return 0, false, err
		}
		if len(v) == 0 || len(v) > 8 {
			return 0, false, s.fail("character literal must contain 1–8 bytes")
		}
		var n uint64
		for i := range len(v) {
			n = n<<8 | uint64(v[i])
		}
		return n, neg, nil
	}
	raw := s.atom()
	base := 10
	if radixInt.MatchString(raw) {
		switch raw[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		raw = raw[2:]
	} else if !decInt.MatchString(raw) {
		return 0, false, s.fail("invalid integer literal")
	}
	n, err := strconv.ParseUint(strings.ReplaceAll(raw, "_", ""), base, 64)
	if err != nil {
		return 0, false, s.fail("integer overflow")
	}
	return n, neg, nil
}

func width(k Kind) int {
	switch k {
	case Int8, Uint8:
		return 8
	case Int16, Uint16, Half:
		return 16
	case Int32, Uint32, Float:
		return 32
	case Int64, Uint64, Double:
		return 64
	}
	return 0
}

func (s *scanner) intValue(k Kind) (any, error) {
	n, neg, err := s.integer()
	if err != nil {
		return nil, err
	}
	w := width(k)
	if k == Uint8 || k == Uint16 || k == Uint32 || k == Uint64 {
		if neg && n != 0 || w < 64 && n >= uint64(1)<<w {
			return nil, s.fail("unsigned integer overflow")
		}
		return n, nil
	}
	limit := uint64(1) << (w - 1)
	if neg {
		if n > limit {
			return nil, s.fail("signed integer overflow")
		}
		return -int64(n), nil
	}
	if n >= limit {
		return nil, s.fail("signed integer overflow")
	}
	return int64(n), nil
}

type decimalMagnitude struct {
	digits [32]byte
	n      int
	point  int
	sticky bool
}

func magnitude(raw string) decimalMagnitude {
	var d decimalMagnitude
	i := 0
	if raw[i] == '+' || raw[i] == '-' {
		i++
	}
	end := len(raw)
	exp := 0
	if e := strings.IndexAny(raw[i:], "eE"); e >= 0 {
		end = i + e
		j := end + 1
		negative := raw[j] == '-'
		if raw[j] == '+' || raw[j] == '-' {
			j++
		}
		bound := len(raw) + 64
		for ; j < len(raw); j++ {
			if raw[j] == '_' {
				continue
			}
			if exp < bound {
				exp = exp*10 + int(raw[j]-'0')
				if exp > bound {
					exp = bound
				}
			}
		}
		if negative {
			exp = -exp
		}
	}
	point, leading := 0, 0
	fraction, seen := false, false
	for ; i < end; i++ {
		c := raw[i]
		if c == '_' {
			continue
		}
		if c == '.' {
			fraction = true
			continue
		}
		if !fraction {
			point++
		}
		if !seen && c == '0' {
			leading++
			continue
		}
		seen = true
		if d.n < len(d.digits) {
			d.digits[d.n] = c
			d.n++
		} else if c != '0' {
			d.sticky = true
		}
	}
	if seen {
		d.point = point - leading + exp
	}
	return d
}

func (d decimalMagnitude) compare(y decimalMagnitude) int {
	if d.n == 0 {
		if y.n == 0 {
			return 0
		}
		return -1
	}
	if y.n == 0 {
		return 1
	}
	if d.point < y.point {
		return -1
	}
	if d.point > y.point {
		return 1
	}
	for i := 0; i < len(d.digits); i++ {
		a, b := byte('0'), byte('0')
		if i < d.n {
			a = d.digits[i]
		}
		if i < y.n {
			b = y.digits[i]
		}
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
	}
	if d.sticky && !y.sticky {
		return 1
	}
	if y.sticky && !d.sticky {
		return -1
	}
	return 0
}

func halfDecimal(raw string) uint16 {
	sign := uint16(0)
	if raw[0] == '-' {
		sign = 0x8000
	}
	d := magnitude(raw)
	if d.n == 0 || d.point < -7 {
		return sign
	}
	if d.point > 5 {
		return sign | 0x7c00
	}
	lo, hi := uint16(0), uint16(0x7c00)
	for lo < hi {
		mid := lo + (hi-lo)/2
		boundary := 65520.0
		if mid < 0x7bff {
			boundary = (halfAsFloat(mid) + halfAsFloat(mid+1)) / 2
		}
		cmp := d.compare(magnitude(strconv.FormatFloat(boundary, 'f', 25, 64)))
		if cmp > 0 || cmp == 0 && mid&1 != 0 {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return sign | lo
}

func halfAsFloat(h uint16) float64 {
	e := int(h>>10) & 31
	m := int(h & 1023)
	if e == 0 {
		return math.Ldexp(float64(m), -24)
	}
	return math.Ldexp(float64(1024+m), e-25)
}

func (s *scanner) floatValue(k Kind) (any, error) {
	start := s.i
	raw := s.atom()
	unsigned := strings.TrimPrefix(strings.TrimPrefix(raw, "+"), "-")
	w := width(k)
	var bits uint64
	if radixInt.MatchString(unsigned) {
		s.i = start
		n, neg, err := s.integer()
		if err != nil {
			return nil, err
		}
		if w < 64 && n >= uint64(1)<<w {
			return nil, s.fail("floating point bit pattern overflow")
		}
		bits = n
		if neg {
			bits ^= uint64(1) << (w - 1)
		}
	} else {
		if !decFloat.MatchString(raw) {
			return nil, s.fail("invalid floating point literal")
		}
		if k == Half {
			bits = uint64(halfDecimal(raw))
			if bits&0x7fff == 0x7c00 {
				return nil, s.fail("float16 overflow")
			}
		} else {
			precision := 64
			if k == Float {
				precision = 32
			}
			f, err := strconv.ParseFloat(strings.ReplaceAll(raw, "_", ""), precision)
			if err != nil || math.IsInf(f, 0) {
				return nil, s.fail("floating point overflow")
			}
			if k == Float {
				bits = uint64(math.Float32bits(float32(f)))
			} else {
				bits = math.Float64bits(f)
			}
		}
	}
	switch k {
	case Half:
		return Float16(bits), nil
	case Float:
		return Float32(bits), nil
	default:
		return Float64(bits), nil
	}
}

func (s *scanner) reference() (Reference, error) {
	if strings.HasPrefix(s.src[s.i:], "null") && !ident(nextByte(s.src, s.i+4)) {
		s.i += 4
		return Reference{}, nil
	}
	first, err := s.name()
	if err != nil {
		return Reference{}, err
	}
	start, count := s.i, 1
	for s.peek() == '%' {
		if _, err := s.name(); err != nil {
			return Reference{}, err
		}
		count++
	}
	if s.trial != nil {
		return Reference{}, nil
	}
	if count == 1 {
		return Reference{Parts: []string{first}}, nil
	}
	parts := make([]string, count)
	parts[0] = first
	j := 1
	for i := start + 1; i < s.i && j < count-1; i++ {
		if s.src[i] == '%' {
			parts[j] = s.src[start:i]
			start = i
			j++
		}
	}
	parts[j] = s.src[start:s.i]
	return Reference{Parts: parts}, nil
}

func nextByte(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

func (s *scanner) base64Value() ([]byte, error) {
	var b strings.Builder
	for !s.eof() {
		c := s.peek()
		if space(c) {
			s.i++
			continue
		}
		if c == ',' || c == '}' || c == ')' {
			break
		}
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || digit(c) || c == '+' || c == '/' || c == '=' {
			b.WriteByte(c)
			s.i++
			continue
		}
		return nil, s.fail("invalid Base64 character")
	}
	str := b.String()
	enc := base64.RawStdEncoding
	if strings.Contains(str, "=") {
		enc = base64.StdEncoding
	}
	data, err := enc.DecodeString(str)
	if err != nil {
		return nil, s.fail("invalid Base64 padding or length")
	}
	return data, nil
}

func (s *scanner) value(k Kind) (Value, error) {
	var data any
	var err error
	switch k {
	case Bool:
		switch s.atom() {
		case "true", "1":
			data = true
		case "false", "0":
			data = false
		default:
			err = s.fail("invalid boolean literal")
		}
	case Int8, Int16, Int32, Int64, Uint8, Uint16, Uint32, Uint64:
		data, err = s.intValue(k)
	case Half, Float, Double:
		data, err = s.floatValue(k)
	case String:
		data, err = s.strings()
	case Ref:
		data, err = s.reference()
	case Type:
		var name string
		name, err = s.identifier()
		if err == nil {
			var ok bool
			data, ok = kinds[name]
			if !ok {
				err = s.fail("unknown primitive type %q", name)
			}
		}
	case Base64:
		data, err = s.base64Value()
	default:
		err = s.fail("unknown primitive kind %q", k)
	}
	return Value{Kind: k, Data: data}, err
}
