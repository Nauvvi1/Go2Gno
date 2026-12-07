package big

import "math"

// Float is a finite binary, round-to-nearest-even compatibility subset.
// A rational is retained after rounding to the requested binary precision.
// The precision and exponent bounds prevent unbounded allocation in Gno.
// Infinity, alternative rounding modes and non-fixed text formats are not
// emulated. The converter rejects unsupported methods and formats.
type Float struct {
	value        Rat
	prec         uint
	acc          Accuracy
	negativeZero bool
}

const floatMaxPrecision uint = 4096
const floatMaxScale int = 8192

func floatCheckPrecision(p uint) {
	if p > floatMaxPrecision {
		panic("Go2Gno Float precision limit (4096 bits)")
	}
}
func floatCheckScale(e int) {
	if e > floatMaxScale || e < -floatMaxScale {
		panic("Go2Gno Float exponent limit")
	}
}
func (x *Float) Prec() uint       { return x.prec }
func (x *Float) Sign() int        { return x.value.Sign() }
func (x *Float) Signbit() bool    { return x.Sign() < 0 || x.Sign() == 0 && x.negativeZero }
func (x *Float) Cmp(y *Float) int { return x.value.Cmp(&y.value) }
func (z *Float) Acc() Accuracy    { return z.acc }

// floor(log2(n/d)) for positive integer numerator and denominator.
func floatExponent(n, d *Int) int {
	e := n.BitLen() - d.BitLen()
	floatCheckScale(e)
	if e >= 0 {
		if n.Cmp(new(Int).Lsh(d, uint(e))) < 0 {
			e--
		}
	} else {
		if new(Int).Lsh(n, uint(-e)).Cmp(d) < 0 {
			e--
		}
	}
	return e
}
func floatScale(n, d *Int, shift int) (*Int, *Int) {
	// The sqrt comparison can require twice the ordinary scale.
	if shift > 2*floatMaxScale || shift < -2*floatMaxScale {
		panic("Go2Gno Float scale limit")
	}
	if shift >= 0 {
		return new(Int).Lsh(n, uint(shift)), new(Int).Set(d)
	}
	return new(Int).Set(n), new(Int).Lsh(d, uint(-shift))
}
func floatRounded(n, d *Int) (*Int, Accuracy) {
	q, r := new(Int), new(Int)
	q.QuoRem(n, d, r)
	if r.Sign() == 0 {
		return q, Exact
	}
	c := new(Int).Lsh(r, 1).Cmp(d)
	if c > 0 || c == 0 && q.Bit(0) == 1 {
		q.Add(q, NewInt(1))
		return q, Above
	}
	return q, Below
}
func (z *Float) putBinary(q *Int, shift int, neg bool, acc Accuracy) *Float {
	n, d := floatScale(q, NewInt(1), -shift)
	if neg {
		n.Neg(n)
		acc = -acc
	}
	z.value.SetFrac(n, d)
	z.negativeZero = neg && q.Sign() == 0
	z.acc = acc
	return z
}
func (z *Float) roundValue(x *Rat, negZero bool) *Float {
	if x.Sign() == 0 {
		z.value.SetInt64(0)
		z.negativeZero = negZero
		z.acc = Exact
		return z
	}
	if z.prec == 0 {
		panic("Go2Gno Float zero precision")
	}
	floatCheckPrecision(z.prec)
	n, d := new(Int).Abs(x.Num()), x.Denom()
	e := floatExponent(n, d)
	shift := int(z.prec) - 1 - e
	a, b := floatScale(n, d, shift)
	q, acc := floatRounded(a, b)
	return z.putBinary(q, shift, x.Sign() < 0, acc)
}
func (z *Float) SetPrec(p uint) *Float {
	floatCheckPrecision(p)
	old := z.prec
	z.prec = p
	z.acc = Exact
	if p == 0 {
		if z.Sign() != 0 {
			neg := z.Signbit()
			z.value.SetInt64(0)
			z.negativeZero = neg
			if neg {
				z.acc = Above
			} else {
				z.acc = Below
			}
		}
		return z
	}
	if old > p {
		return z.roundValue(new(Rat).Set(&z.value), z.negativeZero)
	}
	return z
}
func (z *Float) SetInt64(x int64) *Float {
	if z.prec == 0 {
		z.prec = 64
	}
	return z.roundValue(new(Rat).SetInt64(x), false)
}
func (z *Float) SetUint64(x uint64) *Float {
	if z.prec == 0 {
		z.prec = 64
	}
	return z.roundValue(new(Rat).SetUint64(x), false)
}
func (z *Float) SetInt(x *Int) *Float {
	if z.prec == 0 {
		z.prec = 64
		if x.BitLen() > 64 {
			z.prec = uint(x.BitLen())
		}
	}
	return z.roundValue(new(Rat).SetInt(x), false)
}
func (z *Float) SetRat(x *Rat) *Float {
	if z.prec == 0 {
		z.prec = 64
		if uint(x.Num().BitLen()) > z.prec {
			z.prec = uint(x.Num().BitLen())
		}
		if uint(x.Denom().BitLen()) > z.prec {
			z.prec = uint(x.Denom().BitLen())
		}
	}
	return z.roundValue(x, false)
}
func (z *Float) SetFloat64(x float64) *Float {
	if z.prec == 0 {
		z.prec = 53
	}
	r := new(Rat).SetFloat64(x)
	if r == nil {
		panic("Go2Gno Float supports finite values only")
	}
	return z.roundValue(r, math.Signbit(x))
}
func NewFloat(x float64) *Float { return new(Float).SetFloat64(x) }
func (z *Float) Set(x *Float) *Float {
	if z.prec == 0 {
		z.prec = x.prec
	}
	return z.roundValue(new(Rat).Set(&x.value), x.negativeZero)
}
func (z *Float) Abs(x *Float) *Float {
	if z.prec == 0 {
		z.prec = x.prec
	}
	return z.roundValue(new(Rat).Abs(&x.value), false)
}
func (z *Float) Neg(x *Float) *Float {
	if z.prec == 0 {
		z.prec = x.prec
	}
	return z.roundValue(new(Rat).Neg(&x.value), !x.Signbit())
}
func (z *Float) binaryPrec(x, y *Float) {
	if z.prec == 0 {
		z.prec = x.prec
		if y.prec > z.prec {
			z.prec = y.prec
		}
	}
}
func (z *Float) Add(x, y *Float) *Float {
	z.binaryPrec(x, y)
	neg := x.Signbit() && y.Signbit()
	return z.roundValue(new(Rat).Add(&x.value, &y.value), neg)
}
func (z *Float) Sub(x, y *Float) *Float {
	z.binaryPrec(x, y)
	neg := x.Signbit() && !y.Signbit()
	return z.roundValue(new(Rat).Sub(&x.value, &y.value), neg)
}
func (z *Float) Mul(x, y *Float) *Float {
	z.binaryPrec(x, y)
	neg := x.Signbit() != y.Signbit()
	return z.roundValue(new(Rat).Mul(&x.value, &y.value), neg)
}
func (z *Float) Quo(x, y *Float) *Float {
	z.binaryPrec(x, y)
	if y.Sign() == 0 {
		panic("Go2Gno Float division by zero is outside the finite profile")
	}
	neg := x.Signbit() != y.Signbit()
	return z.roundValue(new(Rat).Quo(&x.value, &y.value), neg)
}

