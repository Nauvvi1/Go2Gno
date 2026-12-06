package v05

import (
	"cmp"
	"fmt"
)

func sum[T ~int | ~int64](n T) T {
	if n <= 0 {
		return 0
	}
	return n + sum(n-1)
}
func seq(yield func(int, int) bool) {
	for i := 0; i < 8; i++ {
		if !yield(i, i*2) {
			return
		}
	}
}
func Value() (int, int64, string) {
	n := 0
	for i, v := range seq {
		if i == 2 {
			continue
		}
		if i == 5 {
			break
		}
		n += v
	}
	return n + cmp.Compare(4, 2), sum(int64(10)), fmt.Sprintf("%08x", int64(-9))
}
