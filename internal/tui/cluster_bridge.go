package tui

// cluster_bridge.go contains the TUI-side orchestration of the cluster
// pipeline. It mirrors what forksops.Stream does for the non-interactive
// paths, but adapted to Bubble Tea's event-driven model: the goroutine that
// runs cluster.RunPipeline pushes status/result messages onto a shared
// channel which the Model drains via a long-lived tea.Cmd.

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/svnbjrn/spoon/internal/cluster"
	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/forge"
	gh "github.com/svnbjrn/spoon/internal/github"
	"github.com/svnbjrn/spoon/internal/heat"
)

// ClusterOptions mirrors forksops.ClusterOptions so callers
// (cmd/spoon/main.go) can pass cluster configuration into the TUI without
// dragging in the forksops package.
type ClusterOptions struct {
	DisableCache   bool
	Enabled        bool
	TopN           int
	Epsilon        float64
	EpsilonSet     bool
	MinClusterSize int
	Refresh        bool

	// Embedder, when non-nil, replaces the built-in lexical embedder
	// (fastembed or tests; nil → built-in lexical embedder). EmbedderID keys the cluster cache.
	Embedder   embed.Embedder
	EmbedderID string

	// Categorize enables zero-shot category assignment.
	Categorize bool

	// CentralityBackend is forwarded to cluster.PipelineOptions. "" or
	// "directory" → directory-centrality proxy. "mdg" → Module Dependency
	// Graph. See `--full-mdg` in `spoon --help`.
	CentralityBackend string

	// CentralityHeadSHA is forwarded to cluster.PipelineOptions. It pins
	// the MDG cache to the upstream's current default-branch tip SHA so
	// the 24h fast path is actually used. When empty (e.g., a Parent
	// call that did not resolve a SHA), the cache is skipped and the MDG
	// builds from scratch on every run.
	CentralityHeadSHA string

	// StrictMDG, when true, surfaces a non-fatal MDG build/cache failure
	// as a ClusterSkip with code "mdg_unavailable" instead of silently
	// falling back to the directory proxy. Off by default — the silent
	// fallback is the right behavior for ordinary `--full-mdg` runs.
	// See `--strict-mdg` in `spoon --help`.
	StrictMDG bool
}

// waitForClusterMsg returns a tea.Cmd that blocks on the model's cluster
// message channel and re-arms itself on each receive. This is how the
// cluster goroutines feed messages into Bubble Tea's Update loop without
// holding a *tea.Program reference.
//
// The ctx parameter is the model's lifecycle context: when the TUI quits
// it is cancelled, which causes this Cmd's blocking receive to return nil
// (a valid no-op for tea.Cmd) so the spawned goroutine exits cleanly
// rather than leaking past program shutdown. Returning nil from a tea.Cmd
// produces no message, so the pump simply stops re-arming.
func waitForClusterMsg(ch <-chan tea.Msg, ctx context.Context) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		if ctx == nil {
			msg, ok := <-ch
			if !ok {
				return nil
			}
			return msg
		}
		select {
		case msg, ok := <-ch:
			if !ok {
				return nil
			}
			return msg
		case <-ctx.Done():
			return nil
		}
	}
}

// maybeStartClusterPipeline returns a tea.Cmd that launches the cluster
// pipeline in a background goroutine, or nil when clustering is disabled,
// already run, or there is nothing to cluster. The returned command runs in
// Bubble Tea's worker and publishes to m.clusterMsgs.
func (m *Model) maybeStartClusterPipeline() tea.Cmd {
	if m == nil {
		return nil
	}
	if !m.clusterOpts.Enabled {
		return nil
	}
	if m.clusterRan {
		return nil
	}
	if m.parent == nil || len(m.forks) == 0 {
		return nil
	}
	m.clusterRan = true
	m.clusterStatus = "running"

	provider := m.provider
	parent := *m.parent
	owner, repoName := splitParentName(m.parent.FullName)
	if owner == "" || repoName == "" {
		m.clusterStatus = "skipped"
		m.clusterSkipReason = "malformed parent FullName: " + m.parent.FullName
		return nil
	}
	opts := m.clusterOpts
	opts.Refresh = opts.Refresh || m.refresh
	// A topic override can change which forks qualify for clustering.
	opts.DisableCache = opts.DisableCache || m.topicIDF != nil
	out := m.clusterMsgs
	// Only Update owns live heat. The pipeline mutates private copies while
	// the table can be sorted, rescored or invalidated by a witness check.
	result := clusterResultMsg{listSeq: m.listSeq, forks: make([]cluster.EnrichedFork, 0, len(m.forks))}
	for i := range m.forks {
		f := &m.forks[i]
		if f.RelationshipInvalidated {
			continue
		}
		f.clusterOrder = len(result.forks)
		h := f.Heat
		result.forks = append(result.forks, cluster.EnrichedFork{T1: f.Fork, T2: f.T2, Heat: &h})
	}

	if opts.TopN > 0 && opts.TopN < len(result.forks) {
		m.clusterPool = make(map[string]bool, opts.TopN)
		for _, r := range cluster.SelectClusterCandidates(result.forks, opts.TopN) {
			m.clusterPool[r.T1.ID] = true
		}
	}

	ctx := m.lifecycleCtx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(ctx)
	m.clusterCancel = cancel
	if m.clusterSlot == nil {
		m.clusterSlot = make(chan struct{}, 1)
	}
	slot := m.clusterSlot
	return func() tea.Msg {
		defer cancel()
		// A provider can finish after cancellation. The previous writer must
		// leave the cache before this worker reads or updates it.
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		case <-ctx.Done():
			result.Err = ctx.Err()
			send(out, result)
			return nil
		}
		runTUIClusterPipeline(ctx, provider, parent, owner, repoName, opts, result, out)
		return nil
	}
}

