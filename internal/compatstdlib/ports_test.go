package compatstdlib

import (
	"bytes"
	stdhmac "crypto/hmac"
	std256 "crypto/sha256"
	std512 "crypto/sha512"
	"encoding"
	c32 "go2gno/internal/compatstdlib/ports/crc32"
	c64 "go2gno/internal/compatstdlib/ports/crc64"
	fnv "go2gno/internal/compatstdlib/ports/fnv"
	chmac "go2gno/internal/compatstdlib/ports/hmac"
	compatRand "go2gno/internal/compatstdlib/ports/rand"
	c256 "go2gno/internal/compatstdlib/ports/sha256"
	c512 "go2gno/internal/compatstdlib/ports/sha512"
	"hash"
	std32 "hash/crc32"
	std64 "hash/crc64"
	stdfnv "hash/fnv"
	"math/rand"
	"testing"
)

func TestHashDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(909))
	for i := 0; i < 1000; i++ {
		raw := make([]byte, rng.Intn(2048))
		rng.Read(raw)
		cut := rng.Intn(len(raw) + 1)
		p32 := rng.Uint32()
		p64 := rng.Uint64()
		pairs := [][2]hash.Hash{{std32.NewIEEE(), c32.NewIEEE()}, {std32.New(std32.MakeTable(std32.Castagnoli)), c32.New(c32.MakeTable(c32.Castagnoli))}, {std32.New(std32.MakeTable(p32)), c32.New(c32.MakeTable(p32))}, {std64.New(std64.MakeTable(std64.ISO)), c64.New(c64.MakeTable(c64.ISO))}, {std64.New(std64.MakeTable(std64.ECMA)), c64.New(c64.MakeTable(c64.ECMA))}, {std64.New(std64.MakeTable(p64)), c64.New(c64.MakeTable(p64))}, {stdfnv.New32(), fnv.New32()}, {stdfnv.New32a(), fnv.New32a()}, {stdfnv.New64(), fnv.New64()}, {stdfnv.New64a(), fnv.New64a()}, {stdfnv.New128(), fnv.New128()}, {stdfnv.New128a(), fnv.New128a()}}
		for j, p := range pairs {
			a, b := p[0], p[1]
			a.Write(raw[:cut])
			b.Write(raw[:cut])
			x, e := a.(encoding.BinaryMarshaler).MarshalBinary()
			y, f := b.(encoding.BinaryMarshaler).MarshalBinary()
			if e != nil || f != nil || !bytes.Equal(x, y) {
				t.Fatalf("state %d/%d", i, j)
			}
			b.Reset()
			if e := b.(encoding.BinaryUnmarshaler).UnmarshalBinary(x); e != nil {
				t.Fatal(e)
			}
			a.Write(raw[cut:])
			b.Write(raw[cut:])
			if !bytes.Equal(a.Sum([]byte{1, 2}), b.Sum([]byte{1, 2})) {
				t.Fatalf("sum %d/%d", i, j)
			}
		}
	}
}

func TestSeededRandomDifferential(t *testing.T) {
	for i := 0; i < 1000; i++ {
		seed := int64(i)*1103515245 - 1234567
		a, b := rand.New(rand.NewSource(seed)), compatRand.New(compatRand.NewSource(seed))
		if a.Int63() != b.Int63() || a.Uint64() != b.Uint64() || a.Int31n(97) != b.Int31n(97) || a.Float64() != b.Float64() || a.Float32() != b.Float32() || a.NormFloat64() != b.NormFloat64() || a.ExpFloat64() != b.ExpFloat64() {
			t.Fatalf("seed %d", seed)
		}
		x, y := make([]byte, 17), make([]byte, 17)
		a.Read(x)
		b.Read(y)
		if !bytes.Equal(x, y) {
			t.Fatal(seed)
		}
		a.Seed(-seed)
		b.Seed(-seed)
		for j := 0; j < 20; j++ {
			if a.Intn(999) != b.Intn(999) {
				t.Fatal(seed, j)
			}
		}
	}
}

func TestV10CryptoDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(1010))
	constructors := [][2]func() hash.Hash{{std256.New, c256.New}, {std256.New224, c256.New224}, {std512.New, c512.New}, {std512.New384, c512.New384}, {std512.New512_224, c512.New512_224}, {std512.New512_256, c512.New512_256}}
	for i := 0; i < 1000; i++ {
		raw, key := make([]byte, rng.Intn(2048)), make([]byte, rng.Intn(200))
		rng.Read(raw)
		rng.Read(key)
		cut := rng.Intn(len(raw) + 1)
		for j, p := range constructors {
			a, b := p[0](), p[1]()
			a.Write(raw[:cut])
			b.Write(raw[:cut])
			x, e := a.(encoding.BinaryMarshaler).MarshalBinary()
			y, f := b.(encoding.BinaryMarshaler).MarshalBinary()
			if e != nil || f != nil || !bytes.Equal(x, y) {
				t.Fatalf("state %d/%d", i, j)
			}
			b.Reset()
			if e = b.(encoding.BinaryUnmarshaler).UnmarshalBinary(x); e != nil {
				t.Fatal(e)
			}
			a.Write(raw[cut:])
			b.Write(raw[cut:])
			if !bytes.Equal(a.Sum(nil), b.Sum(nil)) {
				t.Fatalf("hash %d/%d", i, j)
			}
			a, b = stdhmac.New(p[0], key), chmac.New(p[1], key)
			for k := 0; k < 2; k++ {
				a.Write(raw[:cut])
				b.Write(raw[:cut])
				a.Write(raw[cut:])
				b.Write(raw[cut:])
				if !chmac.Equal(a.Sum(nil), b.Sum(nil)) {
					t.Fatalf("hmac %d/%d", i, j)
				}
				a.Reset()
				b.Reset()
			}
		}
	}
}
