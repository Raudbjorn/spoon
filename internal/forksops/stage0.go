package forksops

import (
	"context"
	"sort"
	"sync/atomic"

	"github.com/svnbjrn/spoon/internal/heat"
)

// Stage0DefaultCap is the ADR 0007 survivor cap. Ranking is not part of this handoff.
const Stage0DefaultCap = 50

// Stage0Candidate is the cheap record the funnel already has before it fetches
// commit files. File names come from the compare list, not from an embedder.
type Stage0Candidate struct {
	ID          string
	LineageRoot string
	Ahead       int
	Upstreamed  bool
	Files       []heat.FileChange
}

// Stage0Row is a kept fork or a recorded skip. An empty Reason means kept.
type Stage0Row struct {
	ID          string
	LineageRoot string
	Reason      string
}

// Stage0Hooks are the only side effects the funnel may perform. Embed must
// stay nil in production. A non-nil Embed that is called is a bug.
type Stage0Hooks struct {
	Cap         int
	Budget      *atomic.Int64
	Embed       func()
	Compare     func(ctx context.Context, id string) error
	CommitFiles func(ctx context.Context, id string) error
}

// Stage0 selects a deterministic shortlist. It does not rank and it does not
// embed. Compare and commit-file hooks run only for forks that survive the
// cheap filter and the cap.
func Stage0(ctx context.Context, cands []Stage0Candidate, hooks Stage0Hooks) (kept, skipped []Stage0Row, compareCalls, commitFileCalls int) {
	capN := hooks.Cap
	if capN <= 0 {
		capN = Stage0DefaultCap
	}
	order := append([]Stage0Candidate(nil), cands...)
	sort.SliceStable(order, func(i, j int) bool { return order[i].ID < order[j].ID })
	for _, c := range order {
		reason := stage0Drop(c)
		if reason != "" {
			skipped = append(skipped, Stage0Row{ID: c.ID, LineageRoot: c.LineageRoot, Reason: reason})
			continue
		}
		if len(kept) >= capN {
			skipped = append(skipped, Stage0Row{ID: c.ID, LineageRoot: c.LineageRoot, Reason: "cap"})
			continue
		}
		if err := ctx.Err(); err != nil {
			skipped = append(skipped, Stage0Row{ID: c.ID, LineageRoot: c.LineageRoot, Reason: err.Error()})
			continue
		}
		if hooks.Compare != nil {
			compareCalls++
			if err := hooks.Compare(ctx, c.ID); err != nil {
				skipped = append(skipped, Stage0Row{ID: c.ID, LineageRoot: c.LineageRoot, Reason: err.Error()})
				continue
			}
		}
		if hooks.CommitFiles != nil {
			if hooks.Budget != nil && !claimStage0(hooks.Budget) {
				skipped = append(skipped, Stage0Row{ID: c.ID, LineageRoot: c.LineageRoot, Reason: "global commit-file budget exhausted"})
				continue
			}
			commitFileCalls++
			if err := hooks.CommitFiles(ctx, c.ID); err != nil {
				skipped = append(skipped, Stage0Row{ID: c.ID, LineageRoot: c.LineageRoot, Reason: err.Error()})
				continue
			}
		}
		kept = append(kept, Stage0Row{ID: c.ID, LineageRoot: c.LineageRoot})
	}
	return kept, skipped, compareCalls, commitFileCalls
}

func stage0Drop(c Stage0Candidate) string {
	if c.Upstreamed {
		return "upstreamed"
	}
	if c.Ahead <= 0 || len(c.Files) == 0 {
		return "empty"
	}
	if heat.IsJunkHeavy(c.Files) {
		return "noise"
	}
	return ""
}

func claimStage0(budget *atomic.Int64) bool {
	for {
		current := budget.Load()
		if current <= 0 {
			return false
		}
		if budget.CompareAndSwap(current, current-1) {
			return true
		}
	}
}