// Correctly rounded square root: calculate the integer square root of the
// scaled rational, then compare to the exact midpoint squared. No float64
// approximation, Newton iteration on host floats, or test-specific constants.
func (z *Float) Sqrt(x *Float) *Float {
	if z.prec == 0 {
		z.prec = x.prec
	}
	floatCheckPrecision(z.prec)
	if x.Sign() < 0 {
		panic("square root of negative number")
	}
	if x.Sign() == 0 {
		return z.roundValue(new(Rat), x.Signbit())
	}
	n, d := new(Int).Abs(x.value.Num()), x.value.Denom()
	e := floatExponent(n, d)
	half := e / 2
	if e < 0 && e%2 != 0 {
		half--
	}
	shift := int(z.prec) - 1 - half
	a, b := floatScale(n, d, 2*shift)
	q := new(Int).Sqrt(new(Int).Quo(a, b))
	midpoint := new(Int).Add(new(Int).Lsh(q, 1), NewInt(1))
	c := new(Int).Lsh(a, 2).Cmp(new(Int).Mul(new(Int).Mul(midpoint, midpoint), b))
	if c > 0 || c == 0 && q.Bit(0) == 1 {
		q.Add(q, NewInt(1))
	}
	// Go documents Acc after Sqrt as undefined; use Exact here.
	return z.putBinary(q, shift, false, Exact)
}
func (x *Float) Float64() (float64, Accuracy) {
	if x.Sign() == 0 && x.negativeZero {
		return math.Float64frombits(uint64(1) << 63), Exact
	}
	b, a := floatBits(x.value.Num(), x.value.Denom(), 52, 11)
	return math.Float64frombits(b), a
}
func (x *Float) Float32() (float32, Accuracy) {
	if x.Sign() == 0 && x.negativeZero {
		return math.Float32frombits(uint32(1) << 31), Exact
	}
	b, a := floatBits(x.value.Num(), x.value.Denom(), 23, 8)
	return math.Float32frombits(uint32(b)), a
}
func (x *Float) Text(format byte, precision int) string {
	if format != 'f' || precision < 0 || precision > 4096 {
		panic("Go2Gno Float.Text supports fixed format and precision 0..4096")
	}
	scale := new(Int).Exp(NewInt(10), NewInt(int64(precision)), nil)
	a := new(Int).Mul(new(Int).Abs(x.value.Num()), scale)
	q, _ := floatRounded(a, x.value.Denom())
	s := q.String()
	if precision > 0 {
		for len(s) <= precision {
			s = "0" + s
		}
		s = s[:len(s)-precision] + "." + s[len(s)-precision:]
	}
	if x.Signbit() {
		return "-" + s
	}
	return s
}
