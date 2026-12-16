package tui

import (
	"context"
	"math"
	"testing"
	"testing/synctest"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/svnbjrn/spoon/internal/cluster"
	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/forge"
)

// newTestModel constructs a Model wired up just enough for unit-testing
// cluster bridge handlers (no provider, no real channels). Each test
// composes additional state as needed.
func newTestModel() *Model {
	m := Model{
		view:        viewTable,
		clusterMsgs: make(chan tea.Msg, 8),
	}
	return &m
}

func TestHandleClusterResult_Skip(t *testing.T) {
	m := newTestModel()
	m.clusterOpts.Enabled = true

	skip := &cluster.SkipReason{Code: "embedder_failed", Message: "embedder failed"}
	mAfter, _ := m.handleClusterResult(clusterResultMsg{Skip: skip})
	mm, ok := mAfter.(*Model)
	if !ok {
		t.Fatalf("expected Model, got %T", mAfter)
	}
	if mm.clusterStatus != "skipped" {
		t.Fatalf("clusterStatus = %q; want %q", mm.clusterStatus, "skipped")
	}
	if mm.clusterSkipReason != "embedder failed" {
		t.Fatalf("clusterSkipReason = %q; want %q", mm.clusterSkipReason, "embedder failed")
	}
}

func TestHandleClusterResult_SilentDisabled(t *testing.T) {
	m := newTestModel()
	m.clusterOpts.Enabled = true

	skip := &cluster.SkipReason{Code: "disabled", Message: "clustering disabled"}
	mAfter, _ := m.handleClusterResult(clusterResultMsg{Skip: skip})
	mm := mAfter.(*Model)
	if mm.clusterStatus != "skipped" {
		t.Fatalf("clusterStatus = %q; want %q", mm.clusterStatus, "skipped")
	}
	if mm.clusterSkipReason != "" {
		t.Fatalf("clusterSkipReason should be empty for disabled, got %q", mm.clusterSkipReason)
	}
}

func TestHandleClusterResult_Done(t *testing.T) {
	m := newTestModel()
	m.clusterOpts.Enabled = true

	mAfter, _ := m.handleClusterResult(clusterResultMsg{})
	mm := mAfter.(*Model)
	if mm.clusterStatus != "done" {
		t.Fatalf("clusterStatus = %q; want done", mm.clusterStatus)
	}
}

func TestMaybeStartClusterPipeline_DisabledReturnsNil(t *testing.T) {
	m := newTestModel()
	m.clusterOpts.Enabled = false
	if cmd := m.maybeStartClusterPipeline(); cmd != nil {
		t.Fatal("disabled → maybeStartClusterPipeline should return nil")
	}
}

func TestMaybeStartClusterPipeline_AlreadyRanReturnsNil(t *testing.T) {
	m := newTestModel()
	m.clusterOpts.Enabled = true
	m.clusterRan = true
	if cmd := m.maybeStartClusterPipeline(); cmd != nil {
		t.Fatal("clusterRan → maybeStartClusterPipeline should return nil")
	}
}

func TestClusterFooter(t *testing.T) {
	tests := []struct {
		name       string
		enabled    bool
		status     string
		reason     string
		wantPrefix string
	}{
		{"disabled", false, "", "", ""},
		{"running", true, "running", "", "clusters: computing..."},
		{"skipped with reason", true, "skipped", "no model", "clusters skipped: no model"},
		{"skipped silent", true, "skipped", "", ""},
		{"error", true, "error", "embedder down", "clusters error: embedder down"},
		{"done", true, "done", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			m.clusterOpts.Enabled = tt.enabled
			m.clusterStatus = tt.status
			m.clusterSkipReason = tt.reason
			got := m.clusterFooter()
			if tt.wantPrefix == "" {
				if got != "" {
					t.Fatalf("got %q; want empty", got)
				}
				return
			}
			if got != tt.wantPrefix {
				t.Fatalf("got %q; want %q", got, tt.wantPrefix)
			}
		})
	}
}

