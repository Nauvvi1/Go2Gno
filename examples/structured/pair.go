package structured

type Pair[K comparable, V any] struct {
	Key   K
	Value V
}

func (p Pair[K, V]) GetValue() V   { return p.Value }
func (p *Pair[K, V]) SetValue(v V) { p.Value = v }
func NewPair[K comparable, V any](key K, value V) Pair[K, V] {
	return Pair[K, V]{Key: key, Value: value}
}
func SelfTest() bool {
	a := NewPair("BTC", 100)
	b := NewPair(1, "Bitcoin")
	c := NewPair("ETH", 250.5)
	a.SetValue(101)
	return a.GetValue() == 101 && b.GetValue() == "Bitcoin" && c.GetValue() == 250.5
}
