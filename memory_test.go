package openddl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"testing"
	"time"
)

type memorySample struct {
	Input                int
	Alloc                uint64
	Heap, Objects, Stack int64
}

func measureMemory(t *testing.T, w workload, size int, api string) memorySample {
	src := w.build(size)
	opts := w.options()
	var before, parsed, live runtime.MemStats
	var d *Document
	var err error
	runtime.GC()
	runtime.ReadMemStats(&before)
	switch api {
	case "Bytes":
		d, err = ParseBytesWithOptions(src, opts)
	case "Reader":
		d, err = ParseWithOptions(bytes.NewReader(src), opts)
	case "Control":
	default:
		t.Fatal("unknown API")
	}
	runtime.ReadMemStats(&parsed)
	runtime.GC()
	runtime.ReadMemStats(&live)
	runtime.KeepAlive(src)
	runtime.KeepAlive(opts)
	if api != "Control" {
		w.check(t, d, err)
	}
	runtime.KeepAlive(d)
	runtime.KeepAlive(err)
	return memorySample{len(src), parsed.TotalAlloc - before.TotalAlloc,
		int64(live.HeapAlloc) - int64(before.HeapAlloc),
		int64(live.HeapObjects) - int64(before.HeapObjects),
		int64(parsed.StackInuse) - int64(before.StackInuse)}
}

func TestMemoryChild(t *testing.T) {
	name := os.Getenv("OPENDDL_CHILD_CASE")
	if name == "" {
		t.Skip("memory subprocess")
	}
	if err := limitMemory(); err != nil {
		t.Fatal(err)
	}
	size, err := strconv.Atoi(os.Getenv("OPENDDL_CHILD_SIZE"))
	if err != nil || size < 4096 || size > MaxInputSize {
		t.Fatal("invalid size")
	}
	cases := memoryCases(size)
	if size == MaxInputSize && os.Getenv("OPENDDL_PATH_MEMORY") == "1" {
		cases = append(cases, referenceCases()...)
	}
	for _, w := range cases {
		if w.name == name {
			m := measureMemory(t, w, size, os.Getenv("OPENDDL_CHILD_API"))
			if err := json.NewEncoder(os.Stdout).Encode(m); err != nil {
				t.Fatal(err)
			}
			return
		}
	}
	t.Fatal("unknown workload")
}

func memoryCases(size int) []workload {
	cases := workloads()
	if size == MaxInputSize {
		cases = append(cases, workload{name: "Combined", build: combined})
	}
	return cases
}

func runMemory(t *testing.T, name string, size int, api string) memorySample {
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, exe, "-test.run=^TestMemoryChild$")
	cmd.Env = append(os.Environ(), "OPENDDL_CHILD_CASE="+name, "OPENDDL_CHILD_SIZE="+strconv.Itoa(size), "OPENDDL_CHILD_API="+api)
	out, err := cmd.CombinedOutput()
	var m memorySample
	if ctx.Err() != nil {
		t.Fatalf("%s/%d/%s: %v", name, size, api, ctx.Err())
	}
	if err != nil {
		t.Fatalf("%s/%d/%s: %v\n%.1500s", name, size, api, err, out)
	}
	if err = json.NewDecoder(bytes.NewReader(out)).Decode(&m); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	fmt.Printf("memory,%s,%d,%s,%d,%d,%d,%d,%d,%d\n", name, size, api, m.Input, m.Alloc, m.Heap, m.Objects, m.Stack, peakKiB(cmd.ProcessState))
	return m
}

func TestMemoryMatrix(t *testing.T) {
	tier := os.Getenv("OPENDDL_MEMORY")
	if tier == "" {
		t.Skip("run make memory")
	}
	sizes := []int{4096, 16384, 65536, 256 << 10, mib}
	switch tier {
	case "full":
		if runtime.GOOS != "linux" || strconv.IntSize != 64 {
			t.Fatal("full matrix requires 64-bit Linux address space limit")
		}
		sizes = append(sizes, 4*mib, 16*mib, 32*mib)
	case "small":
	default:
		t.Fatal("OPENDDL_MEMORY must be small or full")
	}
	fmt.Println("memory,case,target,api,input,allocated,live,objects,stack,peak_KiB")
	done := map[string]bool{}
	for _, size := range sizes {
		for _, w := range memoryCases(size) {
			if done[w.name] {
				continue
			}
			m := runMemory(t, w.name, size, "Control")
			for _, api := range []string{"Bytes", "Reader"} {
				runMemory(t, w.name, size, api)
			}
			// All uncapped generators leave less than one token unused.
			done[w.name] = size-m.Input > 64 || w.name == "Depth"
		}
	}
}

// Freeze the existing scanner's byte positions, including speculative failures.
func TestMemoryDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		src string
		pos Position
		msg string
	}{
		{"\n\n!", Position{2, 3, 1}, "expected identifier"},
		{"\r\n/*π*/!", Position{8, 2, 7}, "expected identifier"},
		{"//π\r\n!", Position{6, 2, 1}, "expected identifier"},
		{"N{\n/*a\nb*/ !", Position{11, 3, 5}, "expected identifier"},
		{"N{\n//x", Position{6, 2, 4}, "expected identifier"},
		{"N{\n/*", Position{3, 2, 1}, "unterminated block comment"},
		{"string{\"π", Position{10, 1, 11}, "unterminated quoted literal"},
		{"string{\"a\" /*\n*/ !}", Position{17, 2, 4}, "expected ','"},
		{"float{0x00\n!", Position{11, 2, 1}, "expected ','"},
		{"Node (p = //8, q = AB\ntrue) {}", Position{9, 1, 10}, "ambiguous property boundary: declare the property type"},
		{"N(p= /*\n*/ !!!){}", Position{4, 1, 5}, "invalid property literal"},
	} {
		_, err := ParseBytes([]byte(tc.src))
		if e, ok := err.(*Error); !ok || e.Position != tc.pos || e.Message != tc.msg {
			t.Errorf("%q: got %#v, want %+v %q", tc.src, err, tc.pos, tc.msg)
		}
	}
}

func TestMemoryPositions(t *testing.T) {
	src := "\r\n/*π*/N(p=\"a\" /*\n*/ \"b\",\n q=true){ //x\n M{}}"
	d, err := ParseBytes([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	n := d.Roots[0]
	got := []Position{n.Position, n.Properties[0].Position, n.Properties[1].Position, n.Children[0].Position}
	want := []Position{{8, 2, 7}, {10, 2, 9}, {28, 4, 2}, {42, 5, 2}}
	for i, p := range got {
		if p != want[i] {
			t.Errorf("position %d = %+v, want %+v", i, p, want[i])
		}
	}
}
