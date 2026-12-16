package tui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/store"
)

type relatedRestoreForge struct {
	restoreFakeForge
	enabled  bool
	explicit bool
}

func (f *relatedRestoreForge) RelatedReposEnabled() bool         { return f.enabled || f.explicit }
func (f *relatedRestoreForge) ExplicitRelatedReposEnabled() bool { return f.explicit }
func (f *relatedRestoreForge) RelatedDiscoveryEnabled() bool     { return f.enabled }

func TestRelatedCacheMembershipIsPerInvocation(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "spoon.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	now := time.Now().UTC()
	parent := &forge.ParentData{FullName: "up/repo", DefaultBranch: "main"}
	for _, t1 := range []forge.T1Data{
		{ID: "native/fork", Owner: "native", Name: "fork"},
		{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}},
	} {
		snapshot := store.SnapshotFromForge(store.RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo", FirstSeen: now, LastSeen: now, Parent: parent, ForksSyncedAt: now}, t1, nil, 0, 1, now)
		if err := db.UpsertSnapshot(context.Background(), snapshot); err != nil {
			t.Fatal(err)
		}
	}
	for _, provider := range []*relatedRestoreForge{{}, {enabled: true}, {explicit: true}} {
		m := &Model{provider: provider, db: db, auth: forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}, input: "up/repo"}
		msg := m.startFetch()()
		if provider.RelatedReposEnabled() {
			if _, ok := msg.(parentFetchedMsg); !ok {
				t.Fatalf("related discovery or explicit candidates bypassed live acquisition: %T", msg)
			}
		} else {
			cached, ok := msg.(cachedLoadMsg)
			if !ok || len(cached.forks) != 1 || cached.forks[0].ID != "native/fork" {
				t.Fatalf("cached related membership leaked: %#v", msg)
			}
		}
	}
}

func TestRelatedDiscoveryAllowsChangingUpstream(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		m := movementModel(1)
		m.provider = &relatedRestoreForge{enabled: true, explicit: explicit}
		m.view = viewTable
		m.handleTableKey("n")
		if explicit && (m.view != viewTable || !strings.Contains(m.errMsg, "--related-repo")) {
			t.Fatalf("manual candidates were reused for another upstream: view=%v error=%s", m.view, m.errMsg)
		}
		if !explicit && m.view != viewInput {
			t.Fatalf("automatic discovery blocked normal repository navigation: view=%v", m.view)
		}
	}
}

func TestRelatedDiscoveryExportPreservesLimits(t *testing.T) {
	discovery := &forge.RelatedDiscoveryReport{Enabled: true, Status: "partial", Scope: "github_default_branch_index", Candidates: 3, Truncated: true, Reasons: []string{"candidate_limit"}}
	listing := exportListing(&forge.AcquisitionReport{RelatedDiscovery: discovery}, 0, 0)
	data, err := json.Marshal(listing)
	if err != nil {
		t.Fatal(err)
	}
	if listing.RelatedDiscovery != discovery || !strings.Contains(string(data), `"related_discovery"`) || !strings.Contains(string(data), `"truncated":true`) {
		t.Fatalf("discovery evidence lost: %s", data)
	}
}

func TestRelatedDiscoveryStatusDoesNotClaimCompleteCoverage(t *testing.T) {
	m := movementModel(1)
	m.parent = &forge.ParentData{FullName: "up/repo"}
	m.width = 300
	m.acquisition = &forge.AcquisitionReport{RelatedDiscovery: &forge.RelatedDiscoveryReport{
		Enabled: true, Status: "partial", Candidates: 3, Reasons: []string{"search_incomplete"},
	}}
	status := m.renderStatusBar()
	for _, want := range []string{"related discovery: partial", "3 candidates", "best effort", "search_incomplete"} {
		if !strings.Contains(status, want) {
			t.Fatalf("status omits %q: %s", want, status)
		}
	}
}

