package pattern

import (
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

type CentralityScorer interface {
	ScoreFork(touchedFiles []string) float64
}

type Inputs struct {
	T2         *forge.T2Data
	Now        time.Time
	Centrality CentralityScorer
}

// Analyze derives the heuristic fields. The caller classifies digests in batches.
func Analyze(in Inputs) *Profile {
	p := &Profile{Aliveness: Aliveness{Verdict: VerdictInsufficient}}
	t2 := in.T2
	if t2 == nil || !t2.Performed {
		p.Unavailable = append(p.Unavailable, "comparison unavailable")
		return p
	}

	// A capped Gitea walk reports the observed count as a lower bound.
	truncated := t2.IsFilesTruncated()
	if len(t2.Commits) != t2.AheadCount || (truncated && t2.BaseSHA == "") {
		p.Unavailable = append(p.Unavailable, "incomplete ahead-commit history")
	} else {
		var gaps []string
		p.Aliveness, p.Misfits, gaps = analyzeCommits(t2.Commits, in.Now)
		p.Unavailable = append(p.Unavailable, gaps...)
	}
	if truncated {
		p.Unavailable = append(p.Unavailable, "file list truncated (seams and scale unavailable)")
		return p
	}
	seams, gaps := analyzeSeams(t2.Diffs, in.Centrality)
	p.Unavailable = append(p.Unavailable, gaps...)
	if len(seams) > 0 {
		p.Scale, p.ScaleBasis = classifyScale(seams)
		p.Seams = seams[:min(len(seams), maxSeams)]
		p.SeamConcentration = seams[0].Share
	}
	return p
}
