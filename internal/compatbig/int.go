// Package big implements a bounded-API, arbitrary-precision signed integer.
// It uses only ordinary Go/Gno integer, slice and string operations.
// It is not a replacement for math/big's complete API or crypto implementation.
package big

import (
	"errors"
	"math"
	"strconv"
)

// Int uses little-endian magnitude words. Its zero value is zero. Arithmetic
// constructs new backing storage, including when a receiver aliases an input.
type Int struct {
	neg   bool
	words []uint32
}

func norm(a []uint32) []uint32 {
	for len(a) > 0 && a[len(a)-1] == 0 {
		a = a[:len(a)-1]
	}
	return a
}
func clone(a []uint32) []uint32 { return append([]uint32(nil), a...) }
func cmp(a, b []uint32) int {
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	for i := len(a); i > 0; i-- {
		if a[i-1] < b[i-1] {
			return -1
		}
		if a[i-1] > b[i-1] {
			return 1
		}
	}
	return 0
}
func add(a, b []uint32) []uint32 {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	r := make([]uint32, n+1)
	var carry uint64
	for i := 0; i < n; i++ {
		v := carry
		if i < len(a) {
			v += uint64(a[i])
		}
		if i < len(b) {
			v += uint64(b[i])
		}
		r[i] = uint32(v)
		carry = v >> 32
	}
	r[n] = uint32(carry)
	return norm(r)
}

// sub requires a>=b.
func sub(a, b []uint32) []uint32 {
	r := make([]uint32, len(a))
	var borrow uint64
	for i := 0; i < len(a); i++ {
		v := borrow
		if i < len(b) {
			v += uint64(b[i])
		}
		x := uint64(a[i])
		if x < v {
			borrow = 1
		} else {
			borrow = 0
		}
		r[i] = uint32(x - v)
	}
	return norm(r)
}
func mul(a, b []uint32) []uint32 {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	r := make([]uint32, len(a)+len(b))
	for i, x := range a {
		var c uint64
		for j, y := range b {
			v := uint64(x)*uint64(y) + uint64(r[i+j]) + c
			r[i+j] = uint32(v)
			c = v >> 32
		}
		r[i+len(b)] = uint32(c)
	}
	return norm(r)
}
func bitLen(a []uint32) int {
	if len(a) == 0 {
		return 0
	}
	n := (len(a) - 1) * 32
	for v := a[len(a)-1]; v > 0; v >>= 1 {
		n++
	}
	return n
}
func left(a []uint32, n uint) []uint32 {
	if len(a) == 0 {
		return nil
	}
	k := int(n / 32)
	if k < 0 || k > int(^uint(0)>>1)-len(a)-1 {
		panic("big.Int shift too large")
	}
	r := make([]uint32, len(a)+k+1)
	var c uint64
	for i, x := range a {
		v := uint64(x)<<(n%32) | c
		r[i+k] = uint32(v)
		c = v >> 32
	}
	r[len(a)+k] = uint32(c)
	return norm(r)
}
func right(a []uint32, n uint) []uint32 {
	if n/32 >= uint(len(a)) {
		return nil
	}
	k := int(n / 32)
	s := n % 32
	r := make([]uint32, len(a)-k)
	for i := k; i < len(a); i++ {
		r[i-k] = a[i] >> s
		if s != 0 && i+1 < len(a) {
			r[i-k] |= a[i+1] << (32 - s)
		}
	}
	return norm(r)
}