func TestRelatedDiscoveryLoadingAndRefreshAreVisible(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		m := movementModel(1)
		m.provider = &relatedRestoreForge{enabled: enabled}
		m.width = 200
		m.handleParentFetched(parentFetchedMsg{parent: forge.ParentData{FullName: "up/repo"}})
		if strings.Contains(m.loadMsg, "discovering related") != enabled {
			t.Fatalf("discovery=%v load=%s", enabled, m.loadMsg)
		}
		m.loading, m.refresh = true, true
		status := m.renderStatusBar()
		if !strings.Contains(status, "Refreshing") || strings.Contains(status, "related discovery") != enabled {
			t.Fatalf("discovery=%v refresh=%s", enabled, status)
		}
	}
}

func TestRelatedUnavailableRemainsUnknownInTUIAndExport(t *testing.T) {
	proof := &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "up/repo", CandidateRepo: "other/copy", CommonAncestorSHA: "abc"}
	m := movementModel(1)
	m.parent = &forge.ParentData{FullName: "up/repo", DefaultBranch: "main"}
	m.forks[0].Fork = forge.T1Data{ID: "other/copy", Relationship: proof}
	m.pendingUpdates = []tier2ResultMsg{{forkID: "other/copy", t2: forge.T2Data{UnavailableReason: "incomplete_history"}}}
	m.processPendingUpdates()
	if m.forks[0].T2 != nil || m.forks[0].Enriched || m.forks[0].ComparisonUnavailable != "incomplete_history" {
		t.Fatalf("unavailable became a comparison: %+v", m.forks[0])
	}
	if !strings.Contains(m.detailBody(), "verified shared ancestry") || !strings.Contains(m.detailBody(), "incomplete_history") {
		t.Fatalf("missing detail evidence: %s", m.detailBody())
	}
	if m.openCompare() != nil || !strings.Contains(m.errMsg, "local") {
		t.Fatal("related row offered a GitHub network compare URL")
	}
	m.acquisition = &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: "other/copy", Status: "verified"}}}
	path := filepath.Join(t.TempDir(), "export.json")
	if msg := m.doExport(m.forks, path)().(exportDoneMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var exported ExportData
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatal(err)
	}
	f := exported.Forks[0]
	if f.Relationship == nil || f.CompareURL != "" || f.Divergence != nil || f.ComparisonUnavailable != "incomplete_history" {
		t.Fatalf("export=%+v", f)
	}
	if exported.Listing.Listed != 0 || len(exported.Listing.Related) != 1 {
		t.Fatalf("native count includes relative: %+v", exported.Listing)
	}
}

