package openddl

import (
	"bytes"
	"math/big"
	"reflect"
	"strings"
	"testing"
)

func TestHalfCompensatingExponent(t *testing.T) {
	zeros := strings.Repeat("0", 100000)
	d := parse(t, "half {0."+zeros+"1e100001, 1"+zeros+"e-100000, 1e-99999999999999999999}")
	for i, want := range []Float16{0x3c00, 0x3c00, 0} {
		if got := d.Roots[0].Data.Values[i].Data; got != want {
			t.Fatalf("%d: got %v, want %v", i, got, want)
		}
	}
	if _, err := ParseBytes([]byte("half {1e99999999999999999}")); err == nil {
		t.Fatal("expected overflow")
	}
}

func TestEveryHalfMidpoint(t *testing.T) {
	halfRat := func(bits uint16) *big.Rat {
		e := int(bits>>10) & 31
		m := int64(bits & 1023)
		if e != 0 {
			m += 1024
		} else {
			e = 1
		}
		r := new(big.Rat).SetInt64(m)
		power := e - 25
		scale := new(big.Int).Lsh(big.NewInt(1), uint(max(power, -power)))
		if power < 0 {
			return r.Quo(r, new(big.Rat).SetInt(scale))
		}
		return r.Mul(r, new(big.Rat).SetInt(scale))
	}
	for h := uint16(0); h < 0x7c00; h++ {
		next := halfRat(h + 1)
		if h == 0x7bff {
			next.SetInt64(65536)
		}
		mid := new(big.Rat).Add(halfRat(h), next)
		mid.Quo(mid, big.NewRat(2, 1))
		raw := mid.FloatString(25)
		want := h
		if h&1 != 0 {
			want++
		}
		if got := halfDecimal(raw); got != want {
			t.Fatalf("midpoint 0x%04x %s: got 0x%04x want 0x%04x", h, raw, got, want)
		}
		if got := halfDecimal(raw + "00000000000000000001"); got != h+1 {
			t.Fatalf("sticky midpoint 0x%04x: got 0x%04x", h, got)
		}
	}
}

func TestFloatUnderflow(t *testing.T) {
	d := parse(t, "f32 {1e-50, -1e-50} f64 {1e-400, -1e-400} f16 {1e-400, -1e-400}")
	want := [][]any{{Float32(0), Float32(0x80000000)}, {Float64(0), Float64(0x8000000000000000)}, {Float16(0), Float16(0x8000)}}
	for i, n := range d.Roots {
		for j, v := range n.Data.Values {
			if v.Data != want[i][j] {
				t.Fatalf("%d/%d: got %v, want %v", i, j, v.Data, want[i][j])
			}
		}
	}
}