// divMag performs binary long division. This is intentionally simple, not
// constant-time, and should not be used for secret cryptographic values.
func divMag(a, b []uint32) ([]uint32, []uint32) {
	if len(b) == 0 {
		panic("division by zero")
	}
	if cmp(a, b) < 0 {
		return nil, clone(a)
	}
	if len(b) == 1 {
		q := make([]uint32, len(a))
		var rem uint64
		for i := len(a); i > 0; i-- {
			v := rem<<32 | uint64(a[i-1])
			q[i-1] = uint32(v / uint64(b[0]))
			rem = v % uint64(b[0])
		}
		if rem == 0 {
			return norm(q), nil
		}
		return norm(q), []uint32{uint32(rem)}
	}
	shift := bitLen(a) - bitLen(b)
	d := left(b, uint(shift))
	r := clone(a)
	q := make([]uint32, shift/32+1)
	for i := shift; i >= 0; i-- {
		if cmp(r, d) >= 0 {
			r = sub(r, d)
			q[i/32] |= uint32(1) << uint(i%32)
		}
		d = right(d, 1)
	}
	return norm(q), r
}
func (z *Int) put(a []uint32, neg bool) *Int {
	z.words = norm(a)
	z.neg = neg && len(z.words) > 0
	return z
}
func NewInt(x int64) *Int      { return new(Int).SetInt64(x) }
func (z *Int) Set(x *Int) *Int { return z.put(clone(x.words), x.neg) }
func (z *Int) SetInt64(x int64) *Int {
	if x < 0 {
		z.SetUint64(uint64(-(x + 1)) + 1)
		z.neg = true
		return z
	}
	return z.SetUint64(uint64(x))
}
func (z *Int) SetUint64(x uint64) *Int { return z.put([]uint32{uint32(x), uint32(x >> 32)}, false) }
func (x *Int) Sign() int {
	if len(x.words) == 0 {
		return 0
	}
	if x.neg {
		return -1
	}
	return 1
}
func (x *Int) Cmp(y *Int) int {
	sx, sy := x.Sign(), y.Sign()
	if sx < sy {
		return -1
	}
	if sx > sy {
		return 1
	}
	c := cmp(x.words, y.words)
	if sx < 0 {
		return -c
	}
	return c
}
func (x *Int) CmpAbs(y *Int) int { return cmp(x.words, y.words) }
func (z *Int) Abs(x *Int) *Int   { return z.put(clone(x.words), false) }
func (z *Int) Neg(x *Int) *Int   { return z.put(clone(x.words), !x.neg) }
func (z *Int) Add(x, y *Int) *Int {
	if x.neg == y.neg {
		return z.put(add(x.words, y.words), x.neg)
	}
	if cmp(x.words, y.words) >= 0 {
		return z.put(sub(x.words, y.words), x.neg)
	}
	return z.put(sub(y.words, x.words), y.neg)
}
func (z *Int) Sub(x, y *Int) *Int {
	if x.neg != y.neg {
		return z.put(add(x.words, y.words), x.neg)
	}
	if cmp(x.words, y.words) >= 0 {
		return z.put(sub(x.words, y.words), x.neg)
	}
	return z.put(sub(y.words, x.words), !y.neg)
}
func (z *Int) Mul(x, y *Int) *Int { return z.put(mul(x.words, y.words), x.neg != y.neg) }
func (z *Int) Quo(x, y *Int) *Int { q, _ := divMag(x.words, y.words); return z.put(q, x.neg != y.neg) }
func (z *Int) Rem(x, y *Int) *Int { _, r := divMag(x.words, y.words); return z.put(r, x.neg) }
func (z *Int) QuoRem(x, y, r *Int) (*Int, *Int) {
	q, rem := divMag(x.words, y.words)
	qn, rn := x.neg != y.neg, x.neg
	z.put(q, qn)
	r.put(rem, rn)
	return z, r
}
func (z *Int) Div(x, y *Int) *Int {
	q, r := divMag(x.words, y.words)
	neg := x.neg != y.neg
	if x.neg && len(r) > 0 {
		q = add(q, []uint32{1})
	}
	return z.put(q, neg)
}
func (z *Int) Mod(x, y *Int) *Int {
	_, r := divMag(x.words, y.words)
	if x.neg && len(r) > 0 {
		r = sub(y.words, r)
	}
	return z.put(r, false)
}
func (z *Int) DivMod(x, y, m *Int) (*Int, *Int) {
	q, r := divMag(x.words, y.words)
	neg := x.neg != y.neg
	if x.neg && len(r) > 0 {
		q = add(q, []uint32{1})
		r = sub(y.words, r)
	}
	z.put(q, neg)
	m.put(r, false)
	return z, m
}
func (x *Int) Uint64() uint64 {
	if len(x.words) == 0 {
		return 0
	}
	v := uint64(x.words[0])
	if len(x.words) > 1 {
		v |= uint64(x.words[1]) << 32
	}
	return v
}
func (x *Int) Int64() int64 {
	v := int64(x.Uint64())
	if x.neg {
		return -v
	}
	return v
}
func (x *Int) IsUint64() bool { return !x.neg && len(x.words) <= 2 }
func (x *Int) IsInt64() bool {
	if len(x.words) > 2 {
		return false
	}
	v := x.Uint64()
	if x.neg {
		return v <= uint64(1)<<63
	}
	return v < (uint64(1) << 63)
}
func (x *Int) BitLen() int             { return bitLen(x.words) }
func (z *Int) Lsh(x *Int, n uint) *Int { return z.put(left(x.words, n), x.neg) }
func (z *Int) Rsh(x *Int, n uint) *Int {
	r := right(x.words, n)
	if x.neg && cmp(left(r, n), x.words) != 0 {
		r = add(r, []uint32{1})
	}
	return z.put(r, x.neg)
}
func (x *Int) Bytes() []byte {
	n := (x.BitLen() + 7) / 8
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[n-1-i] = byte(x.words[i/4] >> uint((i%4)*8))
	}
	return b
}
func (z *Int) SetBytes(b []byte) *Int {
	a := make([]uint32, (len(b)+3)/4)
	for i := 0; i < len(b); i++ {
		a[i/4] |= uint32(b[len(b)-1-i]) << uint((i%4)*8)
	}
	return z.put(a, false)
}
func (x *Int) String() string {
	if x == nil {
		return "<nil>"
	}
	return x.Text(10)
}