// runTUIClusterPipeline builds the cluster.PipelineInputs from the TUI's
// model state and invokes cluster.RunPipeline. Result/skip/error are
// pushed onto `out` as a clusterResultMsg so the Update loop can apply
// them.
func runTUIClusterPipeline(
	ctx context.Context,
	provider forge.Forge,
	parent forge.ParentData,
	owner, repoName string,
	opts ClusterOptions,
	result clusterResultMsg,
	out chan<- tea.Msg,
) {
	inputs := cluster.PipelineInputs{
		Provider:      "github",
		UpstreamOwner: owner,
		UpstreamRepo:  repoName,
		Upstream:      parent,
		Forks:         result.forks,
	}
	if ghp, ok := provider.(*gh.GHProvider); ok {
		auth, _ := ghp.Auth(ctx)
		inputs.Host = auth.Host
		if client := ghp.Client(); client != nil {
			inputs.TreeSource = &gh.TreeSourceForRepo{Client: client, Ref: parent.DefaultBranch}
			inputs.CommitSource = &gh.CommitSourceForRepo{Client: client}
			inputs.ReadmeFetcher = client
			inputs.ArchiveLink = client.ArchiveLink
		}
	} else {
		inputs.Provider = "other"
	}

	// Resolve the MDG-cache pin: prefer the caller's explicit
	// CentralityHeadSHA override (tests, future pinning beyond the
	// upstream's HEAD), and fall back to parent.HeadSHA when the
	// caller didn't supply one. The fallback is the common case for
	// both the spn forks list and the spoon TUI — both end up here
	// via the cluster_pipeline construction in cmd/spn and cmd/spoon
	// respectively, which always set opts.CentralityHeadSHA = ""
	// and rely on parent.HeadSHA being populated.
	pin := parent.HeadSHA
	if opts.CentralityHeadSHA != "" {
		pin = opts.CentralityHeadSHA
	}
	pipelineOpts := cluster.PipelineOptions{
		Enabled:           opts.Enabled,
		TopN:              opts.TopN,
		Epsilon:           opts.Epsilon,
		EpsilonSet:        opts.EpsilonSet,
		MinClusterSize:    opts.MinClusterSize,
		Refresh:           opts.Refresh,
		DisableCache:      opts.DisableCache || relatedReposEnabled(provider),
		Embedder:          opts.Embedder,
		EmbedderID:        opts.EmbedderID,
		Categorize:        opts.Categorize,
		CentralityBackend: opts.CentralityBackend,
		CentralityHeadSHA: pin,
		StrictMDG:         opts.StrictMDG,
	}
	result.Skip, result.Err = cluster.RunPipeline(ctx, pipelineOpts, inputs, &silentWriter{})
	send(out, result)
}

// send pushes msg onto out without blocking the producer. The channel is
// buffered (size 16); on overflow the message is dropped (only happens
// when Bubble Tea isn't draining for some reason, e.g. mid-quit).
func send(out chan<- tea.Msg, msg tea.Msg) {
	if out == nil {
		return
	}
	select {
	case out <- msg:
	default:
	}
}

// silentWriter discards all writes. Used as the cluster pipeline logger
// in the TUI path — pipeline progress is reflected in the model state
// rather than text-logged.
type silentWriter struct{}

func (silentWriter) Write(p []byte) (int, error) { return len(p), nil }

