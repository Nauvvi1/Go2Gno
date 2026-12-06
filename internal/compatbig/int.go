// Package big implements a bounded-API, arbitrary-precision signed integer.
// It uses only ordinary Go/Gno integer, slice and string operations.
// It is not a replacement for math/big's complete API or crypto implementation.
package big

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
