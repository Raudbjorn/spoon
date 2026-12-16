package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/tui/theme"
)

func refreshModel(t *testing.T) *Model {
	t.Helper()
	ctx, err := theme.ResolveContext("", "", "no-color", "", "ascii")
	if err != nil {
		t.Fatal(err)
	}
	m := newClusterTestModel([]ScoredFork{
		makeSF("alice/tool", 90, "", "", 0),
		makeSF("bob/tool", 80, "", "", 0),
		makeSF("carol/widget", 70, "", "", 0),
	})
	m.parent = &forge.ParentData{FullName: "owner/repo", DefaultBranch: "main"}
	m.view, m.width, m.height = viewTable, 80, 24
	// startFetch re-derives the repository from the input buffer, so a model
	// built directly needs it set or refresh short-circuits as invalid input.
	m.input = "owner/repo"
	themed := m.WithTheme(ctx)
	return &themed
}

// TestRefreshShowsProgressNotAnEmptyTable is the reported bug: pressing `r` on
// a populated table reported "No forks found." instantly. Pressing `r` used
// to wipe m.forks synchronously, so the empty-table guard fired on the very
// next frame and told the user their forks were gone. The fix keeps the
// existing fork slice visible during the refresh round-trip; the new list
// is swapped in only when the network call returns successfully.
func TestRefreshShowsProgressNotAnEmptyTable(t *testing.T) {
	m := refreshModel(t)
	before := len(m.forks)
	if before == 0 {
		t.Fatal("refreshModel seeded no forks; the test cannot prove the regression")
	}
	if _, cmd := m.handleTableKey("r"); cmd == nil {
		t.Fatal("`r` produced no fetch command")
	}
	if !m.loading {
		t.Fatal("refresh did not enter the loading state")
	}
	if got := len(m.forks); got != before {
		t.Fatalf("refresh wiped the visible fork slice: %d -> %d", before, got)
	}
	if m.parent == nil {
		t.Fatal("refresh wiped m.parent; the status bar would lose the repo name")
	}

	view := m.View()
	if strings.Contains(view, "No forks found") {
		t.Fatalf("refresh reported an empty repository while still loading:\n%s", view)
	}
}

// TestEmptyResultShowsWhyItIsEmpty separates "this repository has no forks" from
// "the fetch failed". The empty guard returned before the feedback line was ever
// written, so a rate-limited or rejected refresh was indistinguishable from an
// unforked repository -- the one question the user actually had.
func TestEmptyResultShowsWhyItIsEmpty(t *testing.T) {
	m := refreshModel(t)
	m.handleForksFetched(forksFetchedMsg{err: errors.New("API rate limit exceeded")})

	if m.loading {
		t.Fatal("a settled fetch left the model loading")
	}
	view := m.View()
	if !strings.Contains(view, "API rate limit exceeded") {
		t.Fatalf("empty table hid the reason it is empty:\n%s", view)
	}
}

// TestForkFetchErrorIsRenderable guards the timestamp specifically. The footer
// gates on time.Since(errMsgTime) < 5s, and the error branch set errMsg without
// ever setting errMsgTime -- so a zero timestamp made the message unrenderable
// forever. The warn branch beside it always set both.
func TestForkFetchErrorIsRenderable(t *testing.T) {
	m := refreshModel(t)
	m.handleForksFetched(forksFetchedMsg{err: errors.New("boom")})

	if m.errMsg == "" {
		t.Fatal("fetch error did not reach errMsg")
	}
	if m.errMsgTime.IsZero() {
		t.Fatal("fetch error left errMsgTime zero, so the footer can never render it")
	}
	if time.Since(m.errMsgTime) > time.Minute {
		t.Fatalf("errMsgTime is stale on arrival: %v", m.errMsgTime)
	}
}