const digits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

func (x *Int) Text(base int) string {
	if base < 2 || base > 62 {
		panic("invalid base")
	}
	if x == nil {
		return "<nil>"
	}
	if x.Sign() == 0 {
		return "0"
	}
	a := clone(x.words)
	out := make([]byte, 0)
	for len(a) > 0 {
		q, r := divMag(a, []uint32{uint32(base)})
		d := uint32(0)
		if len(r) > 0 {
			d = r[0]
		}
		out = append(out, digits[d])
		a = q
	}
	if x.neg {
		out = append(out, '-')
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}
func digit(c byte, base int) int {
	if c >= '0' && c <= '9' {
		return int(c - '0')
	}
	if c >= 'a' && c <= 'z' {
		return int(c-'a') + 10
	}
	if c >= 'A' && c <= 'Z' {
		if base <= 36 {
			return int(c-'A') + 10
		}
		return int(c-'A') + 36
	}
	return -1
}
func (z *Int) SetString(s string, base int) (*Int, bool) {
	if base != 0 && (base < 2 || base > 62) {
		panic("invalid base")
	}
	if len(s) == 0 {
		return nil, false
	}
	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		s = s[1:]
	}
	if len(s) == 0 {
		return nil, false
	}
	auto := base == 0
	prefix := false
	if auto {
		base = 10
		if s[0] == '0' && len(s) > 1 {
			base = 8
			switch s[1] {
			case 'x', 'X':
				base = 16
				prefix = true
			case 'b', 'B':
				base = 2
				prefix = true
			case 'o', 'O':
				base = 8
				prefix = true
			}
			if prefix {
				s = s[2:]
			}
		}
	}
	a := []uint32(nil)
	prev := prefix
	count := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '_' && auto {
			if !prev {
				return nil, false
			}
			prev = false
			continue
		}
		d := digit(c, base)
		if d < 0 || d >= base {
			return nil, false
		}
		a = mul(a, []uint32{uint32(base)})
		if d != 0 {
			a = add(a, []uint32{uint32(d)})
		}
		count++
		prev = true
	}
	if count == 0 || !prev {
		return nil, false
	}
	return z.put(a, neg), true
}

