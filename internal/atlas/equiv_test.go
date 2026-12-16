package atlas

import (
	"math"
	"testing"
)

func TestNumericEquiv(t *testing.T) {
	if NumericEquiv([]float32{1, 2}, []float32{1, 2}, 0, 0) != "bit_identical" {
		t.Fatal("bits")
	}
	if NumericEquiv([]float32{1}, []float32{1.0001}, 0.001, 0) != "fp_epsilon_equivalent" {
		t.Fatal("epsilon")
	}
	if NumericEquiv([]float32{1}, []float32{3}, 0, 0) != "behaviorally_divergent" {
		t.Fatal("divergent")
	}
	if NumericEquiv([]float32{float32(math.NaN())}, []float32{float32(math.NaN())}, 0, 0) != "bit_identical" {
		t.Fatal("nan")
	}
}
