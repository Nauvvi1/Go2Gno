package v05

import "testing"

func TestValue(t *testing.T) {
	n, s, h := Value()
	if n != 17 || s != 55 || h != "-0000009" {
		t.Errorf("unexpected: %d %d %s", n, s, h)
	}
}
