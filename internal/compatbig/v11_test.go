package big

import (
	"math"
	std "math/big"
	"math/rand"
	"testing"
)

func TestV11IEEE(t *testing.T) {
	rng := rand.New(rand.NewSource(1100))
	for i := 0; i < 600; i++ {
		raw := make([]byte, 1+rng.Intn(160))
		rng.Read(raw)
		x := new(std.Int).SetBytes(raw)
		if i&1 != 0 {
			x.Neg(x)
		}
		a, b := x.Float64()
		c, d := from(x).Float64()
		if math.Float64bits(a) != math.Float64bits(c) || int(b) != int(d) {
			t.Fatalf("int %d: %v %v %v %v", i, a, b, c, d)
		}
		den := new(std.Int).Lsh(std.NewInt(int64(1+rng.Intn(127))), uint(rng.Intn(1500)))
		r := new(std.Rat).SetFrac(x, den)
		R := new(Rat).SetFrac(from(x), from(den))
		af, ae := r.Float64()
		cf, ce := R.Float64()
		if math.Float64bits(af) != math.Float64bits(cf) || ae != ce {
			t.Fatalf("rat64 %d %v %v %v %v", i, af, cf, ae, ce)
		}
		a32, e32 := r.Float32()
		c32, f32 := R.Float32()
		if math.Float32bits(a32) != math.Float32bits(c32) || e32 != f32 {
			t.Fatalf("rat32 %d %v %v %v %v %s", i, a32, c32, e32, f32, r.RatString())
		}
		v := math.Float64frombits(rng.Uint64())
		want, got := new(std.Rat).SetFloat64(v), new(Rat).SetFloat64(v)
		if (want == nil) != (got == nil) {
			t.Fatal(v)
		}
		if want != nil && want.RatString() != got.RatString() {
			t.Fatal(v, want, got)
		}
		at, _ := x.MarshalText()
		ct, _ := from(x).MarshalText()
		if string(at) != string(ct) {
			t.Fatal("marshal int")
		}
		aj, _ := x.MarshalJSON()
		cj, _ := from(x).MarshalJSON()
		if string(aj) != string(cj) {
			t.Fatal("marshal json")
		}
		var u Int
		if e := u.UnmarshalText(at); e != nil || u.String() != x.String() {
			t.Fatal("unmarshal int", e)
		}
		rt, _ := r.MarshalText()
		ct, _ = R.MarshalText()
		if string(rt) != string(ct) {
			t.Fatal("marshal rat")
		}
		var rr Rat
		if e := rr.UnmarshalText(rt); e != nil || rr.RatString() != r.RatString() {
			t.Fatal("unmarshal rat", e)
		}
	}
	// Exact ties at both extremes, signed zero, normal/subnormal transition.
	for _, shift := range []int{24, 25, 53, 54, 1022, 1023, 1074, 1075, 1076, 1100} {
		for _, m := range []int64{-5, -3, -1, 1, 3, 5} {
			r := new(std.Rat).SetFrac(std.NewInt(m), new(std.Int).Lsh(std.NewInt(1), uint(shift)))
			R := new(Rat).SetFrac(NewInt(m), new(Int).Lsh(NewInt(1), uint(shift)))
			a, b := r.Float64()
			c, d := R.Float64()
			if math.Float64bits(a) != math.Float64bits(c) || b != d {
				t.Fatal(shift, m, a, b, c, d)
			}
			a32, b32 := r.Float32()
			c32, d32 := R.Float32()
			if math.Float32bits(a32) != math.Float32bits(c32) || b32 != d32 {
				t.Fatal(shift, m, a32, b32, c32, d32)
			}
		}
	}
}
