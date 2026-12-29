package openddl

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
)

func TestParseBudgets(t *testing.T) {
	if os.Getenv("OPENDDL_BUDGETS") != "1" {
		t.Skip("run make budgets")
	}
	cases := []struct {
		name   string
		limit  int
		source func(int) string
		reason string
	}{
		{"depth", MaxDepth, func(n int) string { return strings.Repeat("Node{", n) + strings.Repeat("}", n) }, "nesting exceeds"},
		{"array", MaxArraySize, func(n int) string { return fmt.Sprintf("int8[%d]{}", n) }, "unsupported subarray size"},
		{"structures", MaxStructures, func(n int) string { return strings.Repeat("Node{}", n) }, "structure count exceeds"},
		{"properties", MaxProperties, func(n int) string { return "Node(" + strings.Repeat("flag,", n-1) + "flag){}" }, "property count exceeds"},
		{"values", MaxValues, func(n int) string { return "bool{" + strings.Repeat("1,", n-1) + "1}" }, "value count exceeds"},
		{"bytes", MaxInputSize, func(n int) string { return strings.Repeat(" ", n) }, "input exceeds"},
	}
	for _, c := range cases {
		for _, n := range []int{c.limit, c.limit + 1} {
			t.Run(fmt.Sprintf("%s/%d", c.name, n), func(t *testing.T) {
				src := []byte(c.source(n))
				err := measureParse(t, src)
				if n == c.limit {
					if err != nil {
						t.Fatal(err)
					}
				} else if err == nil || !strings.Contains(err.Error(), c.reason) {
					t.Fatalf("expected %q, got %v", c.reason, err)
				}
			})
		}
	}
	for _, n := range []int{1, 2, 4} {
		t.Run(fmt.Sprintf("newlines/%dMiB", n), func(t *testing.T) {
			if err := measureParse(t, []byte(strings.Repeat("\n", n<<20)+"Node{}")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func measureParse(t *testing.T, src []byte) error {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := ParseBytes(src)
	runtime.ReadMemStats(&after)
	t.Logf("%d input bytes, %.2f MiB cumulative allocation", len(src), float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
	return err
}
