package heat

import (
	"math"
	"reflect"
	"testing"
)

func comp(name string, points float64) Component { return Component{Name: name, Points: points} }

func TestBootstrapRankProbability_Deterministic(t *testing.T) {
	inputs := []RankInput{
		{ID: "a", Score: 90, Components: []Component{comp("recency", 8), comp("mna", 7)}},
		{ID: "b", Score: 70, Components: []Component{comp("recency", 5), comp("mna", 6)}},
		{ID: "c", Score: 40, Components: []Component{comp("recency", 2), comp("mna", 3)}},
	}
	opts := DefaultRankProbabilityOptions()
	first := BootstrapRankProbability(inputs, opts)
	second := BootstrapRankProbability(inputs, opts)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("same inputs and seed must produce identical output")
	}
}

func TestBootstrapRankProbability_SingleFork(t *testing.T) {
	out := BootstrapRankProbability(
		[]RankInput{{ID: "solo", Score: 50, Components: []Component{comp("recency", 5)}}},
		DefaultRankProbabilityOptions(),
	)
	if len(out) != 1 {
		t.Fatalf("want 1 result, got %d", len(out))
	}
	if out[0].SUCRA != 1 || out[0].TopKProb != 1 {
		t.Errorf("lone fork: SUCRA=%v TopKProb=%v, want 1 and 1", out[0].SUCRA, out[0].TopKProb)
	}
	if len(out[0].RankDist) != 1 || out[0].RankDist[0] != 1 {
		t.Errorf("lone fork RankDist = %v, want [1]", out[0].RankDist)
	}
}

func TestBootstrapRankProbability_Empty(t *testing.T) {
	if out := BootstrapRankProbability(nil, DefaultRankProbabilityOptions()); len(out) != 0 {
		t.Fatalf("empty input must yield empty output, got %d", len(out))
	}
}

// A fork that dominates every component under the whole jitter band must always
// rank first (SUCRA 1); a strictly dominated fork must always rank last
// (SUCRA 0). Chosen so the ordering is invariant across the [0.75,1.25] weights.
func TestBootstrapRankProbability_DominantAndDominated(t *testing.T) {
	inputs := []RankInput{
		{ID: "top", Score: 100, Components: []Component{comp("a", 10), comp("b", 10)}},
		{ID: "mid", Score: 60, Components: []Component{comp("a", 5), comp("b", 5)}},
		{ID: "bot", Score: 20, Components: []Component{comp("a", 1), comp("b", 1)}},
	}
	out := BootstrapRankProbability(inputs, DefaultRankProbabilityOptions())
	if out[0].SUCRA != 1 || out[0].RankDist[0] != 1 {
		t.Errorf("dominant fork: SUCRA=%v P(rank0)=%v, want 1 and 1", out[0].SUCRA, out[0].RankDist[0])
	}
	if out[2].SUCRA != 0 || out[2].RankDist[2] != 1 {
		t.Errorf("dominated fork: SUCRA=%v P(rank2)=%v, want 0 and 1", out[2].SUCRA, out[2].RankDist[2])
	}
	if !(out[0].SUCRA > out[1].SUCRA && out[1].SUCRA > out[2].SUCRA) {
		t.Errorf("SUCRA must be monotone with dominance: %v %v %v", out[0].SUCRA, out[1].SUCRA, out[2].SUCRA)
	}
}

// Zero jitter is the degenerate case: no reweighting, so every iteration
// reproduces the point-estimate ranking and each fork holds one rank with
// probability 1.
func TestBootstrapRankProbability_ZeroJitterMatchesPointEstimate(t *testing.T) {
	opts := DefaultRankProbabilityOptions()
	opts.Jitter = 0
	inputs := []RankInput{
		{ID: "b", Score: 70, Components: []Component{comp("a", 5)}},
		{ID: "a", Score: 90, Components: []Component{comp("a", 9)}},
	}
	out := BootstrapRankProbability(inputs, opts)
	// Output is returned best-first: "a" (more points) leads, "b" trails.
	if out[0].ID != "a" || out[0].RankDist[0] != 1 {
		t.Errorf("zero-jitter: leader = %q P(rank0)=%v, want a and 1", out[0].ID, out[0].RankDist[0])
	}
	if out[1].ID != "b" || out[1].RankDist[1] != 1 {
		t.Errorf("zero-jitter: trailer = %q P(rank1)=%v, want b and 1", out[1].ID, out[1].RankDist[1])
	}
}

// Two forks whose strength lives in different components genuinely swap under
// reweighting, so each holds a first-place probability strictly between 0 and 1
// and the two distributions are proper (sum to 1, columns sum to 1).
func TestBootstrapRankProbability_OverlapProducesSplit(t *testing.T) {
	inputs := []RankInput{
		{ID: "x", Score: 50, Components: []Component{comp("a", 10), comp("b", 0)}},
		{ID: "y", Score: 50, Components: []Component{comp("a", 0), comp("b", 10)}},
	}
	out := BootstrapRankProbability(inputs, DefaultRankProbabilityOptions())
	for _, r := range out {
		if !(r.RankDist[0] > 0 && r.RankDist[0] < 1) {
			t.Errorf("fork %s P(rank0)=%v, want strictly between 0 and 1", r.ID, r.RankDist[0])
		}
		if s := r.RankDist[0] + r.RankDist[1]; math.Abs(s-1) > 1e-9 {
			t.Errorf("fork %s RankDist sums to %v, want 1", r.ID, s)
		}
		if r.SUCRA < 0 || r.SUCRA > 1 {
			t.Errorf("fork %s SUCRA=%v out of [0,1]", r.ID, r.SUCRA)
		}
	}
	// Each rank column is a probability that must also sum to 1 across forks.
	for rank := 0; rank < 2; rank++ {
		col := out[0].RankDist[rank] + out[1].RankDist[rank]
		if math.Abs(col-1) > 1e-9 {
			t.Errorf("rank %d column sums to %v across forks, want 1", rank, col)
		}
	}
}
