package advanced

import (
	"encoding/json"
	"fmt"
)

type Box[T any] struct{ Value T }

func (b Box[T]) Get() T               { return b.Value }
func Nested() int                     { b := Box[Box[int]]{Value: Box[int]{Value: 42}}; return b.Get().Get() }
func Decode(data []byte) string       { s := "unchanged"; json.Unmarshal(data, &s); return s }
func Describe(n int, s string) string { return fmt.Sprintf("%s: %d", s, n) }
