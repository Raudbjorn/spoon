package forksops

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/svnbjrn/spoon/internal/heat"
)

func TestStage0KeepsDivergentForksOnly(t *testing.T) {
	src := []heat.FileChange{{Filename: "pkg/a.go", Additions: 4}}
	lock := []heat.FileChange{{Filename: "go.sum", Additions: 9}}
	cands := []Stage0Candidate{
		{ID: "z/noise", Files: lock, Ahead: 2},
		{ID: "a/upstreamed", Files: src, Ahead: 3, Upstreamed: true, LineageRoot: "o/up"},
		{ID: "m/empty", Ahead: 0, Files: src},
		{ID: "b/two", Files: src, Ahead: 1, LineageRoot: "o/up"},
		{ID: "b/one", Files: src, Ahead: 4},
	}
	var embedCalls int
	kept, skipped, compares, _ := Stage0(t.Context(), cands, Stage0Hooks{
		Cap:     50,
		Embed:   func() { embedCalls++ },
		Compare: func(context.Context, string) error { return nil },
	})
	if embedCalls != 0 {
		t.Fatal("embedder called")
	}
	if len(kept) != 2 || kept[0].ID != "b/one" || kept[1].ID != "b/two" {
		t.Fatalf("kept %+v", kept)
	}
	if kept[0].LineageRoot != "" || kept[1].LineageRoot != "o/up" {
		t.Fatal("lineage root substituted or dropped")
	}
	if len(skipped) != 3 {
		t.Fatalf("skipped %+v", skipped)
	}
	unbounded := len(cands)
	if compares != 2 || compares >= unbounded {
		t.Fatalf("bounded compares=%d unbounded=%d", compares, unbounded)
	}
}

func TestStage0CancelledContextSkipsFetch(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	src := []heat.FileChange{{Filename: "a.go", Additions: 1}}
	var calls int
	kept, skipped, compares, _ := Stage0(ctx, []Stage0Candidate{{ID: "a", Files: src, Ahead: 1}}, Stage0Hooks{
		Compare: func(context.Context, string) error { calls++; return nil },
	})
	if calls != 0 || compares != 0 || len(kept) != 0 || len(skipped) != 1 {
		t.Fatalf("calls=%d compares=%d kept=%+v skipped=%+v", calls, compares, kept, skipped)
	}
}

func TestStage0BudgetIsRunScoped(t *testing.T) {
	src := []heat.FileChange{{Filename: "a.go", Additions: 1}}
	cands := []Stage0Candidate{
		{ID: "a", Files: src, Ahead: 1},
		{ID: "b", Files: src, Ahead: 1},
	}
	budget := &atomic.Int64{}
	budget.Store(1)
	kept, skipped, _, files := Stage0(t.Context(), cands, Stage0Hooks{
		Budget:      budget,
		CommitFiles: func(context.Context, string) error { return nil },
	})
	if files != 1 || len(kept) != 1 || len(skipped) != 1 || skipped[0].Reason == "" {
		t.Fatalf("kept=%+v skipped=%+v files=%d", kept, skipped, files)
	}
	if budget.Load() != 0 {
		t.Fatalf("budget reset to %d", budget.Load())
	}
	// A second call shares the exhausted counter. It must not refill it.
	kept2, skipped2, _, files2 := Stage0(t.Context(), cands, Stage0Hooks{
		Budget:      budget,
		CommitFiles: func(context.Context, string) error { return nil },
	})
	if len(kept2) != 0 || files2 != 0 || len(skipped2) != 2 {
		t.Fatalf("second call refilled the budget: kept=%+v skipped=%+v", kept2, skipped2)
	}
}