// Bit returns a bit of the infinite two's-complement representation.
func (x *Int) Bit(i int) uint {
	if i < 0 {
		panic("negative bit index")
	}
	if x.neg {
		a := new(Int).Sub(new(Int).Abs(x), NewInt(1))
		return 1 - a.Bit(i)
	}
	if i/32 >= len(x.words) {
		return 0
	}
	return uint((x.words[i/32] >> uint(i%32)) & 1)
}
func (z *Int) SetBit(x *Int, i int, b uint) *Int {
	if i < 0 || b > 1 {
		panic("invalid bit")
	}
	if x.Bit(i) == b {
		return z.Set(x)
	}
	mask := new(Int).Lsh(NewInt(1), uint(i))
	if b == 1 {
		return z.Add(x, mask)
	}
	return z.Sub(x, mask)
}
func (x *Int) TrailingZeroBits() uint {
	if x.Sign() == 0 {
		return 0
	}
	var n uint
	for _, w := range x.words {
		if w == 0 {
			n += 32
			continue
		}
		for w&1 == 0 {
			n++
			w >>= 1
		}
		return n
	}
	return n
}
func (x *Int) FillBytes(buf []byte) []byte {
	b := x.Bytes()
	if len(b) > len(buf) {
		panic("buffer too small")
	}
	for i := range buf {
		buf[i] = 0
	}
	copy(buf[len(buf)-len(b):], b)
	return buf
}
func (z *Int) Append(buf []byte, base int) []byte { return append(buf, z.Text(base)...) }
func (z *Int) GCD(a, b, x, y *Int) *Int {
	r0, r1 := new(Int).Abs(x), new(Int).Abs(y)
	if a == nil && b == nil {
		for r1.Sign() != 0 {
			r0, r1 = r1, new(Int).Rem(r0, r1)
		}
		return z.Set(r0)
	}
	s0, s1 := NewInt(1), NewInt(0)
	t0, t1 := NewInt(0), NewInt(1)
	if r0.Sign() == 0 && r1.Sign() == 0 {
		if a != nil {
			a.SetInt64(0)
		}
		if b != nil {
			b.SetInt64(0)
		}
		return z.SetInt64(0)
	}
	for r1.Sign() != 0 {
		q, r := new(Int), new(Int)
		q.QuoRem(r0, r1, r)
		r0, r1 = r1, r
		s0, s1 = s1, new(Int).Sub(s0, new(Int).Mul(q, s1))
		t0, t1 = t1, new(Int).Sub(t0, new(Int).Mul(q, t1))
	}
	if x.Sign() < 0 {
		s0.Neg(s0)
	}
	if y.Sign() < 0 {
		t0.Neg(t0)
	}
	if a != nil {
		a.Set(s0)
	}
	if b != nil {
		b.Set(t0)
	}
	return z.Set(r0)
}
func (z *Int) ModInverse(x, n *Int) *Int {
	m := new(Int).Abs(n)
	if m.Sign() == 0 {
		panic("division by zero")
	}
	a := new(Int)
	if new(Int).GCD(a, nil, x, m).Cmp(NewInt(1)) != 0 {
		return nil
	}
	return z.Mod(a, m)
}
func (z *Int) Exp(x, y, m *Int) *Int {
	base, e := new(Int).Set(x), new(Int).Abs(y)
	mod := new(Int)
	if m != nil {
		mod.Abs(m)
	}
	if mod.Sign() != 0 {
		if y.Sign() < 0 {
			if base.ModInverse(base, mod) == nil {
				return nil
			}
		} else {
			base.Mod(base, mod)
		}
	} else if y.Sign() < 0 {
		return z.SetInt64(1)
	}
	r := NewInt(1)
	if mod.Sign() != 0 {
		r.Mod(r, mod)
	}
	for i := 0; i < e.BitLen(); i++ {
		if e.Bit(i) != 0 {
			r.Mul(r, base)
			if mod.Sign() != 0 {
				r.Mod(r, mod)
			}
		}
		if i+1 < e.BitLen() {
			base.Mul(base, base)
			if mod.Sign() != 0 {
				base.Mod(base, mod)
			}
		}
	}
	// Match the reference Go 1.23 implementation, which retains the
	// original base sign for negative modular exponents as well.
	if mod.Sign() != 0 && x.Sign() < 0 && y.Sign() < 0 && e.Bit(0) == 1 && r.Sign() != 0 {
		r.Sub(mod, r)
	}
	return z.Set(r)
}
func (z *Int) Sqrt(x *Int) *Int {
	if x.Sign() < 0 {
		panic("square root of negative number")
	}
	if x.Sign() == 0 {
		return z.SetInt64(0)
	}
	r := new(Int).Lsh(NewInt(1), uint((x.BitLen()+1)/2))
	for {
		next := new(Int).Rsh(new(Int).Add(r, new(Int).Quo(x, r)), 1)
		if next.Cmp(r) >= 0 {
			return z.Set(r)
		}
		r = next
	}
}

