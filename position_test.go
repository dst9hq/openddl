package openddl

import (
	"strings"
	"testing"
)

func TestPositionCursor(t *testing.T) {
	src := strings.Repeat("π\r\n\n//xyz\n\t界", 17) + "\r"
	s := scanner{src: src}
	for _, step := range []int{1, 7, 31, 64} {
		for i := 0; i <= len(src)+step; i += step {
			s.i = min(i, len(src))
			prefix := src[:s.i]
			want := Position{s.i, strings.Count(prefix, "\n") + 1, s.i - strings.LastIndexByte(prefix, '\n')}
			if got := s.position(); got != want || s.position() != want {
				t.Fatalf("step %d offset %d: got %+v want %+v", step, s.i, got, want)
			}
		}
	}
}

func TestLinePositionAfterTrials(t *testing.T) {
	for _, src := range []string{
		"N(" + strings.Repeat("p=//8=,", 4096) + "q=true){}\r\n/*π*/M{}",
		"N(p=//comment\n true,q=\"x\" /*\n*/ \"y\"){}\nM{}",
		"base64{Q\nQ==}\n//π\r\n M{}",
		"string{\"a\" /*\n*/ \"b\" //end\r\n}\n M{}",
		"float{-0x80000000} /*\n*/ M{}",
	} {
		for _, bad := range []bool{false, true} {
			off := strings.LastIndex(src, "M{}")
			prefix := src[:off]
			want := Position{off, strings.Count(prefix, "\n") + 1, off - strings.LastIndexByte(prefix, '\n')}
			input := src
			if bad {
				input = prefix + "!"
			}
			d, err := ParseBytes([]byte(input))
			if bad {
				if e, ok := err.(*Error); !ok || e.Position != want || e.Message != "expected identifier" {
					t.Fatalf("%.40q: got %v want error at %+v", src, err, want)
				}
			} else if err != nil || len(d.Roots) != 2 || d.Roots[1].Position != want {
				t.Fatalf("%.40q: expected second root at %+v, error %v", src, want, err)
			}
		}
	}
}

func TestLinePositionStorage(t *testing.T) {
	src := strings.Repeat("\n", 1<<20) + "Node{}"
	if n := testing.AllocsPerRun(3, func() {
		s := scanner{src: src}
		s.ws()
		if s.position() != (Position{1 << 20, 1<<20 + 1, 1}) {
			t.Fatal("wrong line after newline run")
		}
	}); n != 0 {
		t.Fatalf("position tracking allocated %.0f objects", n)
	}
}
