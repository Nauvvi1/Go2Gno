package mathutil

func Clamp(x, lo, hi int) int { return min(max(x, lo), hi) }

const Largest = max(8, 24, 11)
