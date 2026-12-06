package big

import (
	"fmt"
	std "math/big"
	"math/rand"
	"testing"
)

func from(x *std.Int) *Int {
	z, ok := new(Int).SetString(x.String(), 10)
	if !ok {
		panic("parse")
	}
	return z
}
func check(t *testing.T, got *Int, want *std.Int) {
	t.Helper()
	if got.String() != want.String() {
		t.Fatalf("got %s want %s", got.String(), want.String())
	}
}
func TestDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(2026))
	for i := 0; i < 500; i++ {
		a := make([]byte, 1+rng.Intn(80))
		b := make([]byte, 1+rng.Intn(60))
		rng.Read(a)
		rng.Read(b)
		x, y := new(std.Int).SetBytes(a), new(std.Int).SetBytes(b)
		if i&1 != 0 {
			x.Neg(x)
		}
		if i&2 != 0 {
			y.Neg(y)
		}
		if y.Sign() == 0 {
			y.SetInt64(1)
		}
		X, Y := from(x), from(y)
		t.Run(fmt.Sprintf("case_%03d", i), func(t *testing.T) {
			check(t, new(Int).Add(X, Y), new(std.Int).Add(x, y))
			check(t, new(Int).Sub(X, Y), new(std.Int).Sub(x, y))
			check(t, new(Int).Mul(X, Y), new(std.Int).Mul(x, y))
			check(t, new(Int).Quo(X, Y), new(std.Int).Quo(x, y))
			check(t, new(Int).Rem(X, Y), new(std.Int).Rem(x, y))
			check(t, new(Int).Div(X, Y), new(std.Int).Div(x, y))
			check(t, new(Int).Mod(X, Y), new(std.Int).Mod(x, y))
			q, r := new(Int), new(Int)
			a, b := new(std.Int), new(std.Int)
			q.QuoRem(X, Y, r)
			a.QuoRem(x, y, b)
			check(t, q, a)
			check(t, r, b)
			q.DivMod(X, Y, r)
			a.DivMod(x, y, b)
			check(t, q, a)
			check(t, r, b)
			check(t, new(Int).Lsh(X, uint(i%129)), new(std.Int).Lsh(x, uint(i%129)))
			check(t, new(Int).Rsh(X, uint(i%129)), new(std.Int).Rsh(x, uint(i%129)))
			if X.Sign() != x.Sign() || X.Cmp(Y) != x.Cmp(y) || X.CmpAbs(Y) != x.CmpAbs(y) || X.BitLen() != x.BitLen() || X.IsInt64() != x.IsInt64() || X.IsUint64() != x.IsUint64() || string(X.Bytes()) != string(x.Bytes()) {
				t.Fatal("comparison")
			}
			for _, base := range []int{2, 8, 10, 16, 36, 62} {
				if X.Text(base) != x.Text(base) {
					t.Fatal("text")
				}
				v, ok := new(Int).SetString(x.Text(base), base)
				if !ok {
					t.Fatal("parse")
				}
				check(t, v, x)
			}
			z := from(x)
			z.Add(z, Y)
			check(t, z, new(std.Int).Add(x, y))
			z = from(y)
			z.Mul(X, z)
			check(t, z, new(std.Int).Mul(x, y))
			check(t, new(Int).SetBytes(x.Bytes()), new(std.Int).Abs(x))
		})
	}
}
func TestParsing(t *testing.T) {
	for _, s := range []string{"", "0", "-0", "+0", "-9223372036854775808", "18446744073709551615", "0xff", "0x_ff", "0b_101", "0o_17", "0_7", "0123", "0_", "_1", "1__2", "1_2", "0x", "0x__1", "+", "-", "+_1", " 1", "1 ", "z", "Z", "-abc"} {
		for _, base := range []int{0, 2, 8, 10, 16, 36, 62} {
			a, ok := new(Int).SetString(s, base)
			b, want := new(std.Int).SetString(s, base)
			if ok != want {
				t.Fatalf("%q base %d: %v vs %v", s, base, ok, want)
			}
			if ok {
				check(t, a, b)
			}
		}
	}
	for _, v := range []int64{0, 1, -1, 9223372036854775807, -9223372036854775808} {
		a, b := NewInt(v), std.NewInt(v)
		check(t, a, b)
		if a.Int64() != v || !a.IsInt64() {
			t.Fatal(v)
		}
	}
}