func TestUnicodeEscapeRules(t *testing.T) {
	d := parse(t, `string {"\uFFFD", "\uFFFE", "\uFFFF", "\x00", "\xC3" "\xA9"}`)
	want := []string{"\uFFFD", "\uFFFE", "\uFFFF", "\x00", "é"}
	for i, v := range d.Roots[0].Data.Values {
		if v.Data != want[i] {
			t.Fatalf("%d: %q", i, v.Data)
		}
	}
	out, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	again := parse(t, string(out))
	if !reflect.DeepEqual(d.Roots[0].Data, again.Roots[0].Data) {
		t.Fatal("Unicode value changed")
	}
	for _, bad := range []string{`string {"\xFF"}`, `string {"\u0000"}`, `string {"\uD800"}`, "string {\"\uFFFE\"}", "string {\"\uFFFF\"}"} {
		if _, err := ParseBytes([]byte(bad)); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestBase64Grammar(t *testing.T) {
	d := parse(t, "base64 {} base64 {,} base64 {YWJj,} base64[1] {{}} base64 {//8, //8=, Z h, Zh==}")
	if len(d.Roots[0].Data.Values) != 0 || len(d.Roots[1].Data.Values) != 2 || len(d.Roots[2].Data.Values) != 2 || len(d.Roots[3].Data.Arrays[0].Values) != 1 {
		t.Fatal("wrong interpretation of empty Base64 values")
	}
	v := d.Roots[4].Data.Values
	if !bytes.Equal(v[0].Data.([]byte), v[1].Data.([]byte)) || string(v[2].Data.([]byte)) != "f" || string(v[3].Data.([]byte)) != "f" {
		t.Fatal("padding or low bits misinterpreted")
	}
	if _, err := ParseBytes([]byte("base64 { /* comment */ YWJj }")); err == nil {
		t.Fatal("comment in Base64 accepted")
	}
	parse(t, "base64[1] { /* comment outside value */ {YWJj} }")
}

func TestLocalReferenceContext(t *testing.T) {
	d := parse(t, "Node %a {} Node $b {ref {%a}}")
	r, err := d.Resolver()
	if err != nil {
		t.Fatal(err)
	}
	ref := Reference{Parts: []string{"%a"}}
	if _, err = r.Resolve(nil, ref); err == nil {
		t.Fatal("local reference resolved without context")
	}
	if n, err := r.Resolve(d.Roots[1], ref); err != nil || n != d.Roots[0] {
		t.Fatalf("root-level sibling ref: %v %v", n, err)
	}
	if n, err := r.Resolve(nil, Reference{Parts: []string{"$b"}}); err != nil || n != d.Roots[1] {
		t.Fatalf("global ref: %v %v", n, err)
	}
}

func TestPropertySchema(t *testing.T) {
	input := "Node (a = /* comment */ 1, b = //8\n1, c = \"//\") {}"
	opts := ParseOptions{PropertyTypes: map[string]map[string]Kind{"Node": {"a": Int32, "b": Base64, "c": String}}}
	d, err := ParseBytesWithOptions([]byte(input), opts)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := d.Roots[0].Property("a")
	if a.Literal != "1" {
		t.Fatalf("leading comment leaked: %q", a.Literal)
	}
	b, _ := d.Roots[0].Property("b")
	v, err := b.Decode(Base64)
	if err != nil || !bytes.Equal(v.Data.([]byte), []byte{255, 255, 53}) {
		t.Fatalf("slash data lost: %v %v", v, err)
	}
	if _, err = b.Decode(Bool); err == nil {
		t.Fatal("schema mismatch accepted")
	}
	out, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "\"//\"\n") {
		t.Fatalf("string got redundant newline: %s", out)
	}
	again, err := ParseBytesWithOptions(out, opts)
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := again.Roots[0].Property("b")
	v2, err := b2.Decode(Base64)
	if err != nil || !reflect.DeepEqual(v, v2) {
		t.Fatalf("base64 round-trip changed: %v %v", v2, err)
	}
	for _, bad := range []string{"Node (a) {}", "Node (a = true) {}", "Node (a = ) {}", "Node (a = 2147483648) {}"} {
		if _, err := ParseBytesWithOptions([]byte(bad), opts); err == nil {
			t.Fatalf("accepted invalid typed property %q", bad)
		}
	}
}

func TestAmbiguousPropertyBoundary(t *testing.T) {
	input := "Node (p = //8, q = AB\ntrue) {}"
	if _, err := ParseBytes([]byte(input)); err == nil || !strings.Contains(err.Error(), "ambiguous property boundary") {
		t.Fatalf("expected ambiguity diagnostic, got %v", err)
	}
	for _, k := range []Kind{Bool, Base64} {
		opts := ParseOptions{PropertyTypes: map[string]map[string]Kind{"Node": {"p": k, "q": Base64}}}
		d, err := ParseBytesWithOptions([]byte(input), opts)
		if err != nil {
			t.Fatal(err)
		}
		want := 1
		if k == Base64 {
			want = 2
		}
		if len(d.Roots[0].Properties) != want {
			t.Fatalf("schema %s: %d properties, want %d", k, len(d.Roots[0].Properties), want)
		}
	}
}

func TestUntypedPropertyNormalization(t *testing.T) {
	d := parse(t, "Node (a = /* comment */ 1, b = //8\n1, c = \"//\") {}")
	a, _ := d.Roots[0].Property("a")
	if a.Literal != "1" {
		t.Fatalf("unexpected literal %q", a.Literal)
	}
	b, _ := d.Roots[0].Property("b")
	for _, k := range []Kind{Bool, Base64} {
		if _, err := b.Decode(k); err != nil {
			t.Fatalf("lost %s interpretation: %v", k, err)
		}
	}
	d.Roots[0].Properties = append(d.Roots[0].Properties, Property{Name: "manual", Literal: "1 // trailing comment!"})
	out, err := Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	again := parse(t, string(out))
	p, _ := again.Roots[0].Property("manual")
	if p.Literal != "1" {
		t.Fatalf("manual property changed: %q", p.Literal)
	}
}

func TestResourceLimits(t *testing.T) {
	if _, err := ParseBytes([]byte("int8[1048577] {}")); err == nil {
		t.Fatal("oversized array accepted")
	}
	if _, err := ParseBytes([]byte("int8[1] {{1,2}}")); err == nil {
		t.Fatal("too many elements accepted")
	}
	// Reused text creates an output larger than the input limit without allocating it per node.
	chunk := strings.Repeat("x", 1<<20)
	values := make([]Value, 33)
	for i := range values {
		values[i] = Value{Kind: String, Data: chunk}
	}
	d := &Document{Roots: []*Structure{{Type: "string", Data: &Primitive{Kind: String, Values: values}}}}
	if b, err := Marshal(d); err == nil || b != nil || !strings.Contains(err.Error(), "output exceeds") {
		t.Fatalf("oversized output not rejected: %v", err)
	}
	values = make([]Value, MaxValues+1)
	d.Roots[0].Data.Values = values
	if _, err := Marshal(d); err == nil {
		t.Fatal("too many values accepted")
	}
}

func assertEquivalent(t *testing.T, a, b *Document) {
	t.Helper()
	kinds := []Kind{Bool, Int8, Int16, Int32, Int64, Uint8, Uint16, Uint32, Uint64, Half, Float, Double, String, Ref, Type, Base64}
	var compare func([]*Structure, []*Structure)
	compare = func(left, right []*Structure) {
		if len(left) != len(right) {
			t.Fatal("structure count changed")
		}
		for i, x := range left {
			y := right[i]
			if x.Type != y.Type || x.Name != y.Name || !reflect.DeepEqual(x.Data, y.Data) || len(x.Properties) != len(y.Properties) {
				t.Fatalf("structure changed: %s", x.Type)
			}
			for j, p := range x.Properties {
				q := y.Properties[j]
				if p.Name != q.Name || p.Kind != q.Kind || p.Implicit != q.Implicit {
					t.Fatalf("property metadata changed: %s", p.Name)
				}
				for _, k := range kinds {
					v, e := p.Decode(k)
					w, f := q.Decode(k)
					if (e == nil) != (f == nil) || e == nil && !reflect.DeepEqual(v, w) {
						t.Fatalf("property %s changed under %s: %q -> %q", p.Name, k, p.Literal, q.Literal)
					}
				}
			}
			compare(x.Children, y.Children)
		}
	}
	compare(a.Roots, b.Roots)
}

func FuzzTypedProperties(f *testing.F) {
	opts := ParseOptions{PropertyTypes: map[string]map[string]Kind{"Node": {"a": Bool, "b": Base64, "c": String, "d": Half}}}
	for _, s := range []string{
		"Node (a = true, b = //8, c = \"//\", d = 1.00048828125) {}",
		"Node (b = //8\n1, a, c = \"x\" /* a */ \"y\") {}",
		"Node (a = // comment\n true, b = ) {}",
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<16 {
			t.Skip()
		}
		d, err := ParseBytesWithOptions(b, opts)
		if err != nil {
			return
		}
		enc, err := Marshal(d)
		if err != nil {
			t.Fatal(err)
		}
		out, err := ParseBytesWithOptions(enc, opts)
		if err != nil {
			t.Fatalf("%v: %q", err, enc)
		}
		assertEquivalent(t, d, out)
	})
}
