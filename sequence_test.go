package openddl

import (
	"fmt"
	"strings"
	"testing"
)

func TestSequenceBoundaries(t *testing.T) {
	for _, n := range []int{0, 1, segmentSize - 1, segmentSize, segmentSize + 1, 4*segmentSize + 3} {
		var q sequence[int]
		for i := range n {
			q.add(i)
		}
		got := q.finish()
		if len(got) != n || q.len() != n || (n == 0 && got != nil) {
			t.Fatalf("length %d: got %d", n, len(got))
		}
		for i, v := range got {
			if v != i {
				t.Fatalf("length %d: slot %d holds %d", n, i, v)
			}
		}
	}
}

func TestSegmentedLists(t *testing.T) {
	const n = 4*segmentSize + 3
	var values, props, arrays strings.Builder
	for i := range n {
		if i > 0 {
			values.WriteByte(',')
			props.WriteByte(',')
			arrays.WriteByte(',')
		}
		fmt.Fprintf(&values, "%d", i)
		fmt.Fprintf(&props, "p%d", i)
		fmt.Fprintf(&arrays, "S%d{%d}", i, i)
	}
	src := "N(" + props.String() + "){int32{" + values.String() + "}int32[1]*{" + arrays.String() + "}}"
	root := parse(t, src).Roots[0]
	v := root.Children[0].Data.Values
	a := root.Children[1].Data.Arrays
	if len(v) != n || len(a) != n || len(root.Properties) != n {
		t.Fatal("incomplete list")
	}
	offset := len("N(")
	for i := range n {
		p := root.Properties[i]
		if p.Name != fmt.Sprint("p", i) || p.Position != (Position{offset, 1, offset + 1}) {
			t.Fatalf("wrong property at %d: %+v", i, p)
		}
		offset += len(p.Name) + 1
		if v[i].Data != int64(i) || a[i].State != fmt.Sprint("S", i) ||
			len(a[i].Values) != 1 || a[i].Values[0].Data != int64(i) {
			t.Fatalf("wrong item at %d", i)
		}
	}
}

func TestSegmentedSubarrayWidth(t *testing.T) {
	const n = 4*segmentSize + 3
	prefix := fmt.Sprintf("bool[%d]{{", n)
	list := strings.Repeat("1,", n-1) + "1"
	parse(t, prefix+list+"}}")
	for _, tc := range []struct {
		src     string
		offset  int
		message string
	}{
		{prefix + list + ",1}}", len(prefix) + len(list) + 1, fmt.Sprintf("subarray exceeds %d elements", n)},
		{prefix + list[2:] + "}}", len(prefix) + len(list) - 1, fmt.Sprintf("expected %d subarray values, got %d", n, n-1)},
	} {
		_, err := ParseBytes([]byte(tc.src))
		if e, ok := err.(*Error); !ok || e.Position != (Position{tc.offset, 1, tc.offset + 1}) || e.Message != tc.message {
			t.Fatalf("unexpected diagnostic: %v", err)
		}
	}
}
