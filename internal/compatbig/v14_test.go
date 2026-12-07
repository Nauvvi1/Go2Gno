package big

import (
	"fmt"
	std "math/big"
	"math/rand"
	"testing"
)

func TestV14FloatDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(140014))
	for i := 0; i < 320; i++ {
		t.Run(fmt.Sprintf("case%03d", i), func(t *testing.T) {
			p := uint(2 + rng.Intn(255))
			a := int64(rng.Intn(2000001) - 1000000)
			b := int64(rng.Intn(999999) + 1)
			d := rng.Intn(25)
			x, y := new(Float).SetPrec(p).SetInt64(a), new(Float).SetPrec(p).SetInt64(b)
			sx, sy := new(std.Float).SetPrec(p).SetInt64(a), new(std.Float).SetPrec(p).SetInt64(b)
			check := func(g *Float, w *std.Float) {
				t.Helper()
				if g.Text('f', d) != w.Text('f', d) || g.Prec() != w.Prec() {
					t.Fatalf("p=%d a=%d b=%d: %s != %s", p, a, b, g.Text('f', d), w.Text('f', d))
				}
			}
			check(x, sx)
			check(y, sy)
			check(new(Float).SetPrec(p).Add(x, y), new(std.Float).SetPrec(p).Add(sx, sy))
			check(new(Float).SetPrec(p).Sub(x, y), new(std.Float).SetPrec(p).Sub(sx, sy))
			check(new(Float).SetPrec(p).Mul(x, y), new(std.Float).SetPrec(p).Mul(sx, sy))
			check(new(Float).SetPrec(p).Quo(x, y), new(std.Float).SetPrec(p).Quo(sx, sy))
			check(new(Float).SetPrec(p).Sqrt(y), new(std.Float).SetPrec(p).Sqrt(sy))
			r := new(Rat).SetFrac64(a, b)
			sr := std.NewRat(a, b)
			check(new(Float).SetPrec(p).SetRat(r), new(std.Float).SetPrec(p).SetRat(sr))
			x.SetPrec(p / 2)
			sx.SetPrec(p / 2)
			check(x, sx)
		})
	}
}