func TestSplitParentName(t *testing.T) {
	tests := []struct {
		in, wantOwner, wantRepo string
	}{
		{"golang/go", "golang", "go"},
		{"", "", ""},
		{"nopath", "", ""},
		{"trailing/", "", ""},
		{"/leading", "", ""},
		{"a/b/c", "a", "b/c"},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			o, r := splitParentName(tt.in)
			if o != tt.wantOwner || r != tt.wantRepo {
				t.Fatalf("splitParentName(%q) = (%q, %q); want (%q, %q)",
					tt.in, o, r, tt.wantOwner, tt.wantRepo)
			}
		})
	}
}

func TestSettingsViewStillProcessesClusterResults(t *testing.T) {
	m := newTestModel()
	m.view = viewSettings

	updated, cmd := m.Update(clusterResultMsg{})
	var got Model
	switch value := updated.(type) {
	case Model:
		got = value
	case *Model:
		got = *value
	default:
		t.Fatalf("Update returned %T", updated)
	}
	if got.clusterStatus != "done" {
		t.Fatalf("clusterStatus = %q; want done while Settings is open", got.clusterStatus)
	}
	if cmd == nil {
		t.Fatal("cluster message pump was not re-armed while Settings is open")
	}
}

type clusterGate struct {
	embed.LocalEmbedder
	entered chan struct{}
	release chan struct{}
}

func (g clusterGate) Embed(ctx context.Context, texts []string) ([]embed.Vector, error) {
	vectors, err := g.LocalEmbedder.Embed(ctx, texts)
	g.entered <- struct{}{}
	if g.release != nil {
		<-g.release
	}
	return vectors, err
}

func clusterRefreshModel(g clusterGate) *Model {
	m := movementModel(10)
	m.clusterOpts = ClusterOptions{Enabled: true, Embedder: g}
	for i := range m.forks {
		m.forks[i].T2 = &forge.T2Data{Performed: true, AheadCount: 1, Diffs: []forge.FileDiff{{Path: "feat/core.go", Additions: 1}}}
	}
	return m
}

func TestRefreshBypassesClusterCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	g := clusterGate{entered: make(chan struct{}, 4)}
	for _, tc := range []struct {
		refresh bool
		want    int
	}{{false, 1}, {false, 1}, {true, 2}} {
		m := clusterRefreshModel(g)
		m.refresh = tc.refresh
		if tc.refresh {
			m.forks[0].T2.Diffs[0].Path = "changed.go"
		}
		m.maybeStartClusterPipeline()()
		msg := (<-m.clusterMsgs).(clusterResultMsg)
		if msg.Err != nil || msg.Skip != nil || len(g.entered) != tc.want {
			t.Fatalf("refresh=%v: calls=%d want %d, err=%v skip=%v", tc.refresh, len(g.entered), tc.want, msg.Err, msg.Skip)
		}
	}
}

func TestReplacementClusterWaitsOffUpdateLoop(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		g := clusterGate{entered: make(chan struct{}, 4), release: make(chan struct{})}
		m := clusterRefreshModel(g)
		old := m.maybeStartClusterPipeline()
		go old()
		synctest.Wait()
		if len(g.entered) != 1 {
			close(g.release)
			t.Fatal("first worker did not reach embedding")
		}
		var rows []forge.T1Data
		for _, sf := range m.forks {
			rows = append(rows, sf.Fork)
		}
		m.scoreForks(rows)
		for i := range m.forks {
			m.forks[i].T2 = &forge.T2Data{Performed: true, AheadCount: 1, Diffs: []forge.FileDiff{{Path: "changed.go"}}}
		}
		m.refresh = true
		next := m.maybeStartClusterPipeline()
		go next()
		synctest.Wait()
		if len(g.entered) != 1 {
			t.Error("replacement started while cancelled worker could still write")
		}
		close(g.release)
		synctest.Wait()
		if len(g.entered) != 2 {
			t.Error("replacement never ran")
		}
	})
}

