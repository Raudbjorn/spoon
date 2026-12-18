package atlas

import (
	"math"
)

// NumericEquiv compares float32 outputs. It classifies equal bits, then
// epsilon-equivalent values, otherwise divergent. NaNs only match NaNs.
func NumericEquiv(a, b []float32, maxAbs float32, maxULP uint32) string {
	if len(a) != len(b) {
		return "behaviorally_divergent"
	}
	identical := true
	for i := range a {
		if math.Float32bits(a[i]) != math.Float32bits(b[i]) {
			identical = false
			break
		}
	}
	if identical {
		return "bit_identical"
	}
	for i := range a {
		x, y := a[i], b[i]
		if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) {
			if !(math.IsNaN(float64(x)) && math.IsNaN(float64(y))) {
				return "behaviorally_divergent"
			}
			continue
		}
		if math.Abs(float64(x-y)) <= float64(maxAbs) || ulpDistance(x, y) <= maxULP {
			continue
		}
		return "behaviorally_divergent"
	}
	return "fp_epsilon_equivalent"
}

func ulpDistance(a, b float32) uint32 {
	x, y := math.Float32bits(a), math.Float32bits(b)
	if x&0x80000000 != 0 {
		x = ^x + 1
	} else {
		x |= 0x80000000
	}
	if y&0x80000000 != 0 {
		y = ^y + 1
	} else {
		y |= 0x80000000
	}
	if x > y {
		return x - y
	}
	return y - x
}