// TestRefreshDropsInFlightEnrichment: doRefresh cancels enrichment and replaces
// the fork slice, but tier2ResultMsg values already buffered from the cancelled
// run stayed in pendingUpdates and were applied to the new list by index.
func TestRefreshDropsInFlightEnrichment(t *testing.T) {
	m := refreshModel(t)
	m.pendingUpdates = []tier2ResultMsg{{forkID: "alice/tool"}, {forkID: "bob/tool"}}

	m.doRefresh()

	if len(m.pendingUpdates) != 0 {
		t.Fatalf("refresh kept %d enrichment results from the cancelled run", len(m.pendingUpdates))
	}
}

// TestRefreshClearsRanking: the rank footer names the query the table is sorted
// by. Across a refresh the scores were dropped with the fork slice but
// rankApplied and sortCol were not, so the footer kept advertising a ranking
// that no longer existed.
func TestRefreshClearsRanking(t *testing.T) {
	m := refreshModel(t)
	m.rankApplied = "oauth refresh"
	m.rankMethod = "lexical"
	m.rankScores = map[string]float64{"alice/tool": 0.9}
	m.sortCol = "relevance"

	m.doRefresh()

	if m.rankApplied != "" || m.rankMethod != "" || m.rankScores != nil {
		t.Fatalf("refresh kept stale ranking state: applied=%q method=%q scores=%v",
			m.rankApplied, m.rankMethod, m.rankScores)
	}
	if m.sortCol == "relevance" {
		t.Fatal("refresh left the table sorted by a relevance ranking it just discarded")
	}
}

// TestRefreshSwapsForksOnSuccess: a successful forksFetchedMsg after a
// refresh must replace the in-memory fork slice with the new one. The
// previous behavior was identical to the wipe-on-refresh bug: the slice
// was already nil, so the success path had nothing to replace.
func TestRefreshSwapsForksOnSuccess(t *testing.T) {
	m := refreshModel(t)
	m.doRefresh()
	now := time.Now()
	m.handleForksFetched(forksFetchedMsg{forks: []forge.T1Data{
		{ID: "dave", Owner: "dave", Name: "forks", PushedAt: now},
		{ID: "eve", Owner: "eve", Name: "forks", PushedAt: now},
	}})
	if !m.refresh {
		t.Fatal("replacement list did not inherit interactive refresh")
	}
	if len(m.forks) != 2 || m.forks[0].Fork.ID != "dave" || m.forks[1].Fork.ID != "eve" {
		t.Fatalf("success did not swap in the new forks: %+v", m.forks)
	}
}

// TestRefreshKeepsForksOnError: a failed forksFetchedMsg after a refresh
// must leave the existing fork slice visible. The user pressed `r` to see
// what changed, and a network blip is not the same as "I have no forks".
func TestRefreshKeepsForksOnError(t *testing.T) {
	m := refreshModel(t)
	before := len(m.forks)
	if before == 0 {
		t.Fatal("refreshModel seeded no forks; cannot prove retention")
	}
	m.doRefresh()
	m.handleForksFetched(forksFetchedMsg{err: errors.New("503 Service Unavailable")})

	if len(m.forks) != before {
		t.Fatalf("refresh error wiped the existing forks: %d -> %d", before, len(m.forks))
	}
	if m.loading {
		t.Fatal("a settled fetch left the model loading")
	}
}

// While the refresh is pending the old list still owns its original cache policy.
func TestRefreshPathIsNotANoOp(t *testing.T) {
	m := refreshModel(t)
	m.input = "unsent/edit"
	m.doRefresh()
	if !m.fetchRefresh || m.refresh || m.input != m.parent.FullName {
		t.Fatal("refresh did not target the displayed repository independently of its old list")
	}
	if len(m.forks) == 0 {
		t.Fatal("doRefresh wiped the visible forks; the refresh flag should suppress the wipe")
	}
}

func TestRefreshBlocksAnotherRepositoryAndClearsBusyRows(t *testing.T) {
	m := refreshModel(t)
	m.forks[0].Fork.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry"}
	m.forks[0].Enriching = true
	m.doRefresh()
	m.handleTableKey("n")
	if m.view != viewTable {
		t.Error("allowed repository switch while refreshing")
	}
	m.input = "second/repo"
	if m.startFetch() != nil {
		t.Error("started a second acquisition before the first list arrived")
	}
	m.handleForksFetched(forksFetchedMsg{err: errors.New("offline")})
	if m.refresh {
		t.Fatal("failed refresh changed the preserved list's cache policy")
	}
	if m.forks[0].Enriching || len(m.embedTargets(true)) != len(m.forks) {
		t.Error("preserved rows still marked busy after cancelled pass")
	}
}