func TestClusterDiscardRestoresSortAndFocus(t *testing.T) {
	for _, action := range []string{"patch", "compare"} {
		t.Run(action, func(t *testing.T) {
			m := movementModel(3)
			m.sortCol, m.clusterStatus = "heat", "done"
			for i, score := range []float64{51, 53, 50} {
				m.forks[i].unclusteredScore = score
				m.forks[i].Heat.Score = score
			}
			m.forks[0].Heat.Score = 56
			m.forks[0].Heat.NoveltyScore = 1
			m.forks[2].Fork.Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry"}
			var msg tea.Msg = enrichBatchTickMsg{}
			if action == "patch" {
				m.forks[2].Heat.Score = 55
				m.reapplySort()
				m.restoreCursorByID("c/repo")
				msg = patchResultMsg{forkID: "c/repo", t2: forge.T2Data{RelationshipInvalidated: true, UnavailableReason: "changed"}}
			} else {
				m.pendingUpdates = []tier2ResultMsg{{forkID: "c/repo", t2: forge.T2Data{Performed: true, AheadCount: 1}}}
			}
			selected := m.forks[m.cursor].Fork.ID
			next, _ := m.Update(msg)
			got := modelValue(t, next)
			if got.forks[0].Fork.ID != "b/repo" || got.forks[got.cursor].Fork.ID != selected {
				t.Fatalf("first = %s, selected = %s, want b/repo and %s", got.forks[0].Fork.ID, got.forks[got.cursor].Fork.ID, selected)
			}
			if action == "patch" && got.patchBody != "Patch unavailable: changed" {
				t.Fatalf("lost patch status %q", got.patchBody)
			}
		})
	}
}

func TestClusterTierUsesCurrentCandidatePool(t *testing.T) {
	for _, timing := range []string{"before", "after"} {
		for _, pool := range []string{"same", "changed"} {
			t.Run(timing+"/"+pool, func(t *testing.T) {
				m := tierScoredModel(t)
				high := m.forks[0].Heat.Score
				m.setMaxTier(2)
				m.recomputeT2Score(0)
				low := m.forks[0].Heat.Score
				m.setMaxTier(3)
				m.recomputeT2Score(0)
				peer := low - 1
				if pool == "changed" {
					peer = (low + high) / 2
				}
				m.forks = append(m.forks, makeSF("b/repo", peer, "", "", 0))
				m.clusterOpts = ClusterOptions{Enabled: true, DisableCache: true, TopN: 1}
				m.maybeStartClusterPipeline()()
				msg := (<-m.clusterMsgs).(clusterResultMsg)
				// Inject the assignment for a pool smaller than the pipeline minimum.
				msg.Skip = nil
				msg.forks[0].Heat.ClusterID = "selected"
				msg.forks[0].Heat.NoveltyScore = 1
				if timing == "before" {
					m.cycleMaxTier()
				}
				m.handleClusterResult(msg)
				if timing == "after" {
					m.cycleMaxTier()
				}
				m.restoreCursorByID("a/repo")
				h := m.forks[m.cursor].Heat
				// Recency changes slightly between scoring calls.
				const tolerance = 1e-5
				if pool == "changed" {
					if m.clusterStatus != "skipped" || h.ClusterID != "" || math.Abs(h.Score-low) > tolerance {
						t.Fatalf("obsolete result retained: %s, %q, score %v want %v", m.clusterStatus, h.ClusterID, h.Score, low)
					}
				} else if m.clusterStatus != "done" || h.ClusterID != "selected" || math.Abs(h.Score-(low+5)) > tolerance {
					t.Fatalf("valid result lost: %s, %q, score %v want %v", m.clusterStatus, h.ClusterID, h.Score, low+5)
				}
			})
		}
	}
}

