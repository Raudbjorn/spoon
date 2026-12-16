package atlas

import "testing"

func TestAddedSymbols(t *testing.T) {
	patch := "+#define TURBO_Q 1\n+static float turbo_quant(float x) { return x; }\n"
	got := AddedSymbols(patch)
	if len(got) != 2 || got[0] != "TURBO_Q" || got[1] != "turbo_quant" {
		t.Fatalf("%v", got)
	}
}