func TestRefreshInstallsParentWithMatchingRows(t *testing.T) {
	m := refreshModel(t)
	provider := &restoreFakeForge{}
	m.provider = provider
	m.parent.SourceFullPath, m.parent.SourceDefaultBranch, m.parent.HeadSHA = "original/base", "stable", "retained"
	old := m.parent
	updated := *old
	updated.HeadSHA = "pending"
	updated.DefaultBranch, updated.SourceFullPath, updated.SourceDefaultBranch = "next", "other/base", "dev"
	m.doRefresh()
	// Parent has already moved the provider baseline. The displayed rows and
	// their export URLs still belong to the last successful acquisition.
	provider.SetCompareBaseline("other", "base", "dev", updated.HeadSHA)
	m.handleParentFetched(parentFetchedMsg{parent: updated})
	m.cycleMaxTier()
	if m.parent != old || m.fetchPatchCmd() != nil || m.maxTier() != 3 {
		t.Error("a pending parent changed retained evidence or allowed a mixed comparison")
	}
	m.handleForksFetched(forksFetchedMsg{err: errors.New("offline")})
	if m.parent != old || provider.owner != "original" || provider.repo != "base" || provider.branch != "stable" || provider.tip != "retained" {
		t.Error("failed refresh left the displayed rows on the replacement baseline")
	}
	m.doRefresh()
	provider.SetCompareBaseline("other", "base", "dev", updated.HeadSHA)
	m.handleParentFetched(parentFetchedMsg{parent: updated})
	m.handleForksFetched(forksFetchedMsg{forks: []forge.T1Data{{ID: "fresh/tool", PushedAt: time.Now()}}})
	defer m.cancelEnrichment()
	if m.parent.DefaultBranch != "next" || len(m.forks) != 1 || m.forks[0].Fork.ID != "fresh/tool" || provider.branch != "dev" {
		t.Fatal("successful refresh did not install the replacement list and parent together")
	}
}

type refreshSweepForge struct{ restoreFakeForge }

func (*refreshSweepForge) DivergentBranchCounts(context.Context, []forge.T1Data) (map[string]int, map[string]string, []string, error) {
	return map[string]int{"alice/tool": 2}, nil, nil, nil
}

func (*refreshSweepForge) MergeCommitHistory(context.Context, []forge.T1Data) (map[string][]int, []string, error) {
	return map[string][]int{"alice/tool": {1, 2}}, nil, nil
}

func TestRefreshDiscardsOldSweeps(t *testing.T) {
	m := refreshModel(t)
	m.provider = &refreshSweepForge{}
	defer m.cancelEnrichment()
	branches, history := m.startBranchDivergenceSweep(), m.startLinearHistorySweep()
	m.doRefresh()
	m.handleBranchDivergence(branches().(branchDivergenceMsg))
	m.handleLinearHistory(history().(linearHistoryMsg))
	if m.forks[0].Fork.DivergentBranches != nil || m.forks[0].Fork.LinearHistory != nil {
		t.Error("a cancelled sweep changed the retained rows")
	}
	m.handleForksFetched(forksFetchedMsg{forks: []forge.T1Data{{ID: "alice/tool", PushedAt: time.Now()}}})
	m.handleBranchDivergence(branches().(branchDivergenceMsg))
	m.handleLinearHistory(history().(linearHistoryMsg))
	if m.forks[0].Fork.DivergentBranches != nil || m.forks[0].Fork.LinearHistory != nil {
		t.Fatal("a cancelled sweep changed the replacement list")
	}
	m.handleBranchDivergence(m.startBranchDivergenceSweep()().(branchDivergenceMsg))
	m.handleLinearHistory(m.startLinearHistorySweep()().(linearHistoryMsg))
	if m.forks[0].Fork.DivergentBranches == nil || m.forks[0].Fork.LinearHistory == nil {
		t.Fatal("new list did not accept its own sweeps")
	}
}