func TestClusterTopTiePreservesLaunchOrder(t *testing.T) {
	m := movementModel(3)
	m.forks[0].RelationshipInvalidated = true
	m.forks[1].Heat.Score = m.forks[2].Heat.Score
	m.clusterOpts = ClusterOptions{Enabled: true, DisableCache: true, TopN: 1}
	m.maybeStartClusterPipeline()()
	msg := (<-m.clusterMsgs).(clusterResultMsg)
	msg.Skip = nil
	msg.forks[0].Heat.ClusterID = "first"
	// Removing an excluded witness and reversing tied peers leaves the input unchanged.
	m.forks = m.forks[1:]
	m.forks[0], m.forks[1] = m.forks[1], m.forks[0]
	m.handleClusterResult(msg)
	m.restoreCursorByID("b/repo")
	if m.clusterStatus != "done" || m.forks[m.cursor].Heat.ClusterID != "first" {
		t.Fatal("table reordering changed a tie at the candidate limit")
	}
}

func TestInteractiveRefreshDoesNotFollowRepositorySwitch(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, startup := range []bool{false, true} {
		g := clusterGate{entered: make(chan struct{}, 3)}
		warm := clusterRefreshModel(g)
		warm.clusterOpts.Refresh = true
		warm.maybeStartClusterPipeline()()
		if msg := (<-warm.clusterMsgs).(clusterResultMsg); msg.Skip != nil || msg.Err != nil || len(g.entered) != 1 {
			t.Fatal("failed to warm second repository")
		}

		base := NewModel(nil, forge.AuthInfo{}, "", startup)
		defer base.cancelLifecycle()
		base.parent = &forge.ParentData{FullName: "other/repo"}
		base.input, base.view = base.parent.FullName, viewTable
		base.doRefresh()
		base.handleForksFetched(forksFetchedMsg{})
		base.handleTableKey("n")
		base.input = warm.parent.FullName
		_, cmd := base.handleInputKey("enter", "")
		if cmd == nil {
			t.Fatal("missing ordinary lookup")
		}
		// Deliver the second list without calling a provider, then run the real cluster cache lookup.
		base.parent = warm.parent
		base.handleForksFetched(forksFetchedMsg{})
		base.forks = warm.forks
		base.clusterOpts = ClusterOptions{Enabled: true, Embedder: g}
		base.maybeStartClusterPipeline()()
		msg := (<-base.clusterMsgs).(clusterResultMsg)
		want := 1
		if startup {
			want = 2
		}
		if msg.Skip != nil || msg.Err != nil || base.refresh != startup || len(g.entered) != want {
			t.Fatalf("startup refresh %v, new list refresh %v, embeddings %d, err %v, skip %v", startup, base.refresh, len(g.entered), msg.Err, msg.Skip)
		}
	}
}

func TestClusterCacheRejectsReplacedComparison(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	g := clusterGate{entered: make(chan struct{}, 6)}
	m := clusterRefreshModel(g)
	m.forks[0].T2 = nil
	start := m.maybeStartClusterPipeline()
	m.forks[0].T2 = clusterRefreshModel(g).forks[0].T2
	start()
	m.handleClusterResult((<-m.clusterMsgs).(clusterResultMsg))
	if m.clusterStatus != "skipped" || len(g.entered) != 1 {
		t.Fatal("expected a stale result after the retry")
	}
	for _, tc := range []struct {
		path  string
		calls int
	}{{"feat/core.go", 2}, {"feat/core.go", 2}, {"feat/changed.go", 3}} {
		reopened := clusterRefreshModel(g)
		reopened.forks[0].T2.Diffs[0].Path = tc.path
		reopened.maybeStartClusterPipeline()()
		msg := (<-reopened.clusterMsgs).(clusterResultMsg)
		if msg.Err != nil || msg.Skip != nil || len(g.entered) != tc.calls {
			t.Fatalf("path %s: calls %d, want %d, skip %v err %v", tc.path, len(g.entered), tc.calls, msg.Skip, msg.Err)
		}
	}
}
