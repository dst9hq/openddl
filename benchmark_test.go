package openddl

import (
	"bytes"
	"fmt"
	"reflect"
	"testing"
)

const mib = 1 << 20

type workload struct {
	name    string
	build   func(int) []byte
	kind    Kind
	failure string
}

// repeat fits complete tokens, dropping the last comma in separated lists.
func repeat(prefix, token, suffix string, limit int) func(int) []byte {
	return func(size int) []byte {
		trim := 0
		if token[len(token)-1] == ',' {
			trim = 1
		}
		n := min(limit, (size-len(prefix)-len(suffix)+trim)/len(token))
		src := make([]byte, 0, len(prefix)+n*len(token)+len(suffix))
		src = append(src, prefix...)
		for range n {
			src = append(src, token...)
		}
		return append(src[:len(src)-trim], suffix...)
	}
}

func namedNodes(local bool) func(int) []byte {
	return func(size int) []byte {
		template := "Node $n%06d{}"
		if local {
			template = "Node %%n%06d{}"
		}
		src := make([]byte, 0, min(size, MaxStructures*15))
		for i := 0; i < MaxStructures && len(src)+15 <= size; i++ {
			src = fmt.Appendf(src, template, i)
		}
		return src
	}
}

func nested(size int) []byte {
	n := min(MaxDepth, size/6)
	return append(bytes.Repeat([]byte("Node{"), n), bytes.Repeat([]byte("}"), n)...)
}

func combined(size int) []byte {
	// Reach all three count limits, then fill the remaining byte budget.
	src := make([]byte, 0, size)
	src = append(src, "Node("...)
	for range MaxProperties {
		src = append(src, "flag,"...)
	}
	src = append(src[:len(src)-1], "){bool{"...)
	for range MaxValues {
		src = append(src, "1,"...)
	}
	src = append(src[:len(src)-1], "}"...)
	for range MaxStructures - 2 {
		src = append(src, "Node{}"...)
	}
	src = append(src, '}')
	for len(src) < size {
		src = append(src, '\n')
	}
	return src
}

func workloads() []workload {
	return []workload{
		{"Whitespace", repeat("", " ", "", MaxInputSize), "", ""},
		{"NewlinesOnly", repeat("", "\n", "", MaxInputSize), "", ""},
		{"Newlines", repeat("", "\n", "Node{}", MaxInputSize), "", ""},
		{"NewlineError", repeat("", "\n", "!", MaxInputSize), "", "expected identifier"},
		{"Comments", repeat("", "//\n", "Node{}", MaxInputSize), "", ""},
		{"BlockComment", repeat("/*", "x", "*/Node{}", MaxInputSize), "", ""},
		{"SmallLiteral", repeat("/*", "x", "*/Node(p=true){}", MaxInputSize), "", ""},
		{"Mixed", repeat("", "Group(flag,p=true){int32{1,2,3}string{\"text\"}}\n", "", MaxStructures/3), "", ""},
		{"Depth", nested, "", ""},
		{"Wide", repeat("Root{", "Node{}", "}", MaxStructures-1), "", ""},
		{"Empty", repeat("", "Node{}", "", MaxStructures), "", ""},
		{"ShortLines", repeat("", "N{}\n", "", MaxStructures), "", ""},
		{"Globals", namedNodes(false), "", ""},
		{"Locals", namedNodes(true), "", ""},
		{"LocalScopes", repeat("", "N{N %x{}}", "", MaxStructures/2), "", ""},
		{"Bool", repeat("bool{", "1,", "}", MaxValues), "", ""},
		{"Integer", repeat("int32{", "12345,", "}", MaxValues), "", ""},
		{"Half", repeat("half{", "1.00048828125,", "}", MaxValues), "", ""},
		{"Subarrays", repeat("bool[1]{", "{1},", "}", MaxValues), "", ""},
		{"String", repeat(`string{"`, "a", `"}`, MaxInputSize), "", ""},
		{"Adjacent", repeat("string{", "\"a\"/*\n*/", "}", MaxInputSize), "", ""},
		{"Base64", repeat("base64{", "YWJj", "}", MaxInputSize), "", ""},
		{"Implicit", repeat("Node(", "flag,", "){}", MaxProperties), "", ""},
		{"Untyped", repeat("Node(", "p=true,", "){}", MaxProperties), "", ""},
		{"Typed", repeat("Node(", "p=true,", "){}", MaxProperties), Bool, ""},
		{"Ambiguous", repeat("Node(", "flag,", "p = //8, q = AB\ntrue) {}", MaxProperties-1), "", "ambiguous property boundary: declare the property type"},
		{"Malformed", repeat("bool{", "1,", "!", MaxValues-1), "", "invalid boolean literal"},
		{"References", repeat("ref{", "$g%x,", "}Node $g{N %x{}}", MaxValues), "", ""},
	}
}

func (w workload) options() ParseOptions {
	if w.kind == "" {
		return ParseOptions{}
	}
	return ParseOptions{PropertyTypes: map[string]map[string]Kind{"Node": {"p": w.kind}}}
}

func (w workload) check(t testing.TB, d *Document, err error) {
	t.Helper()
	if w.failure != "" {
		if e, ok := err.(*Error); !ok || e.Message != w.failure || d != nil {
			t.Fatalf("%s: want %q, got %v", w.name, w.failure, err)
		}
	} else if err != nil || d == nil {
		t.Fatalf("%s: expected success, got %v", w.name, err)
	}
}

func TestMemoryWorkloads(t *testing.T) {
	for _, w := range workloads() {
		src := w.build(4096)
		d, err := ParseBytesWithOptions(src, w.options())
		w.check(t, d, err)
	}
}

func TestModelSizes(t *testing.T) {
	for _, v := range []any{Position{}, Value{}, Property{}, Array{}, Structure{}, Primitive{}, (*Structure)(nil)} {
		t.Logf("%T %d bytes", v, reflect.TypeOf(v).Size())
	}
}

func BenchmarkParse(b *testing.B) {
	for _, w := range workloads() {
		b.Run(w.name, func(b *testing.B) {
			src := w.build(64 << 10)
			opts := w.options()
			for _, api := range []string{"Bytes", "Reader"} {
				b.Run(api, func(b *testing.B) {
					var d *Document
					var err error
					b.ReportAllocs()
					b.SetBytes(int64(len(src)))
					for b.Loop() {
						if api == "Bytes" {
							d, err = ParseBytesWithOptions(src, opts)
						} else {
							d, err = ParseWithOptions(bytes.NewReader(src), opts)
						}
					}
					w.check(b, d, err)
					b.ReportMetric(float64(len(src))*float64(b.N)/mib/b.Elapsed().Seconds(), "MiB/s")
				})
			}
		})
	}
}

func BenchmarkResolver(b *testing.B) {
	for _, w := range workloads() {
		switch w.name {
		case "Empty", "Globals", "Locals", "LocalScopes", "References":
		default:
			continue
		}
		b.Run(w.name, func(b *testing.B) {
			d, err := ParseBytes(w.build(64 << 10))
			w.check(b, d, err)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := d.Resolver(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
