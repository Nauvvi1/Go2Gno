package advanced

import "testing"

func TestNested(t *testing.T) {
	if Nested() != 42 {
		t.Errorf("nested generic result: %d", Nested())
	}
}
func TestDecode(t *testing.T) {
	if Decode([]byte(`"a\u0042"`)) != "aB" || Decode([]byte(`"\uD83D\uDE00"`)) != "😀" || Decode([]byte(`"\uZZZZ"`)) != "unchanged" {
		t.Errorf("JSON string decode failed")
	}
}
func TestDescribe(t *testing.T) {
	if Describe(-42, "value") != "value: -42" {
		t.Errorf("format failed")
	}
}
