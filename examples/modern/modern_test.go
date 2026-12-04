package modern

import "testing"

func TestModern(t *testing.T) {
	if SumInt(4, 5) != 9 || SumInt64(8, 3) != 11 || Triangle(6) != 15 {
		t.Fatal("numeric migration")
	}
	Put("key", 17)
	if v, ok := Get("key"); !ok || v != 17 {
		t.Fatal("map lookup")
	}
	Remove("key")
	if _, ok := Get("key"); ok {
		t.Fatal("map delete")
	}
	original := []int{4, 1, 2, -1}
	out := Sorted(original)
	if out[0] != -1 || out[1] != 1 || out[2] != 2 || out[3] != 4 || original[0] != 4 {
		t.Fatal("sort migration")
	}
}
