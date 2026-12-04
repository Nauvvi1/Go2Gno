package modern

import (
	"slices"
	"sync"
)

var scores sync.Map

func Put(name string, value int) { scores.Store(name, value) }
func Get(name string) (int, bool) {
	v, ok := scores.Load(name)
	if !ok {
		return 0, false
	}
	return v.(int), true
}
func Remove(name string) { scores.Delete(name) }

func sum[T ~int | ~int64](a, b T) T { return a + b }
func SumInt(a, b int) int           { return sum(a, b) }
func SumInt64(a, b int64) int64     { return sum(a, b) }

func Triangle(n int) int {
	s := 0
	for i := range n {
		s += i
	}
	return s
}
func Sorted(values []int) []int { out := slices.Clone(values); slices.Sort(out); return out }
