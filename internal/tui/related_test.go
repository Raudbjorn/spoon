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
	// One completed listing contains both rows. Separate writes would replace membership.
	var listing []store.Snapshot
	for _, t1 := range []forge.T1Data{
		{ID: "native/fork", Owner: "native", Name: "fork"},
		{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}},
	} {
		snapshot := store.SnapshotFromForge(store.RepoRecord{Provider: "github", Host: "github.com", Owner: "up", Name: "repo", FirstSeen: now, LastSeen: now, Parent: parent, ForksSyncedAt: now}, t1, nil, 0, 1, now)
		listing = append(listing, snapshot)
	}
	if err := db.UpsertSnapshots(t.Context(), listing); err != nil {
		t.Fatal(err)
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
		// The loading indicator describes the pending fetch, independent of the displayed list.
		m.loading, m.fetchRefresh = true, true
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
	// Invalidating the row may move it when the active sort is restored.
	m.restoreCursorByID("alice/tool")
	if m.shortlistPoolSize() != 3 || m.forks[m.cursor].Fork.ID != "alice/tool" || m.forks[m.cursor].Rank != nil {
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
		// A re-sort can move both rows. The obsolete patch must leave the current selection intact.
		if got.forks[got.cursor].Fork.ID != "b/repo" || got.patchBody != "selected" || !got.patchLoading {
			t.Fatal("late patch disturbed the active request")
		}
		got.restoreCursorByID("other/copy")
		row := got.forks[got.cursor]
		if row.Fork.ID != "other/copy" || row.RelationshipInvalidated == refreshed || (row.T2 != nil) != refreshed {
			t.Fatalf("refreshed=%v invalidation=%v", refreshed, row.RelationshipInvalidated)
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

func TestRelatedLateCompareCannotInvalidateRefresh(t *testing.T) {
	m := queueTestModel(&orderFakeForge{tierFakeForge: tierFakeForge{headroom: 1}})
	m.enrichCtx, m.enrichCancel = context.WithCancel(t.Context())
	fork := forge.T1Data{ID: "other/copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", CandidateHeadSHA: "old"}}
	msg := m.dispatchQueued([]enrichEntry{{fork: fork}})[0]().(tier2ResultMsg)
	msg.t2 = forge.T2Data{RelationshipInvalidated: true, UnavailableReason: "witness_changed"}
	m.cancelEnrichment()
	fork.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry", CandidateHeadSHA: "new"}
	m.forks = []ScoredFork{{Fork: fork, Enriching: true}}
	m.acquisition = &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: fork.ID, Status: "verified"}}}
	m.enrichCtx, m.enrichCancel = context.WithCancel(t.Context())
	t.Cleanup(m.cancelEnrichment)
	updated, _ := m.Update(msg)
	got := updated.(Model)
	got.processPendingUpdates()
	if got.enrichDone != 0 || !got.forks[0].Enriching || got.forks[0].RelationshipInvalidated || got.acquisition.Related[0].Status != "verified" {
		t.Fatal("an earlier pass consumed the refreshed compare or invalidated its witness")
	}
}

