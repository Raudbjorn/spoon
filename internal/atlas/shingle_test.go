package atlas

import "testing"

func TestJaccardIdenticalAndDisjoint(t *testing.T) {
	a := "func QuantizeTurbo(x int) int { return x }"
	b := "func QuantizeTurbo(y int) int { return y }"
	if Jaccard(a, a) != 1 {
		t.Fatal("identical")
	}
	if Jaccard(a, b) < 0.5 {
		t.Fatalf("shared symbol scored %v", Jaccard(a, b))
	}
	if Jaccard(a, "package main") != 0 {
		t.Fatal("disjoint")
	}
}
