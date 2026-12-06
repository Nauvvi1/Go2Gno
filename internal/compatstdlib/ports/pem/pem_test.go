package pem

import (
	"bytes"
	std "encoding/pem"
	"math/rand"
	"reflect"
	"testing"
)

func TestV10PEMDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(1010))
	for i := 0; i < 1000; i++ {
		raw := make([]byte, rng.Intn(2048))
		rng.Read(raw)
		headers := map[string]string{"Z": "x", "A": "y"}
		if i%3 == 0 {
			headers["Proc-Type"] = "4,ENCRYPTED"
		}
		if i%5 == 0 {
			headers = map[string]string{}
		}
		a := std.EncodeToMemory(&std.Block{Type: "TEST", Headers: headers, Bytes: raw})
		b := EncodeToMemory(&Block{Type: "TEST", Headers: headers, Bytes: raw})
		if !bytes.Equal(a, b) {
			t.Fatal(i)
		}
		for _, p := range [][]byte{a, append([]byte("prefix\n"), append(a, []byte("tail")...)...), raw} {
			x, r := std.Decode(p)
			y, s := Decode(p)
			if (x == nil) != (y == nil) || !bytes.Equal(r, s) {
				t.Fatal(i)
			}
			if x != nil && (x.Type != y.Type || !reflect.DeepEqual(x.Headers, y.Headers) || !bytes.Equal(x.Bytes, y.Bytes)) {
				t.Fatal(i)
			}
		}
	}
}