// Rat is an exact rational number with a normalized positive denominator.
// A zero-value Rat is 0/1. This is a closed-world compatibility subset.
type Rat struct{ num, den Int }

func (x *Rat) Num() *Int { return &x.num }
func (x *Rat) Denom() *Int {
	if x.den.Sign() == 0 {
		return NewInt(1)
	}
	return &x.den
}
func (z *Rat) SetFrac(a, b *Int) *Rat {
	if b.Sign() == 0 {
		panic("division by zero")
	}
	n, d := new(Int).Set(a), new(Int).Set(b)
	if d.Sign() < 0 {
		n.Neg(n)
		d.Neg(d)
	}
	g := new(Int).GCD(nil, nil, n, d)
	z.num.Quo(n, g)
	z.den.Quo(d, g)
	return z
}
func NewRat(a, b int64) *Rat             { return new(Rat).SetFrac(NewInt(a), NewInt(b)) }
func (z *Rat) SetFrac64(a, b int64) *Rat { return z.SetFrac(NewInt(a), NewInt(b)) }
func (z *Rat) SetInt(x *Int) *Rat        { return z.SetFrac(x, NewInt(1)) }
func (z *Rat) SetInt64(x int64) *Rat     { return z.SetInt(NewInt(x)) }
func (z *Rat) SetUint64(x uint64) *Rat   { return z.SetInt(new(Int).SetUint64(x)) }
func (z *Rat) Set(x *Rat) *Rat           { return z.SetFrac(x.Num(), x.Denom()) }
func (x *Rat) Sign() int                 { return x.num.Sign() }
func (x *Rat) IsInt() bool               { return x.Denom().Cmp(NewInt(1)) == 0 }
func (z *Rat) Abs(x *Rat) *Rat           { return z.SetFrac(new(Int).Abs(x.Num()), x.Denom()) }
func (z *Rat) Neg(x *Rat) *Rat           { return z.SetFrac(new(Int).Neg(x.Num()), x.Denom()) }
func (z *Rat) Inv(x *Rat) *Rat           { return z.SetFrac(x.Denom(), x.Num()) }
func (x *Rat) Cmp(y *Rat) int {
	return new(Int).Mul(x.Num(), y.Denom()).Cmp(new(Int).Mul(y.Num(), x.Denom()))
}
func (z *Rat) Add(x, y *Rat) *Rat {
	return z.SetFrac(new(Int).Add(new(Int).Mul(x.Num(), y.Denom()), new(Int).Mul(y.Num(), x.Denom())), new(Int).Mul(x.Denom(), y.Denom()))
}
func (z *Rat) Sub(x, y *Rat) *Rat {
	return z.SetFrac(new(Int).Sub(new(Int).Mul(x.Num(), y.Denom()), new(Int).Mul(y.Num(), x.Denom())), new(Int).Mul(x.Denom(), y.Denom()))
}
func (z *Rat) Mul(x, y *Rat) *Rat {
	return z.SetFrac(new(Int).Mul(x.Num(), y.Num()), new(Int).Mul(x.Denom(), y.Denom()))
}
func (z *Rat) Quo(x, y *Rat) *Rat {
	return z.SetFrac(new(Int).Mul(x.Num(), y.Denom()), new(Int).Mul(x.Denom(), y.Num()))
}
func (x *Rat) String() string {
	if x == nil {
		return "<nil>"
	}
	return x.num.String() + "/" + x.Denom().String()
}
func (x *Rat) RatString() string {
	if x.IsInt() {
		return x.num.String()
	}
	return x.String()
}
func (x *Rat) FloatString(prec int) string {
	if prec < 0 {
		prec = 0
	}
	scale := new(Int).Exp(NewInt(10), NewInt(int64(prec)), nil)
	a := new(Int).Mul(new(Int).Abs(x.Num()), scale)
	q, r := new(Int), new(Int)
	q.QuoRem(a, x.Denom(), r)
	if r.Lsh(r, 1).Cmp(x.Denom()) >= 0 {
		q.Add(q, NewInt(1))
	}
	s := q.String()
	if prec > 0 {
		for len(s) <= prec {
			s = "0" + s
		}
		s = s[:len(s)-prec] + "." + s[len(s)-prec:]
	}
	if x.Sign() < 0 {
		return "-" + s
	}
	return s
}

