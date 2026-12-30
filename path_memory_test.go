package openddl

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func referenceWorkload(size int, bad bool) []byte {
	a := make([]byte, 0, size)
	a = append(a, "N $x{"...)
	for range 16 {
		a = append(a, "N %x{"...)
	}
	a = append(a, strings.Repeat("}", 17)...)
	a = append(a, "N("...)
	for range MaxProperties {
		a = append(a, "p,"...)
	}
	a = append(a[:len(a)-1], "){}"...)
	for range MaxStructures - 19 {
		a = append(a, "b{}"...)
	}
	a = append(a, "ref[1]{"...)
	short := "{$x" + strings.Repeat("%x", 8) + "},"
	long := "{$x" + strings.Repeat("%x", 16) + "},"
	count := (size - len(a) - MaxValues*len(short) - 1) / (len(long) - len(short))
	for range count {
		a = append(a, long...)
	}
	for range MaxValues - count {
		a = append(a, short...)
	}
	a[len(a)-1] = '}'
	closing := len(a) - 1
	for len(a) < size {
		a = append(a, ' ')
	}
	if bad {
		a[closing] = '!'
	}
	return a
}

func referenceCases() []workload {
	return []workload{
		{"Paths", func(n int) []byte { return referenceWorkload(n, false) }, "", ""},
		{"Late", func(n int) []byte { return referenceWorkload(n, true) }, "", "expected ','"},
		{"Flat17", repeat("N $x{"+strings.Repeat("N %x{", 16)+strings.Repeat("}", 17)+"ref{", "$x"+strings.Repeat("%x", 16)+",", "}", MaxValues), "", ""},
		{"Flat9", repeat("N $x{"+strings.Repeat("N %x{", 8)+strings.Repeat("}", 9)+"ref{", "$x"+strings.Repeat("%x", 8)+",", "}", MaxValues), "", ""},
		{"Single", repeat("ref{$x", "%x", "}", MaxInputSize), "", ""},
	}
}

func TestPathMemory(t *testing.T) {
	if os.Getenv("OPENDDL_PATH_MEMORY") != "1" {
		t.Skip("run make path-memory")
	}
	if runtime.GOOS != "linux" || strconv.IntSize != 64 {
		t.Fatal("requires 64-bit Linux")
	}
	for _, w := range referenceCases() {
		t.Run(w.name, func(t *testing.T) {
			runMemory(t, w.name, MaxInputSize, "Bytes")
			if w.name == "Paths" {
				runMemory(t, w.name, MaxInputSize, "Reader")
			}
		})
	}
}

func TestResolvePaths(t *testing.T) {
	if os.Getenv("OPENDDL_PATH_MEMORY") != "1" {
		t.Skip("run make path-memory")
	}
	if runtime.GOOS != "linux" || strconv.IntSize != 64 {
		t.Fatal("requires 64-bit Linux")
	}
	if err := limitMemory(); err != nil {
		t.Fatal(err)
	}
	d, err := ParseBytes(referenceWorkload(MaxInputSize, false))
	if err != nil {
		t.Fatal(err)
	}
	r, err := d.Resolver()
	if err != nil {
		t.Fatal(err)
	}
	from := d.Roots[len(d.Roots)-1]
	var targets [18]*Structure
	targets[1] = d.Roots[0]
	for i := 2; i <= 17; i++ {
		targets[i] = targets[i-1].Children[0]
	}
	counts := map[int]int{}
	for _, a := range from.Data.Arrays {
		ref := a.Values[0].Data.(Reference)
		n := len(ref.Parts)
		target, err := r.Resolve(from, ref)
		if err != nil || (n != 9 && n != 17) || target != targets[n] || cap(ref.Parts) != n {
			t.Fatalf("path length %d, capacity %d, target %p, error %v", n, cap(ref.Parts), target, err)
		}
		counts[n]++
	}
	if counts[9] != 409604 || counts[17] != 638972 || len(d.Roots)+16 != MaxStructures || len(d.Roots[1].Properties) != MaxProperties {
		t.Fatalf("unexpected workload: %v", counts)
	}
	t.Logf("resolved %d paths, %d components", counts[9]+counts[17], 9*counts[9]+17*counts[17])
}
