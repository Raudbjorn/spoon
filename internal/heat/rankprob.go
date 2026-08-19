package heat

import (
	"math/rand"
	"sort"
)

// Bootstrap rank-probability for fork scores.
//
// A single heat Score is a point estimate: a weighted sum of noisy component
// signals (recency, MNA, novelty, ...). Two forks a point apart are not
// meaningfully different, yet a bare ranking presents them as if they were.
// This borrows the rank-probability / SUCRA construction from network
// meta-analysis (gemtc's rank.probability + sucra): instead of one ranking,
// resample under uncertainty many times and report, per fork, how often it
// lands at each rank.
//
// The uncertainty modeled here is *how much each signal should count*. Each
// bootstrap iteration draws one component-weight multiplier vector (the same
// vector applied to every fork, so cross-fork structure is preserved) and
// re-ranks the forks by their reweighted totals. A fork that stays near the
// top across plausible reweightings is robustly good; one whose rank hinges on
// a single weight is not. This needs only the per-component Points already on
// each HeatResult -- no pipeline re-run, no raw-signal noise model.
//
// It is deliberately NOT the Bayesian posterior gemtc samples from: spoon has
// no generative model, so the resampling is over weights, not a fitted
// likelihood. The framing transfers; the MCMC machinery does not.

// RankInput is one fork's identity and scored component breakdown -- the
// Components slice from its HeatResult, plus the point-estimate Score for
// reporting and tie-breaking.
type RankInput struct {
	ID         string
	Score      float64
	Components []Component
}

// RankProbability is the bootstrap result for one fork.
type RankProbability struct {
	ID       string    `json:"id"`
	Score    float64   `json:"score"`     // original point-estimate heat score
	MeanRank float64   `json:"mean_rank"` // expected 1-based rank across iterations
	TopKProb float64   `json:"top_k_prob"`
	SUCRA    float64   `json:"sucra"`     // 0..1; "consistently near the top" confidence
	RankDist []float64 `json:"rank_dist"` // P(rank = i), index 0 = best; len == number of forks
}

// RankProbabilityOptions configures the bootstrap. Zero value is not useful;
// use DefaultRankProbabilityOptions and adjust.
type RankProbabilityOptions struct {
	Iterations int     // bootstrap draws; more = smoother probabilities
	TopK       int     // TopKProb reports P(rank < TopK)
	Jitter     float64 // component weights drawn from [1-Jitter, 1+Jitter], clamped >= 0
	Seed       int64   // fixed for reproducibility
}

// DefaultRankProbabilityOptions returns sensible prototype defaults.
func DefaultRankProbabilityOptions() RankProbabilityOptions {
	return RankProbabilityOptions{Iterations: 1000, TopK: 10, Jitter: 0.25, Seed: 1}
}

// BootstrapRankProbability resamples component weights `Iterations` times and
// returns, for each input fork (in input order), its rank distribution, the
// probability it lands in the top-K, and a SUCRA confidence scalar.
//
// Determinism: identical inputs and Seed produce identical output. Ranking
// ties (equal reweighted totals) break by original Score, then ID, so a
// zero-Jitter run reproduces the point-estimate ranking exactly.
func BootstrapRankProbability(inputs []RankInput, opts RankProbabilityOptions) []RankProbability {
	n := len(inputs)
	out := make([]RankProbability, n)
	if n == 0 {
		return out
	}
	iterations := max(opts.Iterations, 1)
	topK := min(max(opts.TopK, 1), n)

	// Distinct component names, so one weight is drawn per signal per iteration
	// (a component appearing on several forks shares that iteration's weight).
	// Names are sorted before indexing so the rng-draw-to-signal binding is
	// independent of input order -- otherwise the same seed would produce
	// different weights depending on which fork happened to stream first.
	names := make([]string, 0)
	seen := map[string]bool{}
	for _, in := range inputs {
		for _, c := range in.Components {
			if !seen[c.Name] {
				seen[c.Name] = true
				names = append(names, c.Name)
			}
		}
	}
	sort.Strings(names)
	nameIdx := make(map[string]int, len(names))
	for i, name := range names {
		nameIdx[name] = i
	}

	for i := range inputs {
		out[i] = RankProbability{ID: inputs[i].ID, Score: inputs[i].Score, RankDist: make([]float64, n)}
	}

	rng := rand.New(rand.NewSource(opts.Seed)) //nolint:gosec // reproducibility, not security
	weights := make([]float64, len(nameIdx))
	totals := make([]float64, n)
	order := make([]int, n)

	for range iterations {
		for w := range weights {
			jittered := 1 + opts.Jitter*(2*rng.Float64()-1)
			if jittered < 0 {
				jittered = 0
			}
			weights[w] = jittered
		}
		for i, in := range inputs {
			sum := 0.0
			for _, c := range in.Components {
				sum += c.Points * weights[nameIdx[c.Name]]
			}
			totals[i] = sum
			order[i] = i
		}
		sort.SliceStable(order, func(a, b int) bool {
			ia, ib := order[a], order[b]
			if totals[ia] != totals[ib] {
				return totals[ia] > totals[ib] // higher total ranks first
			}
			if inputs[ia].Score != inputs[ib].Score {
				return inputs[ia].Score > inputs[ib].Score
			}
			return inputs[ia].ID < inputs[ib].ID
		})
		for rank, forkIdx := range order {
			out[forkIdx].RankDist[rank]++
		}
	}

	inv := 1.0 / float64(iterations)
	for i := range out {
		var meanRank, topK0 float64
		cumulative, sucraNum := 0.0, 0.0
		for r := range out[i].RankDist {
			p := out[i].RankDist[r] * inv
			out[i].RankDist[r] = p
			meanRank += float64(r+1) * p
			if r < topK {
				topK0 += p
			}
			if r < n-1 { // SUCRA sums cumulative probabilities over the first n-1 ranks
				cumulative += p
				sucraNum += cumulative
			}
		}
		out[i].MeanRank = meanRank
		out[i].TopKProb = topK0
		if n > 1 {
			out[i].SUCRA = sucraNum / float64(n-1)
		} else {
			out[i].SUCRA = 1 // a lone fork is trivially always first
		}
	}
	// Return best-first (SUCRA desc, then expected rank, then ID) so the result
	// is a ranking and its order is independent of input order -- callers can
	// stream forks in any order and get a reproducible result.
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].SUCRA != out[b].SUCRA {
			return out[a].SUCRA > out[b].SUCRA
		}
		if out[a].MeanRank != out[b].MeanRank {
			return out[a].MeanRank < out[b].MeanRank
		}
		return out[a].ID < out[b].ID
	})
	return out
}
