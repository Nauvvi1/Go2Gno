package big

import (
	std "math/big"
	"math/rand"
	"testing"
)

func TestV10BitwiseDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(1010))
	for i := 0; i < 2000; i++ {
		a, b := make([]byte, rng.Intn(100)), make([]byte, rng.Intn(100))
		rng.Read(a)
		rng.Read(b)
		x, y := new(std.Int).SetBytes(a), new(std.Int).SetBytes(b)
		if i&1 != 0 {
			x.Neg(x)
		}
		if i&2 != 0 {
			y.Neg(y)
		}
		xx, _ := new(Int).SetString(x.String(), 10)
		yy, _ := new(Int).SetString(y.String(), 10)
		want := []string{new(std.Int).And(x, y).String(), new(std.Int).Or(x, y).String(), new(std.Int).Xor(x, y).String(), new(std.Int).AndNot(x, y).String(), new(std.Int).Not(x).String()}
		got := []string{new(Int).And(xx, yy).String(), new(Int).Or(xx, yy).String(), new(Int).Xor(xx, yy).String(), new(Int).AndNot(xx, yy).String(), new(Int).Not(xx).String()}
		for j, v := range got {
			if v != want[j] {
				t.Fatalf("%d/%d got %s want %s", i, j, v, want[j])
			}
		}
		if xx.And(xx, yy).String() != want[0] {
			t.Fatal("alias", i)
		}
	}
}
