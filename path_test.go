package openddl

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestExactReferenceParts(t *testing.T) {
	for _, n := range []int{1, 2, 3, 8, 9, 16, 17, 33, 513, 4097} {
		want := make([]string, n)
		want[0] = "$root"
		for i := 1; i < n; i++ {
			want[i] = fmt.Sprintf("%%seg_%d", i)
		}
		for _, prefix := range []string{"$root", "%local"} {
			want[0] = prefix
			path := strings.Join(want, "")
			d := parse(t, "ref{"+path+",null,"+path+"}")
			vs := d.Roots[0].Data.Values
			check := func(v Value) {
				t.Helper()
				got := v.Data.(Reference).Parts
				if !slices.Equal(got, want) || cap(got) != n {
					t.Fatalf("length %d, capacity %d, want %d", len(got), cap(got), n)
				}
			}
			check(vs[0])
			check(vs[2])
			if vs[1].Data.(Reference).Parts != nil {
				t.Fatal("null allocated a path")
			}
			b, err := Marshal(d)
			if err != nil {
				t.Fatal(err)
			}
			check(parse(t, string(b)).Roots[0].Data.Values[0])
			vs[0].Data.(Reference).Parts[0] = "$other"
			check(vs[2])
			for _, opts := range []ParseOptions{{}, {PropertyTypes: map[string]map[string]Kind{"N": {"p": Ref}}}} {
				src := []byte("N(p= /*a*/ " + path + " /*b*/){}")
				doc, err := ParseBytesWithOptions(src, opts)
				if err != nil {
					t.Fatal(err)
				}
				clear(src)
				p := doc.Roots[0].Properties[0]
				v, err := p.Decode(Ref)
				if err != nil {
					t.Fatal(err)
				}
				check(v)
				if _, err = Marshal(doc); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

func TestReferenceDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		src, msg string
		pos      Position
	}{
		{"ref{\n$x%abc%}", "expected identifier", Position{12, 2, 8}},
		{"ref{%a%%b}", "expected identifier", Position{7, 1, 8}},
		{"ref{$a$b}", "expected ','", Position{6, 1, 7}},
		{"ref{nullx}", "expected structure name", Position{4, 1, 5}},
		{"ref{$a%", "expected identifier", Position{7, 1, 8}},
	} {
		_, err := ParseBytes([]byte(tc.src))
		if e, ok := err.(*Error); !ok || e.Message != tc.msg || e.Position != tc.pos {
			t.Fatalf("%q: %#v", tc.src, err)
		}
	}
	for _, k := range []Kind{"", Ref} {
		opts := ParseOptions{PropertyTypes: map[string]map[string]Kind{"N": {"p": k}}}
		_, err := ParseBytesWithOptions([]byte("N(\np=$a%b%){}"), opts)
		if e, ok := err.(*Error); !ok || e.Position != (Position{5, 2, 3}) {
			t.Fatalf("%s: %#v", k, err)
		}
	}
}

func BenchmarkReferencePaths(b *testing.B) {
	for _, n := range []int{1, 2, 9, 17, 257} {
		path := "$g" + strings.Repeat("%x", n-1)
		for _, trial := range []bool{false, true} {
			b.Run(fmt.Sprintf("parts%d/trial%t", n, trial), func(b *testing.B) {
				b.ReportAllocs()
				var hint lineSpan
				var result Reference
				for b.Loop() {
					s := scanner{src: path}
					if trial {
						s.trial = &hint
					}
					var err error
					result, err = s.reference()
					if err != nil || s.i != len(path) {
						b.Fatal(err)
					}
				}
				if !trial && len(result.Parts) != n {
					b.Fatal("incorrect length")
				}
			})
		}
	}
}