func TestFailedRefreshHonorsOnlyNewNegativeEvidence(t *testing.T) {
	now := time.Now().UTC()
	for _, tc := range []struct {
		status   string
		observed time.Time
		invalid  bool
	}{
		{"unrelated", now, true},
		{"unrelated", now.Add(-2 * time.Hour), false},
		{"unverified", now, false},
	} {
		m := refreshModel(t)
		proof := &forge.RelationshipEvidence{Kind: "shared_ancestry", VerifiedAt: now.Add(-time.Hour)}
		m.forks[0].Fork.Relationship = proof
		m.forks[0].Enriched = true
		m.forks[0].T2 = &forge.T2Data{Performed: true, AheadCount: 2}
		m.acquisition = &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: "alice/tool", Status: "verified"}}}
		m.doRefresh()
		report := &forge.AcquisitionReport{Related: []forge.RelatedRepoOutcome{{Repository: "Alice/Tool", Status: tc.status, ObservedAt: tc.observed, Reason: "no common ancestor"}}}
		m.handleForksFetched(forksFetchedMsg{Report: report, err: errors.New("failed native listing")})
		m.restoreCursorByID("alice/tool")
		row := BuildExportFork(m.parent, m.auth, m.forks[m.cursor])
		if row.RelationshipInvalidated != tc.invalid || row.Enriched == tc.invalid || (row.Divergence == nil) != tc.invalid || (m.acquisition.Related[0].Status == "changed") != tc.invalid {
			t.Fatalf("status %s, observed %v: inconsistent retained evidence", tc.status, tc.observed)
		}
	}
}

func TestLateSweepWriteCannotReplaceNewList(t *testing.T) {
	m := refreshModel(t)
	m.db, _ = documentStore(t)
	m.auth = forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}
	m.forks = m.forks[:1]
	m.forks[0].Fork.Name = "tool"
	_, late := m.handleBranchDivergence(branchDivergenceMsg{fingerprints: map[string]string{"alice/tool": "before"}})
	m.doRefresh()
	m.parent.DefaultBranch = "next"
	m.forks[0].Fork.BranchFingerprint = "after"
	fresh := m.persistForkList()
	for _, cmd := range []func() tea.Msg{fresh, late} {
		if msg := cmd(); msg != nil {
			t.Fatalf("write: %v", msg)
		}
	}
	snap, err := m.db.LoadRepoSnapshot(t.Context(), "github", "github.com", "owner", "repo")
	if err != nil || snap == nil || len(snap.Forks) != 1 || snap.Parent.DefaultBranch != "next" || snap.Forks[0].T1.BranchFingerprint != "after" {
		t.Fatalf("late write replaced the newer snapshot: %v", err)
	}
}

func TestPendingSweepWriteSurvivesRefreshAndRepoChange(t *testing.T) {
	for _, next := range []string{"failed refresh", "different repo"} {
		t.Run(next, func(t *testing.T) {
			m := refreshModel(t)
			m.db, _ = documentStore(t)
			m.auth = forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}
			m.forks = m.forks[:1]
			m.forks[0].Fork.Name = "tool"
			_, pending := m.handleBranchDivergence(branchDivergenceMsg{fingerprints: map[string]string{"alice/tool": "accepted"}})
			m.doRefresh()
			if next == "failed refresh" {
				m.handleForksFetched(forksFetchedMsg{err: errors.New("offline")})
			} else {
				m.parent = &forge.ParentData{FullName: "owner/other"}
				if msg := m.persistForkList()(); msg != nil {
					t.Fatalf("other write: %v", msg)
				}
			}
			if msg := pending(); msg != nil {
				t.Fatalf("pending write: %v", msg)
			}
			snap, err := m.db.LoadRepoSnapshot(t.Context(), "github", "github.com", "owner", "repo")
			if err != nil || snap == nil || len(snap.Forks) != 1 || snap.Forks[0].T1.BranchFingerprint != "accepted" {
				t.Fatalf("lost accepted sweep: %v", err)
			}
		})
	}
}