func TestRelatedExportCapturesOutcomes(t *testing.T) {
	m := movementModel(1)
	m.parent = &forge.ParentData{FullName: "up/repo"}
	m.acquisition = &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: "other/copy", Status: "verified"}}}
	path := filepath.Join(t.TempDir(), "export.json")
	write := m.doExport(m.forks, path)
	m.acquisition.MarkRelatedChanged("other/copy", "witness_changed", time.Now())
	if msg := write().(exportDoneMsg); msg.err != nil {
		t.Fatal(msg.err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var data ExportData
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	if data.Listing == nil || len(data.Listing.Related) != 1 || data.Listing.Related[0].Status != "verified" {
		t.Fatal("late witness check rewrote a captured export")
	}
}

func TestRelatedPatchDropsClusterEvidence(t *testing.T) {
	m := movementModel(1)
	m.parent = &forge.ParentData{FullName: "up/repo"}
	proof := &forge.RelationshipEvidence{Kind: "shared_ancestry"}
	m.scoreForks([]forge.T1Data{{ID: "other/copy", Relationship: proof}})
	f := &m.forks[0]
	f.T2 = &forge.T2Data{Performed: true, AheadCount: 1}
	f.Heat.ClusterID, f.Heat.ClusterLabel, f.Heat.ClusterMemberCount = "c", "prior", 2
	f.Heat.Category, f.Heat.CategoryScore = "old", 0.7
	f.Heat.NoveltyScore, f.Heat.SiblingSim, f.Heat.ChangeImpact = 0.9, 0.8, 3
	out, _ := m.Update(patchResultMsg{seq: 1, forkID: f.Fork.ID, witness: proof, t2: forge.T2Data{RelationshipInvalidated: true}})
	got := out.(Model).forks[0]
	h := got.Heat
	if !got.RelationshipInvalidated || h.ClusterID != "" || h.ClusterLabel != "" || h.ClusterMemberCount != 0 || h.NoveltyScore != 0 || h.SiblingSim != 0 || h.ChangeImpact != 0 || h.Category != "" || h.CategoryScore != 0 {
		t.Fatalf("invalidated membership kept prior cluster evidence: %+v", h)
	}
}

func TestRelatedClusterResultHonorsCurrentComparisons(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	m := movementModel(10)
	m.clusterOpts = ClusterOptions{Enabled: true, DisableCache: true}
	for i := range m.forks {
		m.forks[i].T2 = &forge.T2Data{Performed: true, AheadCount: 2, Diffs: []forge.FileDiff{{Path: "work/feature.go", Additions: 5}}}
	}
	m.forks[0].Fork.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry"}
	start := m.maybeStartClusterPipeline()
	// Invalidate one witness, replace another comparison and reorder while the command is outstanding.
	m.invalidateRelated(0, forge.T2Data{RelationshipInvalidated: true})
	m.forks[1].T2 = &forge.T2Data{Performed: true, AheadCount: 1}
	m.forks[0], m.forks[2] = m.forks[2], m.forks[0]
	start()
	var result clusterResultMsg
	select {
	case msg := <-m.clusterMsgs:
		result = msg.(clusterResultMsg)
	case <-time.After(5 * time.Second):
		t.Fatal("missing cluster result")
	}
	if result.Skip != nil || result.Err != nil {
		t.Fatalf("cluster: %+v %v", result.Skip, result.Err)
	}
	for _, f := range m.forks {
		if f.Heat.ClusterID != "" {
			t.Fatalf("worker mutated live row %s", f.Fork.ID)
		}
	}
	m.handleClusterResult(result)
	for _, f := range m.forks {
		// Cluster sizes and novelty depend on the whole input, including the discarded row.
		if f.Heat.ClusterID != "" || f.Heat.ClusterMemberCount != 0 || f.Heat.NoveltyScore != 0 {
			t.Fatalf("%s received stale peer statistics", f.Fork.ID)
		}
	}
	m.scoreForks([]forge.T1Data{{ID: "a/repo", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}})
	if _, pump := m.handleClusterResult(result); pump == nil || m.clusterStatus == "done" || m.forks[0].Heat.ClusterID != "" {
		t.Fatal("stale result affected a refreshed list or stopped the pump")
	}
	if m.maybeStartClusterPipeline() == nil {
		t.Fatal("fresh list still latched to previous clustering run")
	}
}

func TestRelatedReplacementDropsBufferedCompare(t *testing.T) {
	m := queueTestModel(&orderFakeForge{tierFakeForge: tierFakeForge{headroom: 1}})
	m.input = "owner/repo"
	m.doRefresh()
	if m.doRefresh() != nil {
		t.Error("started overlapping refresh")
	}
	row := forge.T1Data{ID: "other/copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", CandidateHeadSHA: "a"}}
	m.handleForksFetched(forksFetchedMsg{forks: []forge.T1Data{row}})
	defer m.enrichCancel()
	first := m.enrichCtx
	m.pendingUpdates = []tier2ResultMsg{{forkID: row.ID, t2: forge.T2Data{RelationshipInvalidated: true}}}
	row.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry", CandidateHeadSHA: "b"}
	m.handleForksFetched(forksFetchedMsg{forks: []forge.T1Data{row}})
	defer m.cancelEnrichment()
	m.processPendingUpdates()
	if first.Err() == nil || m.enrichDone != 0 || m.forks[0].RelationshipInvalidated {
		t.Fatal("old work crossed into new list")
	}
}