// SetString accepts Go's rational grammar, including radix prefixes and signed
// exponents. A bounded exponent protects migration runtimes against unreasonable
// allocations; out-of-profile strings fail explicitly rather than approximate.
func (z *Rat) SetString(s string) (*Rat, bool) {
	if len(s) == 0 {
		return nil, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			a, ok := new(Int).SetString(s[:i], 0)
			if !ok || i+1 == len(s) || s[i+1] == '+' || s[i+1] == '-' {
				return nil, false
			}
			b, ok := new(Int).SetString(s[i+1:], 0)
			if !ok || b.Sign() == 0 {
				return nil, false
			}
			return z.SetFrac(a, b), true
		}
	}
	neg := false
	if s[0] == '-' || s[0] == '+' {
		neg = s[0] == '-'
		s = s[1:]
	}
	if len(s) == 0 {
		return nil, false
	}
	base := 10
	prefix := false
	if len(s) >= 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			base = 16
			prefix = true
		case 'b', 'B':
			base = 2
			prefix = true
		case 'o', 'O':
			base = 8
			prefix = true
		}
		if prefix {
			s = s[2:]
		}
	}
	mant := new(Int)
	n := 0
	frac := 0
	point := false
	prevDigit := prefix
	i := 0
	for ; i < len(s); i++ {
		c := s[i]
		d := digit(c, base)
		if d >= 0 && d < base {
			mant.Mul(mant, NewInt(int64(base)))
			mant.Add(mant, NewInt(int64(d)))
			n++
			if point {
				frac++
			}
			prevDigit = true
			continue
		}
		if c == '_' {
			if !prevDigit || i+1 >= len(s) {
				return nil, false
			}
			v := digit(s[i+1], base)
			if v < 0 || v >= base {
				return nil, false
			}
			prevDigit = false
			continue
		}
		if c == '.' && !point {
			point = true
			prevDigit = false
			continue
		}
		break
	}
	if n == 0 {
		return nil, false
	}
	exp, expbase := 0, 10
	if i < len(s) {
		c := s[i]
		if c == 'p' || c == 'P' {
			expbase = 2
		} else if (c != 'e' && c != 'E') || base == 16 {
			return nil, false
		}
		i++
		eneg := false
		if i < len(s) && (s[i] == '-' || s[i] == '+') {
			eneg = s[i] == '-'
			i++
		}
		count := 0
		prev := false
		for ; i < len(s); i++ {
			c = s[i]
			if c == '_' {
				if !prev || i+1 == len(s) || s[i+1] < '0' || s[i+1] > '9' {
					return nil, false
				}
				prev = false
				continue
			}
			if c < '0' || c > '9' {
				return nil, false
			}
			exp = 10*exp + int(c-'0')
			if exp > 100000 {
				return nil, false
			}
			count++
			prev = true
		}
		if count == 0 {
			return nil, false
		}
		if eneg {
			exp = -exp
		}
	}
	if mant.Sign() == 0 {
		return z.SetInt64(0), true
	}
	if neg {
		mant.Neg(mant)
	}
	den := new(Int).Exp(NewInt(int64(base)), NewInt(int64(frac)), nil)
	if exp > 0 {
		mant.Mul(mant, new(Int).Exp(NewInt(int64(expbase)), NewInt(int64(exp)), nil))
	} else if exp < 0 {
		den.Mul(den, new(Int).Exp(NewInt(int64(expbase)), NewInt(int64(-exp)), nil))
	}
	return z.SetFrac(mant, den), true
}

