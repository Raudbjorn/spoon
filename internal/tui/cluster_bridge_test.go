package tui

import (
	"context"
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
