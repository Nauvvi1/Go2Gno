package mathutil

import "testing"

func TestClamp(t *testing.T) {
	if Clamp(20, 1, 10) != 10 || Clamp(0, 1, 10) != 1 || Clamp(5, 10, 1) != 1 || Largest != 24 {
		t.Fatal("unexpected result")
	}
}
