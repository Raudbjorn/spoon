package heat

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

func TestRankProbabilityZeroAndTies(t *testing.T) {
	p := RankPool{Limit: 3}
	for id, h := range map[string]HeatResult{
		"unmerged":       {Score: 1, Components: []Component{{Name: "a", Points: 1}}},
		"already-merged": {Score: 0, Components: []Component{{Name: "a", Points: 10}}},
		"zero":           {},
	} {
		if err := p.Add(id, h); err != nil {
			t.Fatal(err)
		}
	}
	out := p.Probabilities(2)
	if out[0].ID != "unmerged" || out[0].SUCRA != 1 || out[0].RankDist[0] != 1 {
		t.Fatalf("zeroed score overtook positive heat: %+v", out)
	}
	for _, r := range out[1:] {
		if r.MeanRank != 2.5 || r.TopKProb != 0.5 || r.SUCRA != 0.25 || !slices.Equal(r.RankDist, []float64{0, 0.5, 0.5}) {
			t.Errorf("tie should split ranks 2 and 3 equally: %+v", r)
		}
	}
}

func TestRankProbabilitySharedWeights(t *testing.T) {
	// a and b depend on the same signal. Despite different point sums,
	// their final heat order cannot reverse. c depends on a different signal.
	inputs := map[string]HeatResult{
		"a": {Score: 50, Components: []Component{{Name: "recency", Points: 4}}},
		"b": {Score: 49, Components: []Component{{Name: "recency", Points: 8}}},
		"c": {Score: 50, Components: []Component{{Name: "stars", Points: 5}}},
	}
	run := func(ids ...string) []RankProbability {
		p := RankPool{Limit: 3}
		for _, id := range ids {
			if err := p.Add(id, inputs[id]); err != nil {
				t.Fatal(err)
			}
		}
		return p.Probabilities(1)
	}
	rows := run("a", "b", "c")
	if !reflect.DeepEqual(rows, run("c", "b", "a")) {
		t.Fatal("arrival order changed the seeded ranking")
	}
	var cols [3]float64
	for _, r := range rows {
		if r.ID == "b" && r.TopKProb != 0 || r.ID != "b" && !(r.TopKProb > 0 && r.TopKProb < 1) {
			t.Errorf("only a and c can win: %+v", r)
		}
		var mass, mean float64
		for i, v := range r.RankDist {
			cols[i] += v
			mass += v
			mean += float64(i+1) * v
		}
		if math.Abs(mass-1) > 1e-12 || math.Abs(mean-r.MeanRank) > 1e-12 || r.TopKProb != r.RankDist[0] || r.SUCRA != (3-r.MeanRank)/2 {
			t.Errorf("inconsistent rank distribution: %+v", r)
		}
	}
	for i, mass := range cols {
		if math.Abs(mass-1) > 1e-12 {
			t.Errorf("rank %d has total mass %g", i+1, mass)
		}
	}
}

func TestRankPoolLimitAndDegenerateCases(t *testing.T) {
	p := RankPool{Limit: 2}
	if empty := p.Probabilities(10); empty == nil || len(empty) != 0 {
		t.Fatalf("expected empty array, got %#v", empty)
	}
	if err := p.Add("last", HeatResult{Score: 20, Components: []Component{{Name: "evicted", Points: 1}}}); err != nil {
		t.Fatal(err)
	}
	if solo := p.Probabilities(10)[0]; solo.MeanRank != 1 || solo.TopKProb != 1 || solo.SUCRA != 1 || !slices.Equal(solo.RankDist, []float64{1}) {
		t.Errorf("lone fork: %+v", solo)
	}
	for _, id := range []string{"c", "b", "a", "z"} {
		if err := p.Add(id, HeatResult{Score: 30}); err != nil {
			t.Fatal(err)
		}
	}
	// Even unused capacity must release the evicted fork's component slice.
	for _, row := range p.rows[:cap(p.rows)] {
		if row.components != nil {
			t.Fatal("pool retained components of an evicted fork")
		}
	}
	rows := p.Probabilities(10)
	if len(rows) != 2 || rows[0].ID != "a" || rows[1].ID != "b" || rows[0].TopKProb != 1 || rows[0].SUCRA != 0.5 {
		t.Fatalf("cutoff and presentation ties must use ID: %+v", rows)
	}
	for _, h := range []HeatResult{{Score: math.NaN()}, {Components: []Component{{Points: math.Inf(1)}}}} {
		if err := p.Add("invalid", h); err == nil {
			t.Errorf("accepted nonfinite heat: %+v", h)
		}
	}
}
