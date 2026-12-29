package openddl

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

func normalized(v any) string {
	switch x := v.(type) {
	case bool:
		if x {
			return "1"
		}
		return "0"
	case Float16, Float32, Float64, []byte, string:
		return fmt.Sprintf("%x", x)
	}
	return fmt.Sprint(v)
}

func observation(t *testing.T, src string) string {
	types := map[string]Kind{"flag": Bool, "number": Int32, "payload": Base64}
	d, err := ParseBytesWithOptions([]byte(src), ParseOptions{PropertyTypes: map[string]map[string]Kind{"Node": types}})
	if err != nil {
		return "ERR"
	}
	if len(d.Roots) != 1 {
		t.Fatalf("unexpected root count for %s", src)
	}
	s := d.Roots[0]
	if s.Type == "Node" {
		out := []string{"0", "0", ""}
		for i, name := range []string{"flag", "number", "payload"} {
			if p, ok := s.Property(name); ok {
				v, e := p.Decode(types[name])
				if e != nil {
					t.Fatal(src, e)
				}
				out[i] = normalized(v.Data)
			}
		}
		return strings.Join(out, ",")
	}
	var fields []string
	add := func(vs []Value) {
		for _, v := range vs {
			fields = append(fields, normalized(v.Data))
		}
	}
	add(s.Data.Values)
	for _, a := range s.Data.Arrays {
		add(a.Values)
	}
	return fmt.Sprintf("%d:%s", len(fields), strings.Join(fields, ","))
}

func TestDifferential(t *testing.T) {
	var corpus strings.Builder
	var expected, inputs []string
	differences := 0
	check := func(src, want, cpp string) {
		if cpp == "" {
			cpp = want
		}
		if got := observation(t, src); got != want {
			t.Errorf("%s Go got %q want %q", src, got, want)
		}
		if cpp != want {
			differences++
		}
		corpus.WriteString(src + "\n")
		inputs = append(inputs, src)
		expected = append(expected, cpp)
	}
	for _, w := range []int{8, 16, 32, 64} {
		limit := uint64(1) << (w - 1)
		for _, base := range []int{2, 8, 10, 16} {
			prefix := map[int]string{2: "0b", 8: "0o", 10: "", 16: "0x"}[base]
			lit := func(n uint64) string { return prefix + strconv.FormatUint(n, base) }
			signed := func(x string) string { return fmt.Sprintf("int%d{%s}", w, x) }
			unsigned := func(x string) string { return fmt.Sprintf("uint%d{%s}", w, x) }
			check(signed("+"+lit(limit-1)), fmt.Sprint("1:", limit-1), "")
			check(signed("-"+lit(limit)), fmt.Sprint("1:-", limit), "")
			check(signed(lit(limit)), "ERR", "")
			check(signed("-"+lit(limit+1)), "ERR", "")
			check(signed(lit(limit*2-1)), "ERR", "")
			max := limit*2 - 1
			check(unsigned(lit(max)), fmt.Sprint("1:", max), "")
			check(unsigned("-"+lit(1)), "ERR", fmt.Sprint("1:", max))
			if w < 64 {
				check(unsigned(lit(max+1)), "ERR", "1:0")
			}
			if w == 8 || base == 10 {
				continue
			}
			typ := map[int]string{16: "half", 32: "float", 64: "double"}[w]
			for _, bits := range []uint64{0, 1, limit - 1, limit, limit + 1, max} {
				for _, sign := range []string{"", "+", "-"} {
					want := bits
					if sign == "-" {
						want ^= limit
					}
					check(typ+"{"+sign+lit(bits)+"}", fmt.Sprintf("1:%x", want), "")
				}
			}
		}
	}
	for i := 0; i < 65536; i++ {
		check(fmt.Sprintf("half{0x%04x}", i), fmt.Sprintf("1:%x", i), "")
	}
	for _, c := range [][3]string{
		{"bool{true,0,false,1}", "4:1,0,0,1", ""},
		{"int8{0x7_f,-0b1000_0000}", "2:127,-128", ""},
		{"int32{'AB'}", "1:16706", ""},
		{"int16[2]{{1,2},{3,4}}", "4:1,2,3,4", ""},
		{"int16[2]{{1}}", "ERR", ""},
		{"half{1.00048828125}", "1:3c00", "1:3c01"},
		{"half{-1.00048828125}", "1:bc00", "1:bc01"},
		{"half{1.00146484375}", "1:3c02", ""},
		{"float{-0.0,1.0}", "2:80000000,3f800000", ""},
		{"double{-0.0,1.0}", "2:8000000000000000,3ff0000000000000", ""},
		{"string{\"A\" \"B\",\"\\u03C0\"}", "2:4142,cf80", ""},
		{"base64{}", "0:", ""},
		{"base64{QQ==,QUI}", "2:41,4142", ""},
		{"base64{//8=}", "1:ffff", "ERR"},
		{"base64{Q/*c*/Q==}", "ERR", ""},
		{"Node{}", "0,0,", ""},
		{"Node(flag,number=-0x80,payload=QQ==){}", "1,-128,41", ""},
		{"Node(flag,flag=false,number=2,number=1){}", "0,1,", ""},
		{"Node(number){}", "ERR", ""},
		{"Node(flag=3){}", "ERR", ""},
		{"Node(payload=//8=){}", "0,0,ffff", "ERR"},
	} {
		check(c[0], c[1], c[2])
	}
	path := os.Getenv("OPENDDL_ORACLE")
	if path == "" {
		t.Logf("%d Go checks only. Run make differential for C++", len(inputs))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Stdin = strings.NewReader(corpus.String())
	cmd.Stderr = os.Stderr
	b, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if len(lines) != len(expected) {
		t.Fatalf("oracle returned %d results for %d cases", len(lines), len(expected))
	}
	for i, got := range lines {
		if got != expected[i] {
			t.Errorf("%s C++ got %q want %q", inputs[i], got, expected[i])
		}
	}
	t.Logf("%d cases, %d expected differences", len(inputs), differences)
}
