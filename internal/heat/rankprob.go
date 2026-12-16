package heat

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"math/rand"
	"slices"
)

// RankPool retains the strongest Limit finalized scores for weight sensitivity.
// Only these rows need component data or a quadratic rank distribution.
type RankPool struct {
	Limit int
	rows  []rankInput
}

type rankInput struct {
	id         string
	score      float64
	components []Component
	points     float64
}

// Add uses ID at the cutoff so concurrent arrival order cannot select the pool.
func (p *RankPool) Add(id string, h HeatResult) error {
	row := rankInput{id: id, score: h.Score, components: h.Components}
	for _, c := range h.Components {
		row.points += c.Points
	}
	if !(h.Score >= 0 && h.Score <= 100) || math.IsNaN(row.points) || math.IsInf(row.points, 0) {
		return fmt.Errorf("invalid heat input for %q", id)
	}
	i, _ := slices.BinarySearchFunc(p.rows, row, func(a, b rankInput) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.id, b.id))
	})
	if i < p.Limit {
		// At capacity the insertion overwrites the evicted row in the same operation.
		keep := min(len(p.rows), p.Limit-1)
		p.rows = slices.Insert(p.rows[:keep], i, row)
	}
	return nil
}

// RankProbability describes sensitivity to the sampled weights within the pool.
type RankProbability struct {
	ID       string    `json:"id"`
	Score    float64   `json:"score"`
	MeanRank float64   `json:"mean_rank"`
	TopKProb float64   `json:"top_k_prob"`
	SUCRA    float64   `json:"sucra"`
	RankDist []float64 `json:"rank_dist"` // index 0 is first place
}

// Probabilities applies each sampled weight vector to all forks together.
// The relative change in component points scales finalized heat, preserving
// zeroed scores and the baseline when weights are unchanged. This is a
// sensitivity analysis, not a replay of caps, trust, penalties or bonuses.
func (p RankPool) Probabilities(topK int) []RankProbability {
	const draws = 1000
	const jitter = 0.25
	n := len(p.rows)
	out := make([]RankProbability, n)
	if n == 0 {
		return out
	}
	shifts := make(map[string]float64)
	for i, row := range p.rows {
		out[i] = RankProbability{ID: row.id, Score: row.score, RankDist: make([]float64, n)}
		for _, c := range row.components {
			shifts[c.Name] = 0
		}
	}
	names := slices.Sorted(maps.Keys(shifts))
	rng := rand.New(rand.NewSource(1)) // Fixed draws for reproducible comparisons.
	order := make([]int, n)
	totals := make([]float64, n)
	for range draws {
		for _, name := range names {
			shifts[name] = jitter * (2*rng.Float64() - 1)
		}
		for i, row := range p.rows {
			change := 0.0
			if row.points > 0 {
				for _, c := range row.components {
					change += (c.Points / row.points) * shifts[c.Name]
				}
			}
			totals[i] = row.score * (1 + change)
			order[i] = i
		}
		slices.SortFunc(order, func(a, b int) int { return cmp.Compare(totals[b], totals[a]) })
		// A tie gives every member equal mass on every occupied rank.
		for start := 0; start < n; {
			end := start + 1
			for end < n && totals[order[start]] == totals[order[end]] {
				end++
			}
			mass := 1 / float64(end-start)
			for _, i := range order[start:end] {
				out[i].MeanRank += float64(start+1+end) / 2
				for r := start; r < end; r++ {
					out[i].RankDist[r] += mass
				}
			}
			start = end
		}
	}
	for i := range out {
		r := &out[i]
		r.MeanRank /= draws
		r.SUCRA = 1
		if n > 1 {
			r.SUCRA = (float64(n) - r.MeanRank) / float64(n-1)
		}
		// Normalize by accumulated mass to absorb roundoff from split ties.
		var total float64
		for rank, mass := range r.RankDist {
			total += mass
			if rank < topK {
				r.TopKProb += mass
			}
		}
		r.TopKProb /= total
		for rank := range r.RankDist {
			r.RankDist[rank] /= total
		}
	}
	slices.SortFunc(out, func(a, b RankProbability) int {
		return cmp.Or(cmp.Compare(a.MeanRank, b.MeanRank), cmp.Compare(a.ID, b.ID))
	})
	return out
}
