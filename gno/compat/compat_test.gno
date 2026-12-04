package compat

import "testing"

func TestBounds(t *testing.T) {
	if ClampInt(20, 1, 10) != 10 || ClampInt(-1, 1, 10) != 1 || ClampInt(5, 1, 10) != 5 || ClampInt(5, 10, 1) != 1 {
		t.Fatal("bounds mismatch")
	}
	if MinString("b", "a") != "a" || MaxString("a", "b") != "b" {
		t.Fatal("string order")
	}
}
func TestCollections(t *testing.T) {
	a := []int{1, 2, 3}
	b := CloneInts(a)
	ReverseInts(b)
	if !EqualInts(b, []int{3, 2, 1}) || a[0] != 1 || !ContainsInt(b, 2) {
		t.Fatal("clone/reverse")
	}
	ClearInts(b)
	if !EqualInts(b, []int{0, 0, 0}) {
		t.Fatal("clear")
	}
	m := map[string]int{"a": 1}
	n := CloneStringInt(m)
	ClearStringInt(n)
	if len(n) != 0 || len(m) != 1 {
		t.Fatal("map clone/clear")
	}
	if CloneInts(nil) != nil || CloneStringInt(nil) != nil {
		t.Fatal("nil semantics")
	}
}
