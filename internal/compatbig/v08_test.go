package big

import (
	"fmt"
	std "math/big"
	"math/rand"
	"testing"
)

func TestV08IntExtended(t *testing.T) {
	rng := rand.New(rand.NewSource(808))
	for i := 0; i < 600; i++ {
		raw := make([]byte, 1+rng.Intn(32))
		rng.Read(raw)
		x := new(std.Int).SetBytes(raw)
		if i%2 == 0 {
			x.Neg(x)
		}
		y := std.NewInt(int64(rng.Intn(20001) - 10000))
		if y.Sign() == 0 {
			y.SetInt64(1)
		}
		X, Y := from(x), from(y)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			for _, j := range []int{0, 1, 31, 32, 63, 64, 127, 255, 300} {
				if X.Bit(j) != x.Bit(j) {
					t.Fatal("bit", j)
				}
				for b := uint(0); b < 2; b++ {
					check(t, new(Int).SetBit(X, j, b), new(std.Int).SetBit(x, j, b))
				}
			}
			if X.TrailingZeroBits() != x.TrailingZeroBits() {
				t.Fatal("trailing zeros")
			}
			buf := make([]byte, 40)
			want := make([]byte, 40)
			for j := range buf {
				buf[j] = 255
			}
			if string(X.FillBytes(buf)) != string(x.FillBytes(want)) {
				t.Fatal("fill bytes")
			}
			a, b := new(Int), new(Int)
			g := new(Int).GCD(a, b, X, Y)
			check(t, g, new(std.Int).GCD(nil, nil, x, y))
			if new(Int).Add(new(Int).Mul(a, X), new(Int).Mul(b, Y)).Cmp(g) != 0 {
				t.Fatal("bezout")
			}
			e := std.NewInt(int64(i%13 - 4))
			m := new(std.Int).Abs(y)
			if i%7 == 0 {
				m = nil
			}
			var M *Int
			if m != nil {
				M = from(m)
			}
			got, w := new(Int).Exp(X, from(e), M), new(std.Int).Exp(x, e, m)
			if (got == nil) != (w == nil) {
				t.Fatal("exp nil")
			}
			if got != nil {
				check(t, got, w)
			}
			got, w = new(Int).ModInverse(X, Y), new(std.Int).ModInverse(x, y)
			if (got == nil) != (w == nil) {
				t.Fatal("inverse nil")
			}
			if got != nil {
				check(t, got, w)
			}
			check(t, new(Int).Sqrt(new(Int).Abs(X)), new(std.Int).Sqrt(new(std.Int).Abs(x)))
			alias := from(x)
			check(t, alias.Exp(alias, NewInt(3), nil), new(std.Int).Exp(x, std.NewInt(3), nil))
		})
	}
}
func TestV08RationalDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(809))
	for i := 0; i < 800; i++ {
		a, b, c, d := rng.Int63n(1<<32)-(1<<31), rng.Int63n(1<<32)+1, rng.Int63n(1<<32)-(1<<31), rng.Int63n(1<<32)+1
		if i%2 == 0 {
			b = -b
		}
		if c == 0 {
			c = 1
		}
		x, y := std.NewRat(a, b), std.NewRat(c, d)
		X, Y := NewRat(a, b), NewRat(c, d)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			chk := func(z *Rat, w *std.Rat) {
				t.Helper()
				if z.String() != w.String() || z.RatString() != w.RatString() {
					t.Fatalf("got %s want %s", z, w)
				}
			}
			chk(X, x)
			chk(new(Rat).Add(X, Y), new(std.Rat).Add(x, y))
			chk(new(Rat).Sub(X, Y), new(std.Rat).Sub(x, y))
			chk(new(Rat).Mul(X, Y), new(std.Rat).Mul(x, y))
			chk(new(Rat).Quo(X, Y), new(std.Rat).Quo(x, y))
			chk(new(Rat).Inv(X), new(std.Rat).Inv(x))
			if X.Cmp(Y) != x.Cmp(y) || X.Sign() != x.Sign() || X.IsInt() != x.IsInt() {
				t.Fatal("compare")
			}
			for _, p := range []int{-3, 0, 1, 2, 6, 16} {
				if X.FloatString(p) != x.FloatString(p) {
					t.Fatal("round", p, X.FloatString(p), x.FloatString(p))
				}
			}
			alias := new(Rat).Set(X)
			chk(alias.Add(alias, Y), new(std.Rat).Add(x, y))
			alias.Set(Y)
			chk(alias.Quo(X, alias), new(std.Rat).Quo(x, y))
		})
	}
}
func TestV08RationalParse(t *testing.T) {
	for _, s := range []string{"0", "-0", "+0", "1/2", "-8/16", "1/0", "1/-2", "1/+2", "0x10/0b100", "077/3", "077", ".1", "1.", "1.25e-3", "-1.25E+2", "0x1.8p2", "0b1.01p2", "0o7.4p-1", "0x_1.8p+2", "1_2.3_4e1_2", "1_.2", "1._2", "1e_1", "1e+", "1e", "+", ".", "0x", "0x.1", "0b.1", " 1", "1 ", "1/2/3", "1e2.3", "1p2", "0b1e2", "0x1e2", "0x1.8", "1.2/3", "1_", "1__2"} {
		t.Run(s, func(t *testing.T) {
			a, ok := new(Rat).SetString(s)
			b, want := new(std.Rat).SetString(s)
			if ok != want || ok && a.String() != b.String() {
				t.Fatalf("%q: %v %v versus %v %v", s, a, ok, b, want)
			}
		})
	}
}
