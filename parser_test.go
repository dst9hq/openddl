package openddl

import (
	"reflect"
	"strings"
	"testing"
)

func parse(t *testing.T, input string) *Document {
	t.Helper()
	d, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPrimitives(t *testing.T) {
	d := parse(t, `
b {true, 0, false, 1}
i8 {-128, 127}
int16 {-32768, +32767}
i32 {-2147483648, 2147483647}
i64 {-9223372036854775808, 9223372036854775807}
u8 {255}
uint16 {0XFF_FF}
uint32 {1094861636, 0x41424344, 0o10120441504, 0b0100_0001_0100_0010_0100_0011_0100_0100, 'ABCD'}
u64 {18446744073709551615}
f16 {1.5, 0x7E00, 0x8000, 0.000000059604644775390625}
f32 {1.5, 0x7FC00001, -0}
f64 {.5, 1., 2e+1, 0x7FF8000000000001}
s {"hé" /* comment */ "llo", "\u03C0\U01F642", "// /* */"}
r {$root%child, null}
t {f32, b, uint64}
z {YWJj, ZGU=, //8, Z g}
Root $root { Child %child {} }
`)
	want := []any{true, int64(-128), int64(-32768), int64(-2147483648), int64(-9223372036854775808), uint64(255), uint64(65535), uint64(1094861636), uint64(18446744073709551615), Float16(0x3e00), Float32(0x3fc00000), Float64(0x3fe0000000000000), "héllo", Reference{Parts: []string{"$root", "%child"}}, Float, []byte("abc")}
	for i, w := range want {
		got := d.Roots[i].Data.Values[0].Data
		if !reflect.DeepEqual(got, w) {
			t.Errorf("root %d: got %#v, want %#v", i, got, w)
		}
	}
	for _, v := range d.Roots[7].Data.Values {
		if v.Data != uint64(1094861636) {
			t.Fatalf("integer alternative: %v", v)
		}
	}
	if got := d.Roots[9].Data.Values[3].Data; got != Float16(1) {
		t.Fatalf("half subnormal: %v", got)
	}
	if got := d.Roots[12].Data.Values[1].Data; got != "π🙂" {
		t.Fatalf("Unicode escape: %v", got)
	}
	if got := d.Roots[15].Data.Values[2].Data; !reflect.DeepEqual(got, []byte{255, 255}) {
		t.Fatalf("Base64 slash: %v", got)
	}
}

func TestArraysPropertiesReferences(t *testing.T) {
	d := parse(t, `
Group $root (length=1, flag, length=2, raw=//8) {
    float[2]* $points {M{1,2}, {3,4}, L{5,6}}
    Item %first {ref {%second, $root%second}}
    Item %second {ref {$root%first}}
    ref %link {%first, null}
}
`)
	root := d.Roots[0]
	p, _ := root.Property("length")
	v, err := p.Decode(Int32)
	if err != nil || v.Data != int64(2) {
		t.Fatalf("property: %#v %v", v, err)
	}
	p, _ = root.Property("flag")
	v, err = p.Decode(Bool)
	if err != nil || v.Data != true {
		t.Fatalf("flag: %#v %v", v, err)
	}
	p, _ = root.Property("raw")
	v, err = p.Decode(Base64)
	if err != nil || !reflect.DeepEqual(v.Data, []byte{255, 255}) {
		t.Fatalf("base64 property: %#v %v", v, err)
	}
	a := root.Children[0].Data
	if a.ArraySize != 2 || !a.Stateful || len(a.Arrays) != 3 || a.Arrays[0].State != "M" || a.Arrays[1].State != "" || a.Arrays[2].State != "L" {
		t.Fatalf("arrays: %#v", a)
	}
	resolver, err := d.Resolver()
	if err != nil {
		t.Fatal(err)
	}
	link := root.Children[3]
	target, err := resolver.Resolve(link, link.Data.Values[0].Data.(Reference))
	if err != nil || target != root.Children[1] {
		t.Fatalf("local resolution %v %v", target, err)
	}
	target, err = resolver.Resolve(link, Reference{Parts: []string{"$root", "%second"}})
	if err != nil || target != root.Children[2] {
		t.Fatalf("global path %v %v", target, err)
	}
	if target, err = resolver.Resolve(link, Reference{}); err != nil || target != nil {
		t.Fatalf("null reference %v %v", target, err)
	}
	if _, err = resolver.Resolve(link, Reference{Parts: []string{"$missing"}}); err == nil {
		t.Fatal("missing reference accepted")
	}
}

func TestMalformed(t *testing.T) {
	inputs := []string{
		"float {1e}", "int8 {128}", "int8 {-129}", "uint8 {-1}", "uint8 {256}",
		"int32 {0x_FF}", "int32 {1__2}", "int32 {1_}", "int32 {0b102}", "bool {2}",
		"float[0] {}", "float[2] {{1}}", "float[2] {M{1,2}}", "int8 (x=1) {0}",
		"Root {", "Root $x {} Other $x {}", "Root {Item %x {} Item %x {}}",
		"Root { /", "/* unclosed", "string {\"\\q\"}", "string {\"\\x+1\"}",
		"string {\"\\uD800\"}", "string {\"\\U110000\"}", "type {custom}", "q99 {}",
		"ref {$}", "ref {$a$b}", "base64 {A}", "base64 {A===}", "bool {true,}",
		"Root (a=!) {}", "int8 {1} garbage", "Root {\x00}",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			if _, err := ParseBytes([]byte(input)); err == nil {
				t.Fatal("expected rejection")
			}
		})
	}
}