func TestRelatedLocalCompareDoesNotSpendAPIReserve(t *testing.T) {
	fake := &orderFakeForge{tierFakeForge: tierFakeForge{headroom: 0}}
	m := queueTestModel(fake)
	cmds := m.dispatchQueued([]enrichEntry{{fork: forge.T1Data{ID: "other/copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}}})
	msg := cmds[0]().(tier2ResultMsg)
	if msg.budgetSkipped || msg.err != nil || !msg.t2.Performed {
		t.Fatalf("local compare blocked by API budget: %+v", msg)
	}
	if needsBranchSweep(forge.T1Data{Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}) {
		t.Fatal("related row entered GitHub network branch sweep")
	}
}

type relatedBatchForge struct{ orderFakeForge }

func (f *relatedBatchForge) BatchCompare(context.Context, []forge.T1Data, map[string]*forge.T2Data, float64) (map[string]forge.ForkDivergence, forge.BatchStats, error) {
	panic("related rows must bypass network divergence batches")
}

func TestRelatedBypassesGhostFilterAndBatchReserve(t *testing.T) {
	fake := &relatedBatchForge{orderFakeForge: orderFakeForge{tierFakeForge: tierFakeForge{headroom: 0}}}
	m := queueTestModel(fake)
	m.parent = &forge.ParentData{}
	m.scoreForks([]forge.T1Data{{ID: "other/copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}})
	if len(m.forks) != 1 {
		t.Fatal("native date-equality heuristic removed verified shared ancestry")
	}
	var got bool
	for _, msg := range runBatch(m.startEnrichment()) {
		if update, ok := msg.(tier2ResultMsg); ok {
			got = true
			if update.budgetSkipped || update.err != nil || !update.t2.Performed {
				t.Fatalf("local compare blocked before dispatch: %+v", update)
			}
		}
	}
	if !got {
		t.Fatal("local related compare was not dispatched")
	}
}

func TestRelatedInvalidationIsDisplayedAndCannotBeReindexed(t *testing.T) {
	m := movementModel(1)
	m.forks[0].Fork = forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}
	m.acquisition = &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: "other/copy", Status: "verified"}}}
	m.pendingUpdates = []tier2ResultMsg{{forkID: "other/copy", t2: forge.T2Data{RelationshipInvalidated: true, RelationshipCheckedAt: time.Now().UTC(), UnavailableReason: "witness_changed"}}}
	m.processPendingUpdates()
	if !m.forks[0].RelationshipInvalidated || m.forks[0].T2 != nil || len(m.embedTargets(true)) != 0 {
		t.Fatalf("invalidated proof remains usable: %+v", m.forks[0])
	}
	if !strings.Contains(m.detailBody(), "no longer verified") || m.acquisition.Related[0].Status != "changed" || !strings.Contains(m.renderBadges(m.forks[0]), "STALE") {
		t.Fatal("invalidated membership still presented as verified")
	}
}

func TestRelatedLateInitialListCannotResurrectInvalidation(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "spoon.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m := movementModel(1)
	m.db, m.parent = db, &forge.ParentData{FullName: "up/repo"}
	m.auth = forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}
	m.setMaxTier(2)
	m.forks[0].Fork = forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", VerifiedAt: time.Now().UTC()}}
	m.persistCompare(0, nil)
	lateWrite := m.persistForkList()
	m.pendingUpdates = []tier2ResultMsg{{forkID: "other/copy", t2: forge.T2Data{RelationshipInvalidated: true, RelationshipCheckedAt: time.Now().UTC(), UnavailableReason: "witness_changed"}}}
	m.processPendingUpdates()
	if lateWrite != nil {
		if msg := lateWrite(); msg != nil {
			t.Fatalf("late list write: %+v", msg)
		}
	}
	snapshot, err := db.LoadRepoSnapshotExact(context.Background(), "github", "github.com", "up", "repo", "", "", "")
	if err != nil || snapshot != nil && len(snapshot.Forks) != 0 {
		t.Fatalf("late write resurrected invalidated membership: %+v, err=%v", snapshot, err)
	}
}

func TestRelatedChangedOutcomePreservesCanonicalCasing(t *testing.T) {
	m := movementModel(1)
	m.forks[0].Fork = forge.T1Data{ID: "Other/Copy", Owner: "Other", Name: "Copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}
	m.acquisition = &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: "other/copy", Status: "verified"}}}
	m.pendingUpdates = []tier2ResultMsg{{forkID: "Other/Copy", t2: forge.T2Data{RelationshipInvalidated: true, RelationshipCheckedAt: time.Now(), UnavailableReason: "witness_changed"}}}
	m.processPendingUpdates()
	if m.acquisition.Related[0].Status != "changed" {
		t.Fatalf("historical proof still reported verified: %+v", m.acquisition.Related)
	}
}

func TestRelatedInvalidationDropsExistingRank(t *testing.T) {
	m := shortlistModel(t)
	m.forks[0].Fork.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry"}
	m.pendingUpdates = []tier2ResultMsg{{forkID: m.forks[0].Fork.ID, t2: forge.T2Data{RelationshipInvalidated: true, RelationshipCheckedAt: time.Now().UTC(), UnavailableReason: "witness_changed"}}}
	m.processPendingUpdates()
	if m.shortlistPoolSize() != 3 || m.forks[0].Rank != nil {
		t.Fatal("invalidated relationship still counted in the shortlist")
	}
}

