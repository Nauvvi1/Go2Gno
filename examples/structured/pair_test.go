package structured

import "testing"

func check(t testing.TB) {
	if !SelfTest() {
		t.Errorf("specialization behavior changed")
	}
}
func TestPair(t *testing.T) { check(t) }