func TestDepth(t *testing.T) {
	s := strings.Repeat("Group {", MaxDepth+1) + strings.Repeat("}", MaxDepth+1)
	if _, err := ParseBytes([]byte(s)); err == nil {
		t.Fatal("expected depth limit")
	}
}

func TestNameScope(t *testing.T) {
	parse(t, "A { Node %n {} } B { Node %n {} } C $n {}")
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"", "Group $g {int8{1,-2}}", "float[2]* {M{1,2}, {3,4}}", "base64 {//8}", "Root (foo=1,bar){}", "string {\"\\u03c0\"}"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<16 {
			t.Skip()
		}
		d, err := ParseBytes(b)
		if err != nil {
			return
		}
		encoded, err := Marshal(d)
		if err != nil {
			t.Fatalf("marshal parsed document: %v", err)
		}
		out, err := ParseBytes(encoded)
		if err != nil {
			t.Fatalf("parse encoded document: %v; %q", err, encoded)
		}
		assertEquivalent(t, d, out)
		again, err := Marshal(out)
		if err != nil || string(encoded) != string(again) {
			t.Fatalf("unstable encoding: %q vs %q: %v", encoded, again, err)
		}
	})
}

func TestRoundTrip(t *testing.T) {
	d := parse(t, `
Document $d (raw = //8, note = "a" "b", yes, index = 0xFA) {
    int8 {-128, 127}
    uint32 {'ABCD'}
    string {"héllo", "\x00\n\u0085", "foo\\bar", "\U01F642"}
    f16 {0x7e01, -0}
    float[2]* {M{1, 2}, {3, 4}}
    f64 {0x7ff8000000000001}
    base64[1] {{}, {//8}}
    ref {$d, null}
    type {b, u16, f64}
}
`)
	b, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	out := parse(t, string(b))
	second, err := Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != string(second) {
		t.Fatalf("not deterministic:\n%s\n%s", b, second)
	}
}

func TestHalfRounding(t *testing.T) {
	d := parse(t, "half {1.00048828125, 1.0004882812500000000001, 65519.9999999999999999, 0.0000000298023223876953125, 0.00000002980232238769531250001}")
	want := []Float16{0x3c00, 0x3c01, 0x7bff, 0, 1}
	for i, v := range d.Roots[0].Data.Values {
		if v.Data != want[i] {
			t.Fatalf("half rounding %d: got %v, want %v", i, v.Data, want[i])
		}
	}
}

func TestParseBytesSourceOwnership(t *testing.T) {
	const input = "Node $root(flag=true,label=\"π\"){N %child{} ref{$root%child}}"
	want := parse(t, input)
	src := []byte(input)
	got, err := ParseBytes(src)
	if err != nil {
		t.Fatal(err)
	}
	clear(src)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("mutating the input changed the parsed document")
	}
}

func TestParseBytesSourceValidation(t *testing.T) {
	for _, src := range []string{"\x00N{}", "/*π\x00*/N{}", "N{}\x00", "N{}//\xff", "N{}//\xc3"} {
		d, err := ParseBytes([]byte(src))
		if d != nil || err == nil || err.Error() != "OpenDDL source must be UTF-8 without raw NUL bytes" {
			t.Errorf("%q: got document %v, error %v", src, d, err)
		}
	}
}
