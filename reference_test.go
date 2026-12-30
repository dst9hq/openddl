package openddl

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestSparseResolver(t *testing.T) {
	d := parse(t, "N %x{} N $a{N %x{N %child{}} N{} } N $b{N %x{} N{}} N{}")
	r, err := d.Resolver()
	if err != nil {
		t.Fatal(err)
	}
	root, a, b, empty := d.Roots[0], d.Roots[1], d.Roots[2], d.Roots[3]
	ax, bx := a.Children[0], b.Children[0]
	if len(r.index.locals) != 4 || len(r.index.parents) != 9 {
		t.Fatalf("scopes=%d members=%d", len(r.index.locals), len(r.index.parents))
	}
	for _, tc := range []struct {
		from *Structure
		path string
		want *Structure
	}{
		{a, "%x", root}, {empty, "%x", root}, {a.Children[1], "%x", ax}, {b.Children[1], "%x", bx},
		{nil, "$a %x %child", ax.Children[0]}, {ax, "%x %child", ax.Children[0]}, {empty, "$b", b},
	} {
		got, err := r.Resolve(tc.from, Reference{Parts: strings.Fields(tc.path)})
		if err != nil || got != tc.want {
			t.Fatalf("%s: got %p, %v want %p", tc.path, got, err, tc.want)
		}
	}
	for _, tc := range []struct {
		from *Structure
		path string
	}{
		{nil, "%x"}, {&Structure{}, "$a"}, {&Structure{}, "%x"}, {nil, "$b %x %child"}, {ax.Children[0], "%x"},
	} {
		if _, err := r.Resolve(tc.from, Reference{Parts: strings.Fields(tc.path)}); err == nil {
			t.Fatalf("accepted %s", tc.path)
		}
	}
	if v, err := r.Resolve(&Structure{}, Reference{}); v != nil || err != nil {
		t.Fatal("null reference changed")
	}
}

func TestIndexValidation(t *testing.T) {
	loop := &Structure{Type: "N"}
	loop.Children = []*Structure{loop}
	shared := &Structure{Type: "N"}
	node := func(name string, children ...*Structure) *Structure {
		return &Structure{Type: "N", Name: name, Children: children}
	}
	repeated := "structure occurs more than once in containment tree"
	for _, tc := range []struct {
		roots []*Structure
		want  string
	}{
		{[]*Structure{nil}, "nil structure"},
		{[]*Structure{loop}, repeated},
		{[]*Structure{shared, shared}, repeated},
		{[]*Structure{node("", shared), node("", shared)}, repeated},
		{[]*Structure{node("x")}, "invalid structure name \"x\""},
		{[]*Structure{node("$x"), node("", node("$x"))}, "duplicate global name $x"},
		{[]*Structure{node("", node("%x"), node("%x"))}, "duplicate local name %x"},
	} {
		d := &Document{Roots: tc.roots}
		_, a := d.Resolver()
		_, b := Marshal(d)
		for _, err := range []error{a, b} {
			if err == nil || err.Error() != tc.want {
				t.Errorf("got %v, want %s", err, tc.want)
			}
		}
	}
	for src, msg := range map[string]string{
		"N $x{} N{N $x{}}": "duplicate global name $x",
		"N %x{} N %x{}":    "duplicate local name %x",
		"N{N %x{} N %x{}}": "duplicate local name %x",
	} {
		if _, err := ParseBytes([]byte(src)); err == nil || err.Error() != msg {
			t.Errorf("%s: %v", src, err)
		}
	}
}

func TestIndexDepth(t *testing.T) {
	d := parse(t, strings.Repeat("N{", MaxDepth)+strings.Repeat("}", MaxDepth))
	if _, err := d.Resolver(); err != nil {
		t.Fatal(err)
	}
	if _, err := Marshal(d); err != nil {
		t.Fatal(err)
	}
	d.Roots = []*Structure{{Type: "N", Children: d.Roots}}
	_, a := d.Resolver()
	_, b := Marshal(d)
	for _, err := range []error{a, b} {
		if err == nil || err.Error() != "containment nesting exceeds limit" {
			t.Fatalf("depth: %v", err)
		}
	}
}

func TestUnnamedIndexStorage(t *testing.T) {
	d := parse(t, strings.Repeat("N{}", 4096))
	r, err := d.Resolver()
	if err != nil {
		t.Fatal(err)
	}
	if r.index.globals != nil || r.index.locals != nil || len(r.index.parents) != len(d.Roots) {
		t.Fatal("unexpected unnamed index")
	}
	i, err := d.index(parsedNames)
	if err != nil || i.parents != nil || i.locals != nil || i.globals != nil {
		t.Fatal("unnecessary parse tables")
	}
}

func TestIndexBudgets(t *testing.T) {
	if os.Getenv("OPENDDL_BUDGETS") != "1" {
		t.Skip("run make budgets")
	}
	d := parse(t, strings.Repeat("N{}", MaxStructures))
	if _, err := d.Resolver(); err != nil {
		t.Fatal(err)
	}
	d.Roots = append(d.Roots, &Structure{Type: "N"})
	_, a := d.Resolver()
	_, b := Marshal(d)
	for _, err := range []error{a, b} {
		if err == nil || err.Error() != fmt.Sprintf("structure count exceeds %d", MaxStructures) {
			t.Fatalf("count: %v", err)
		}
	}
}