func TestRelatedPatchRecheckUnavailable(t *testing.T) {
	for _, changed := range []bool{false, true} {
		m := movementModel(1)
		m.view = viewPatch
		m.forks[0] = ScoredFork{Fork: forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}, T2: &forge.T2Data{Performed: true, AheadCount: 1}}
		out, _ := m.Update(patchResultMsg{seq: m.patchSeq, forkID: "other/copy", t2: forge.T2Data{RelationshipInvalidated: changed, RelationshipCheckedAt: time.Now().UTC(), UnavailableReason: "recheck_failed"}})
		got := out.(Model)
		if got.forks[0].RelationshipInvalidated != changed || (got.forks[0].T2 == nil) != changed || !strings.Contains(got.patchBody, "recheck_failed") {
			t.Fatalf("changed=%v, patch=%q, row=%+v", changed, got.patchBody, got.forks[0])
		}
	}
}

func TestRelatedLatePatchOnlyInvalidatesRequestedWitness(t *testing.T) {
	for _, refreshed := range []bool{false, true} {
		m := movementModel(2)
		m.cursor, m.patchSeq, m.patchBody, m.patchLoading = 1, 2, "selected", true
		proof := forge.RelationshipEvidence{Kind: "shared_ancestry", CandidateHeadSHA: "old"}
		current := proof
		if refreshed {
			current.CandidateHeadSHA = "new"
		}
		m.forks[0] = ScoredFork{Fork: forge.T1Data{ID: "other/copy", Relationship: &current}, T2: &forge.T2Data{Performed: true, AheadCount: 1}}
		out, _ := m.Update(patchResultMsg{seq: 1, forkID: "other/copy", witness: &proof, t2: forge.T2Data{RelationshipInvalidated: true, RelationshipCheckedAt: time.Now(), UnavailableReason: "witness_heads_changed"}})
		got := out.(Model)
		if got.forks[0].RelationshipInvalidated == refreshed || (got.forks[0].T2 != nil) != refreshed || got.patchBody != "selected" || !got.patchLoading {
			t.Fatalf("refreshed=%v invalidation=%v patch=%q loading=%v", refreshed, got.forks[0].RelationshipInvalidated, got.patchBody, got.patchLoading)
		}
	}
}

func TestRelatedStatusSeparatesNativeForkTotals(t *testing.T) {
	for _, tc := range []struct {
		name             string
		native, expected int
		filter, want     string
	}{
		{"related only", 0, 0, "", "0 forks"},
		{"one native", 1, 1, "", "1 fork "},
		{"complete inventory", 2, 2, "", "2 forks"},
		{"incomplete inventory", 2, 5, "", "2 of 5 forks listed"},
		{"filter matches related", 2, 2, "other", "1/3 repositories"},
		{"filter matches native", 2, 2, "native", "2/3 repositories"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := movementModel(tc.native + 1)
			m.width = 300
			m.parent = &forge.ParentData{FullName: "up/repo"}
			m.acquisition = &forge.AcquisitionReport{ExpectedRows: tc.expected, Related: []forge.RelatedRepoOutcome{{Repository: "other/copy", Status: "verified"}}}
			m.forks[0].Fork = forge.T1Data{ID: "other/copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}
			for i := 1; i < len(m.forks); i++ {
				m.forks[i].Fork.ID = "native/" + m.forks[i].Fork.ID
			}
			m.filter = tc.filter
			bar := m.renderStatusBar()
			if !strings.Contains(bar, tc.want) || !strings.Contains(bar, "related: 1/1 verified") {
				t.Fatalf("want %q and separate verification status, got %q", tc.want, bar)
			}
		})
	}
}