// --- Model handlers for cluster messages ---

// Tier changes affect clustering only when they change the selected IDs.
// Use pre-bonus scores and the worker's original tie order.
func (m *Model) clusterPoolMatches() bool {
	if m.clusterPool == nil {
		return true
	}
	rows := make([]cluster.EnrichedFork, len(m.forks))
	for i := range m.forks {
		f := &m.forks[i]
		if f.RelationshipInvalidated {
			continue
		}
		h := &f.Heat
		if m.clusterStatus == "done" {
			h = &heat.HeatResult{Score: f.unclusteredScore}
		}
		rows[f.clusterOrder] = cluster.EnrichedFork{T1: f.Fork, T2: f.T2, Heat: h}
	}
	selected := cluster.SelectClusterCandidates(rows, m.clusterOpts.TopN)
	if len(selected) != len(m.clusterPool) {
		return false
	}
	for _, r := range selected {
		if !m.clusterPool[r.T1.ID] {
			return false
		}
	}
	return true
}

// A comparison change can affect novelty throughout the pool.
func (m *Model) applyClusterResults(rows []cluster.EnrichedFork) bool {
	byID := make(map[string]*ScoredFork, len(m.forks))
	for i := range m.forks {
		f := &m.forks[i]
		if !f.RelationshipInvalidated {
			byID[f.Fork.ID] = f
		}
	}
	if len(byID) != len(rows) {
		return false
	}
	for _, r := range rows {
		f := byID[r.T1.ID]
		if f == nil || f.T2 != r.T2 {
			return false
		}
	}
	if !m.clusterPoolMatches() {
		return false
	}
	for _, r := range rows {
		f := byID[r.T1.ID]
		f.unclusteredScore = f.Heat.Score
		carryClusterFields(&f.Heat, *r.Heat)
	}
	return true
}

const clusterInputsChanged = "inputs changed, refresh to recompute"

// Clear peer statistics together without repeating provider requests.
func (m *Model) discardClusters() bool {
	if m.clusterStatus != "done" {
		return false
	}
	for i := range m.forks {
		f := &m.forks[i]
		if !f.RelationshipInvalidated {
			f.Heat.Score = f.unclusteredScore
			carryClusterFields(&f.Heat, heat.HeatResult{})
		}
	}
	m.clusterStatus, m.clusterSkipReason = "skipped", clusterInputsChanged
	return true
}

// Publish only results for the same list and still-current comparison.
func (m *Model) handleClusterResult(msg clusterResultMsg) (tea.Model, tea.Cmd) {
	if msg.listSeq != m.listSeq {
		return m, waitForClusterMsg(m.clusterMsgs, m.lifecycleCtx)
	}
	switch {
	case msg.Err != nil:
		m.clusterStatus = "error"
		m.clusterSkipReason = msg.Err.Error()
	case msg.Skip != nil:
		switch msg.Skip.Code {
		case "disabled", "no_eligible_forks":
			m.clusterStatus = "skipped"
			m.clusterSkipReason = ""
		default:
			m.clusterStatus = "skipped"
			m.clusterSkipReason = msg.Skip.Message
		}
	case !m.applyClusterResults(msg.forks):
		m.clusterStatus, m.clusterSkipReason = "skipped", clusterInputsChanged
	default:
		m.clusterStatus = "done"
	}
	m.sortKeepingSelection()
	// Re-arm the message pump so we continue to receive any later
	// cluster-related messages.
	return m, waitForClusterMsg(m.clusterMsgs, m.lifecycleCtx)
}

// clusterFooter returns a short status line for the table footer
// reflecting the cluster pipeline state. Empty when there is nothing
// useful to surface.
func (m Model) clusterFooter() string {
	if !m.clusterOpts.Enabled {
		return ""
	}
	switch m.clusterStatus {
	case "running":
		return "clusters: computing..."
	case "skipped":
		if m.clusterSkipReason != "" {
			return "clusters skipped: " + m.clusterSkipReason
		}
		return ""
	case "error":
		if m.clusterSkipReason != "" {
			return "clusters error: " + m.clusterSkipReason
		}
		return "clusters error"
	case "done":
		// Brief silent success — surfaced via per-fork detail view.
		return ""
	}
	return ""
}

// splitParentName splits "owner/repo" into its two halves; returns
// empty strings if the input is malformed.
func splitParentName(full string) (string, string) {
	idx := strings.Index(full, "/")
	if idx <= 0 || idx == len(full)-1 {
		return "", ""
	}
	return full[:idx], full[idx+1:]
}
