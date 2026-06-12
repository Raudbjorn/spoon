package pattern

import (
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

// CentralityScorer is the subset of the upstream-centrality contract this
// package needs. repo.Centrality satisfies it.
type CentralityScorer interface {
	ScoreFork(touchedFiles []string) float64
	Core() []string
}

// Inputs are the per-fork facts the heuristic analysis reads. Centrality may
// be nil; the profile then records the gap instead of scoring seams at zero.
type Inputs struct {
	T2  *forge.T2Data
	Now time.Time
	// Centrality scores touched paths against the upstream's structure.
	Centrality CentralityScorer
}

// Analyze computes the deterministic (heuristic) part of a fork's pattern
// profile: seams, concentration, scale, aliveness, and misfits. Force-pair
// classification is a separate pass (KeywordForcePairs / EmbedForcePairs)
// because it may need an embedder batch across many forks.
//
// Analyze never returns nil: a fork with no observable record gets a profile
// whose verdict is insufficient-evidence and whose Unavailable list says why.
func Analyze(in Inputs) *Profile {
	p := &Profile{}
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}

	if in.T2 == nil {
		p.Aliveness = Aliveness{Verdict: VerdictInsufficient, QuietDays: -1}
		p.Unavailable = append(p.Unavailable, "no T2 divergence data (fork not enriched at this tier)")
		return p
	}

	aliveness, misfits, unavailable := analyzeCommits(in.T2.Commits, now)
	p.Aliveness = aliveness
	p.Misfits = misfits
	p.Unavailable = append(p.Unavailable, unavailable...)

	seams, concentration, seamUnavailable := analyzeSeams(in.T2.Diffs, in.Centrality)
	p.Seams = seams
	p.SeamConcentration = concentration
	p.Unavailable = append(p.Unavailable, seamUnavailable...)

	dirCount := distinctDirs(in.T2.Diffs)
	p.Scale, p.ScaleBasis = classifyScale(seams, dirCount)

	return p
}

func distinctDirs(diffs []forge.FileDiff) int {
	seen := make(map[string]struct{}, len(diffs))
	for _, d := range diffs {
		if d.Path == "" {
			continue
		}
		seen[seamDir(d.Path)] = struct{}{}
	}
	return len(seen)
}