func TestRelatedExportUsesSubmissionEvidence(t *testing.T) {
	for _, marked := range []bool{false, true} {
		m := movementModel(2)
		f := &m.forks[0]
		f.Fork.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry"}
		f.Marked, f.Enriched = true, true
		f.T2 = &forge.T2Data{Performed: true, AheadCount: 1}
		m.acquisition = &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: f.Fork.ID, Status: "verified"}}}
		if marked {
			m.promptExportMarked()
		} else {
			m.promptExportAll()
		}
		m.invalidateRelated(0, forge.T2Data{RelationshipInvalidated: true})
		m.exportPath = filepath.Join(t.TempDir(), "out.json")
		_, cmd := m.handleExportPathKey("enter", "")
		if msg := cmd().(exportDoneMsg); msg.err != nil {
			t.Fatal(msg.err)
		}
		raw, err := os.ReadFile(m.exportPath)
		if err != nil {
			t.Fatal(err)
		}
		var data ExportData
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		if len(data.Forks) == 0 || marked != (len(data.Forks) == 1) || data.Listing.Related[0].Status != "changed" || !data.Forks[0].RelationshipInvalidated || data.Forks[0].Enriched || data.Forks[0].Divergence != nil {
			t.Fatalf("inconsistent submitted export, marked=%t", marked)
		}
	}
}

func TestRelatedInvalidationClearsPublishedPeerBonuses(t *testing.T) {
	m := movementModel(2)
	m.clusterOpts = ClusterOptions{Enabled: true, DisableCache: true}
	m.forks[0].Fork.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry"}
	m.forks[1].Heat.Score = 99
	for i := range m.forks {
		m.forks[i].T2 = &forge.T2Data{Performed: true, AheadCount: 1}
	}
	m.maybeStartClusterPipeline()()
	// A two-row fixture is below the real clustering threshold. Supply an assignment
	// that saturates the score, so subtracting a nominal bonus would give a wrong result.
	msg := (<-m.clusterMsgs).(clusterResultMsg)
	msg.Skip = nil
	for _, r := range msg.forks {
		r.Heat.ClusterID, r.Heat.ClusterMemberCount = "c", 2
		r.Heat.NoveltyScore, r.Heat.SiblingSim, r.Heat.ChangeImpact = 1, 1, 3
	}
	m.handleClusterResult(msg)
	for i := range m.forks {
		if m.forks[i].Heat.ClusterID != "c" || m.forks[i].Heat.Score != 100 {
			t.Fatal("fixture did not apply cluster bonus")
		}
	}
	for i := range m.forks {
		if m.forks[i].Fork.IsRelated() {
			m.invalidateRelated(i, forge.T2Data{RelationshipInvalidated: true})
		}
	}
	for _, f := range m.forks {
		if f.Fork.IsRelated() {
			continue
		}
		h := f.Heat
		if h.ClusterID != "" || h.ClusterMemberCount != 0 || h.NoveltyScore != 0 || h.SiblingSim != 0 || h.ChangeImpact != 0 || h.Score != 99 {
			t.Fatalf("stale peer retained cluster %q, size %d, score %v", h.ClusterID, h.ClusterMemberCount, h.Score)
		}
	}
}

func TestRelatedEnrichmentRetiresOpenPatch(t *testing.T) {
	for _, loading := range []bool{false, true} {
		m := movementModel(2)
		proof := &forge.RelationshipEvidence{Kind: "shared_ancestry"}
		m.forks[0].Fork.Relationship = proof
		m.provider = &relatedRestoreForge{enabled: true}
		m.view, m.patchBody, m.patchLoading = viewPatch, "old patch", loading
		m.patchSeq, m.patchOffset = 5, 7
		late := patchResultMsg{seq: m.patchSeq, forkID: "a/repo", witness: proof, t2: forge.T2Data{Performed: true, Diffs: []forge.FileDiff{{Path: "obsolete.go"}}}}
		m.pendingUpdates = []tier2ResultMsg{{forkID: late.forkID, t2: forge.T2Data{RelationshipInvalidated: true, UnavailableReason: "witness_changed"}}}
		m.processPendingUpdates()
		const want = "Patch unavailable: witness_changed"
		if m.patchBody != want || m.patchLoading || m.patchOffset != 0 {
			t.Errorf("loading=%t: old patch was not retired", loading)
		}
		next, _ := m.Update(late)
		got := modelValue(t, next)
		if got.patchBody != want || got.patchLoading {
			t.Error("late response restored an invalidated patch")
		}
		got.handlePatchKey("esc")
		if _, cmd := got.handleDetailKey("p"); cmd != nil || got.view != viewPatch || got.patchBody != want {
			t.Error("reopening an invalidated patch must keep its reason without another comparison")
		}
	}
}