// twosWords returns a finite two's complement representation with an extra
// sign-extension word. The caller never modifies either operand's storage.
func twosWords(x *Int, n int) []uint32 {
	a := make([]uint32, n)
	copy(a, x.words)
	if x.neg {
		var carry uint64 = 1
		for i, w := range a {
			v := uint64(^w) + carry
			a[i] = uint32(v)
			carry = v >> 32
		}
	}
	return a
}
func (z *Int) fromTwos(a []uint32) *Int {
	neg := len(a) > 0 && a[len(a)-1]>>31 != 0
	if neg {
		var carry uint64 = 1
		for i, w := range a {
			v := uint64(^w) + carry
			a[i] = uint32(v)
			carry = v >> 32
		}
	}
	return z.put(a, neg)
}
func (z *Int) bitwise(x, y *Int, op byte) *Int {
	n := len(x.words)
	if len(y.words) > n {
		n = len(y.words)
	}
	n++
	a, b := twosWords(x, n), twosWords(y, n)
	for i := range a {
		switch op {
		case '&':
			a[i] &= b[i]
		case '|':
			a[i] |= b[i]
		case '^':
			a[i] ^= b[i]
		case 'n':
			a[i] &^= b[i]
		}
	}
	return z.fromTwos(a)
}
func (z *Int) And(x, y *Int) *Int    { return z.bitwise(x, y, '&') }
func (z *Int) Or(x, y *Int) *Int     { return z.bitwise(x, y, '|') }
func (z *Int) Xor(x, y *Int) *Int    { return z.bitwise(x, y, '^') }
func (z *Int) AndNot(x, y *Int) *Int { return z.bitwise(x, y, 'n') }
func (z *Int) Not(x *Int) *Int       { return z.Sub(new(Int).Neg(x), NewInt(1)) }

// Accuracy reports the direction of an inexact conversion, like math/big.
type Accuracy int

const (
	Below Accuracy = -1
	Exact Accuracy = 0
	Above Accuracy = 1
)

func (a Accuracy) String() string {
	switch a {
	case Below:
		return "Below"
	case Exact:
		return "Exact"
	case Above:
		return "Above"
	}
	return "Accuracy(" + strconv.Itoa(int(a)) + ")"
}

