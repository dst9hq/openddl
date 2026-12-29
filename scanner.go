package openddl

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

type Error struct {
	Position Position
	Message  string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Position.Line, e.Position.Column, e.Message)
}

type scanner struct {
	src     string
	i       int
	lines   []int
	options ParseOptions
	budget  *parseBudget
}

func (s *scanner) lineIndex() {
	if s.lines == nil {
		s.lines = []int{0}
		for i := 0; i < len(s.src); i++ {
			if s.src[i] == '\n' {
				s.lines = append(s.lines, i+1)
			}
		}
	}
}

func (s *scanner) position() Position {
	s.lineIndex()
	line := sort.SearchInts(s.lines, s.i+1) - 1
	return Position{s.i, line + 1, s.i - s.lines[line] + 1}
}

func (s *scanner) fail(format string, args ...any) error {
	return &Error{s.position(), fmt.Sprintf(format, args...)}
}

func (s *scanner) peek() byte {
	if s.i == len(s.src) {
		return 0
	}
	return s.src[s.i]
}

func (s *scanner) eof() bool { return s.i == len(s.src) }
func (s *scanner) take(c byte) bool {
	if !s.eof() && s.peek() == c {
		s.i++
		return true
	}
	return false
}

func (s *scanner) expect(c byte) error {
	if !s.take(c) {
		return s.fail("expected %q", c)
	}
	return nil
}

func space(c byte) bool  { return c >= 1 && c <= 32 }
func digit(c byte) bool  { return c >= '0' && c <= '9' }
func letter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_' }
func ident(c byte) bool  { return letter(c) || digit(c) }

func (s *scanner) ws() {
	for !s.eof() && space(s.peek()) {
		s.i++
	}
}

func (s *scanner) skip() error {
	for {
		s.ws()
		switch {
		case strings.HasPrefix(s.src[s.i:], "//"):
			s.lineIndex()
			next := sort.SearchInts(s.lines, s.i+1)
			if next == len(s.lines) {
				s.i = len(s.src)
			} else {
				s.i = s.lines[next]
			}
		case strings.HasPrefix(s.src[s.i:], "/*"):
			end := strings.Index(s.src[s.i+2:], "*/")
			if end < 0 {
				return s.fail("unterminated block comment")
			}
			s.i += end + 4

		default:
			return nil
		}
	}
}

func (s *scanner) identifier() (string, error) {
	start := s.i
	if !letter(s.peek()) {
		return "", s.fail("expected identifier")
	}
	s.i++
	for ident(s.peek()) {
		s.i++
	}
	return s.src[start:s.i], nil
}

func (s *scanner) name() (string, error) {
	start := s.i
	if !s.take('$') && !s.take('%') {
		return "", s.fail("expected structure name")
	}
	if _, err := s.identifier(); err != nil {
		return "", err
	}
	return s.src[start:s.i], nil
}

func (s *scanner) hex(n int) (uint64, error) {
	if len(s.src)-s.i < n {
		return 0, s.fail("incomplete hexadecimal escape")
	}
	for _, c := range s.src[s.i : s.i+n] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return 0, s.fail("invalid hexadecimal escape")
		}
	}
	v, err := strconv.ParseUint(s.src[s.i:s.i+n], 16, 64)
	if err != nil {
		return 0, s.fail("invalid hexadecimal escape")
	}
	s.i += n
	return v, nil
}

func (s *scanner) quoted(quote byte) (string, error) {
	if err := s.expect(quote); err != nil {
		return "", err
	}
	var b strings.Builder
	for !s.eof() {
		c := s.peek()
		if s.take(quote) {
			return b.String(), nil
		}
		if s.take('\\') {
			if s.eof() {
				return "", s.fail("unfinished escape")
			}
			c = s.peek()
			s.i++
			switch c {
			case '"', '\'', '?', '\\':
				b.WriteByte(c)
			case 'a':
				b.WriteByte('\a')
			case 'b':
				b.WriteByte('\b')
			case 'f':
				b.WriteByte('\f')
			case 'n':
				b.WriteByte('\n')
			case 'r':
				b.WriteByte('\r')
			case 't':
				b.WriteByte('\t')
			case 'v':
				b.WriteByte('\v')
			case 'x':
				v, err := s.hex(2)
				if err != nil {
					return "", err
				}
				b.WriteByte(byte(v))
			case 'u', 'U':
				if quote != '"' {
					return "", s.fail("Unicode escape in character literal")
				}
				n := 4
				if c == 'U' {
					n = 6
				}
				v, err := s.hex(n)
				if err != nil {
					return "", err
				}
				if v == 0 || v > utf8.MaxRune || !utf8.ValidRune(rune(v)) {
					return "", s.fail("invalid Unicode scalar")
				}
				b.WriteRune(rune(v))
			default:
				return "", s.fail("unknown escape %q", c)
			}
			continue
		}
		r, n := utf8.DecodeRuneInString(s.src[s.i:])
		valid := r >= 0x20 && r <= 0x7e
		if quote == '"' {
			valid = valid || r >= 0xa0 && r <= 0xd7ff || r >= 0xe000 && r <= 0xfffd || r >= 0x10000 && r <= 0x10ffff
		}
		if !valid || r == utf8.RuneError && n == 1 {
			return "", s.fail("invalid character in literal")
		}
		b.WriteString(s.src[s.i : s.i+n])
		s.i += n
	}
	return "", s.fail("unterminated quoted literal")
}

func (s *scanner) strings() (string, error) {
	var b strings.Builder
	for {
		v, err := s.quoted('"')
		if err != nil {
			return "", err
		}
		b.WriteString(v)
		end := s.i
		if err = s.skip(); err != nil {
			return "", err
		}
		if s.peek() != '"' {
			s.i = end
			break
		}
	}
	if !utf8.ValidString(b.String()) {
		return "", s.fail("string is not valid UTF-8")
	}
	return b.String(), nil
}