func TestSuccessfulEmptyListRetiresPendingAndStoredListings(t *testing.T) {
	m := refreshModel(t)
	m.db, _ = documentStore(t)
	m.auth = forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}
	if msg := m.persistForkList()(); msg != nil {
		t.Fatal(msg)
	}
	late := m.persistForkList()
	m.forks = nil
	clearList := m.persistForkList()
	if msg := late(); msg != nil {
		t.Fatal(msg)
	}
	if clearList != nil {
		if msg := clearList(); msg != nil {
			t.Fatal(msg)
		}
	}
	snap, err := m.db.LoadRepoSnapshot(t.Context(), "github", "github.com", "owner", "repo")
	if err != nil || snap == nil || len(snap.Forks) == 0 || !snap.ForksSyncedAt.IsZero() {
		t.Fatalf("empty list should expire the old listing and retain historical rows: %v", err)
	}
}

func TestGiteaCachedComparisonsRequireInstalledTip(t *testing.T) {
	for _, tc := range []struct {
		live, cached string
		reuse        bool
	}{{"new", "old", false}, {"new", "", false}, {"", "", false}, {"new", "new", true}} {
		m := refreshModel(t)
		m.auth.Provider = forge.ProviderGitea
		m.parent.HeadSHA = tc.live
		m.setMaxTier(1)
		m.provider = &tierFakeForge{headroom: 1, failIfCalled: t}
		m.enrichCtx, m.enrichSem = t.Context(), make(chan struct{}, 1)
		m.forks = m.forks[:1]
		f := m.forks[0].Fork
		m.cached = tierCachedSnapshot(t, f)
		m.cached.Fork(f.ID).T2.UpstreamHeadSHA = tc.cached
		m.applyCachedCompares(m.cached)
		msg := compareOneForTest(m, f).(tier2ResultMsg)
		if (m.forks[0].T2 != nil) != tc.reuse || msg.fromCache != tc.reuse {
			t.Errorf("parent=%q cached=%q displayed=%v queued=%v", tc.live, tc.cached, m.forks[0].T2 != nil, msg.fromCache)
		}
	}
}

func TestListingMembershipExcludesHistoricalComparisons(t *testing.T) {
	m := refreshModel(t)
	m.db, _ = documentStore(t)
	m.provider = &restoreFakeForge{}
	m.auth = forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}
	m.forks = m.forks[:1]
	m.forks[0].Fork.Name = "tool"
	m.forks[0].T2 = &forge.T2Data{Performed: true, AheadCount: 2}
	a := m.forks[0].Fork
	m.persistCompare(0, nil)
	for _, rows := range [][]ScoredFork{m.forks, nil, {makeSF("bob/tool", 80, "", "", 0)}} {
		m.forks = rows
		if msg := m.persistForkList()(); msg != nil {
			t.Fatal(msg)
		}
	}
	got, ok := m.startFetch()().(cachedLoadMsg)
	if !ok || len(got.forks) != 1 || got.forks[0].ID != "bob/tool" || got.snap.ValidT2(a) == nil {
		t.Fatalf("listed=%v cached=%v, want bob only with alice history retained", got.forks, ok)
	}
}

func TestRelatedOnlyListingFailureKeepsPendingNativeWrite(t *testing.T) {
	m := refreshModel(t)
	m.db, _ = documentStore(t)
	m.provider = &restoreFakeForge{}
	m.auth = forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}
	m.setMaxTier(2)
	m.forks = m.forks[:1]
	initial := m.persistForkList()
	m.handleForksFetched(forksFetchedMsg{warn: errors.New("native listing failed"), forks: []forge.T1Data{{ID: "verified/copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}}})
	defer m.cancelEnrichment()
	if msg := initial(); msg != nil {
		t.Fatal(msg)
	}
	got, ok := m.startFetch()().(cachedLoadMsg)
	if !ok || len(got.forks) != 1 || got.forks[0].ID != "alice/tool" {
		t.Fatalf("lost native listing: cached=%v rows=%d", ok, len(got.forks))
	}
}