// floatBits rounds a signed rational to a binary IEEE format, directly using
// integer quotient/remainder and ties-to-even (no intermediate float rounding).
func floatBits(num, den *Int, frac, expBits int) (uint64, Accuracy) {
	sign := uint64(0)
	neg := num.Sign() < 0
	if neg {
		sign = uint64(1) << uint(frac+expBits)
	}
	n := new(Int).Abs(num)
	if n.Sign() == 0 {
		return sign, Exact
	}
	bias := (int(1) << uint(expBits-1)) - 1
	minExp := 1 - bias
	maxExp := bias
	under := func() (uint64, Accuracy) {
		// Go 1.23 math/big reports exact for a binary-exact intermediate
		// significand below its subnormal adjustment range, even if the
		// final value underflows. Preserve that reference behavior.
		if int(den.TrailingZeroBits()) == den.BitLen()-1 && n.BitLen()-int(n.TrailingZeroBits()) <= frac+1 {
			return sign, Exact
		}
		if neg {
			return sign, Above
		}
		return sign, Below
	}
	over := func() (uint64, Accuracy) {
		b := sign | ((uint64(1)<<uint(expBits))-1)<<uint(frac)
		if neg {
			return b, Below
		}
		return b, Above
	}
	e := n.BitLen() - den.BitLen()
	if e > maxExp+1 {
		return over()
	}
	if e < minExp-frac-1 {
		return under()
	}
	if e >= 0 {
		if n.Cmp(new(Int).Lsh(den, uint(e))) < 0 {
			e--
		}
	} else {
		if new(Int).Lsh(n, uint(-e)).Cmp(den) < 0 {
			e--
		}
	}
	if e > maxExp {
		return over()
	}
	if e < minExp-frac-1 {
		return under()
	}
	shift := frac - e
	if e < minExp {
		shift = frac - minExp
	}
	a, b := n, new(Int).Set(den)
	if shift >= 0 {
		a.Lsh(a, uint(shift))
	} else {
		b.Lsh(b, uint(-shift))
	}
	q, r := new(Int), new(Int)
	q.QuoRem(a, b, r)
	acc := Exact
	if r.Sign() != 0 {
		cmp := new(Int).Lsh(r, 1).Cmp(b)
		if cmp > 0 || cmp == 0 && q.Bit(0) == 1 {
			q.Add(q, NewInt(1))
			acc = Above
		} else {
			acc = Below
		}
		if neg {
			acc = -acc
		}
	}
	m := q.Uint64()
	top := uint64(1) << uint(frac)
	if e < minExp {
		if m >= top {
			return sign | top, acc
		}
		return sign | m, acc
	}
	if m == top<<1 {
		m >>= 1
		e++
	}
	if e > maxExp {
		return over()
	}
	return sign | uint64(e+bias)<<uint(frac) | (m - top), acc
}
func (x *Int) Float64() (float64, Accuracy) {
	b, a := floatBits(x, NewInt(1), 52, 11)
	return math.Float64frombits(b), a
}
func (x *Rat) Float64() (float64, bool) {
	b, a := floatBits(x.Num(), x.Denom(), 52, 11)
	return math.Float64frombits(b), a == Exact
}
func (x *Rat) Float32() (float32, bool) {
	b, a := floatBits(x.Num(), x.Denom(), 23, 8)
	return math.Float32frombits(uint32(b)), a == Exact
}
func (z *Rat) SetFloat64(v float64) *Rat {
	bits := math.Float64bits(v)
	exp := int((bits >> 52) & 2047)
	mant := bits & ((uint64(1) << 52) - 1)
	if exp == 2047 {
		return nil
	}
	shift := -1074
	if exp != 0 {
		mant |= uint64(1) << 52
		shift = exp - 1023 - 52
	}
	n, d := new(Int).SetUint64(mant), NewInt(1)
	if bits>>63 != 0 {
		n.Neg(n)
	}
	if shift >= 0 {
		n.Lsh(n, uint(shift))
	} else {
		d.Lsh(d, uint(-shift))
	}
	return z.SetFrac(n, d)
}
func (x *Int) MarshalText() ([]byte, error) { return []byte(x.String()), nil }
func (z *Int) UnmarshalText(text []byte) error {
	if _, ok := z.SetString(string(text), 0); !ok {
		return errors.New("math/big: cannot unmarshal " + strconv.Quote(string(text)) + " into a *big.Int")
	}
	return nil
}
func (x *Int) MarshalJSON() ([]byte, error) {
	if x == nil {
		return []byte("null"), nil
	}
	return x.MarshalText()
}
func (z *Int) UnmarshalJSON(text []byte) error {
	if string(text) == "null" {
		return nil
	}
	return z.UnmarshalText(text)
}
func (x *Rat) MarshalText() ([]byte, error) { return []byte(x.RatString()), nil }
func (z *Rat) UnmarshalText(text []byte) error {
	if _, ok := z.SetString(string(text)); !ok {
		return errors.New("math/big: cannot unmarshal " + strconv.Quote(string(text)) + " into a *big.Rat")
	}
	return nil
}
