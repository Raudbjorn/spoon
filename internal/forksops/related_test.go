package forksops

import (
	"context"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestStreamRelatedUnknownBypassesNativeHeuristicsAndCache(t *testing.T) {
	now := time.Now()
	proof := &forge.RelationshipEvidence{Kind: "shared_ancestry"}
	fork := forge.T1Data{ID: "other/import", Owner: "other", Name: "import", DefaultBranch: "main", CreatedAt: now, PushedAt: now.Add(-time.Hour), Relationship: proof}
	if NeverPushed(fork) {
		t.Fatal("import classified as never pushed")
	}
	low := 0.0
	order := []string{}
	ff := &fakeForge{parent: forge.ParentData{FullName: "up/root", PushedAt: fork.PushedAt}, forks: []forge.T1Data{fork}, t2: map[string]forge.T2Data{fork.ID: {UnavailableReason: "incomplete ancestry"}}, headroom: &low, compareOrder: &order, concurrency: 1}
	ch, err := Stream(context.Background(), ff, "up", "root", Options{Tier: 2, CachedT2: func(forge.T1Data) *forge.T2Data {
		t.Error("related T2 reused without current proof")
		return &forge.T2Data{Performed: true}
	}})
	if err != nil {
		t.Fatal(err)
	}
	var got []Result
	for r := range ch {
		got = append(got, r)
	}
	if len(got) != 1 || len(order) != 1 {
		t.Fatalf("rows=%d comparisons=%v", len(got), order)
	}
	r := got[0]
	if r.T2 != nil || r.ComparisonUnavailable != "incomplete ancestry" || r.BudgetSkip != nil {
		t.Fatalf("unknown lost: %+v", r)
	}
	for _, p := range r.Heat.Penalties {
		if p == "no_ahead" {
			t.Fatal("unknown became zero ahead")
		}
	}
	if len(r.Degraded) == 0 || r.Degraded[0].Stage != "compare" {
		t.Fatalf("missing diagnostic: %+v", r.Degraded)
	}
}

func TestStreamRelatedInvalidationRemainsUnknownAndHidden(t *testing.T) {
	now := time.Now()
	fork := forge.T1Data{ID: "o/r", Owner: "o", Name: "r", PushedAt: now, Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}
	ff := &fakeForge{parent: forge.ParentData{FullName: "up/root", PushedAt: now.Add(-time.Hour)}, forks: []forge.T1Data{fork}, t2: map[string]forge.T2Data{fork.ID: {RelationshipInvalidated: true, RelationshipCheckedAt: now, UnavailableReason: "witness changed"}}}
	ch, err := Stream(context.Background(), ff, "up", "root", Options{Tier: 2})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for r := range ch {
		count++
		if r.T2 != nil || !r.RelationshipInvalidated || !r.RelationshipCheckedAt.Equal(now) || r.Visibility.Status != VisibilityHidden {
			t.Fatalf("invalidated proof surfaced: %+v", r)
		}
	}
	if count != 1 {
		t.Fatalf("wanted diagnostic row, got %d", count)
	}
}

func TestRelatedInvalidationSurvivesShortlistingWithoutTakingARank(t *testing.T) {
	now := time.Now()
	for _, stars := range []int{0, 10000} {
		stale := forge.T1Data{ID: "o/r", Owner: "o", Name: "r", PushedAt: now, Stars: stars, Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}
		native := forge.T1Data{ID: "n/r", Owner: "n", Name: "r", PushedAt: now}
		ff := &fakeForge{parent: forge.ParentData{FullName: "up/root", PushedAt: now.Add(-time.Hour)}, forks: []forge.T1Data{stale, native},
			t2: map[string]forge.T2Data{stale.ID: {RelationshipInvalidated: true, RelationshipCheckedAt: now, UnavailableReason: "witness changed"}, native.ID: {Performed: true, AheadCount: 1}}}
		var report RankReport
		ch, err := Stream(t.Context(), ff, "up", "root", Options{Tier: 2, ShortlistN: 1, RankReport: &report})
		if err != nil {
			t.Fatal(err)
		}
		results := map[string]Result{}
		for r := range ch {
			results[r.Fork.ID] = r
		}
		good, bad := results[native.ID], results[stale.ID]
		if report.PoolSize != 1 || good.Rank == nil || good.NetworkRank == nil || good.NetworkRank.Total != 1 ||
			!bad.RelationshipInvalidated || bad.Rank != nil || bad.NetworkRank != nil {
			t.Fatalf("invalidated proof must reach persistence outside the rank pool: pool=%d results=%v", report.PoolSize, results)
		}
	}
}
