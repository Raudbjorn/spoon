package cluster

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/heat"
	"github.com/svnbjrn/spoon/internal/mdg"
)

// ─── Stubs ────────────────────────────────────────────────────────────────

// pipelineStubEmbedder is a minimal embed.Embedder for pipeline tests. Each
// input string is mapped to a deterministic 8-dim vector whose dominant axis
// is selected by the first byte — so callers can manufacture forks that
// cluster together by giving them paths starting with the same letter.
type pipelineStubEmbedder struct{}

func (pipelineStubEmbedder) Embed(_ context.Context, texts []string) ([]embed.Vector, error) {
	out := make([]embed.Vector, len(texts))
	for i, t := range texts {
		v := make(embed.Vector, 8)
		if t == "" {
			out[i] = v
			continue
		}
		v[int(t[0])%8] = 1.0
		out[i] = v
	}
	return out, nil
}

func (pipelineStubEmbedder) Dim() int { return 8 }

// makePipelineFork builds a minimal EnrichedFork that the pipeline will accept.
// The first byte of the first path drives the stub embedder's cluster axis.
func makePipelineFork(id string, ahead int, paths []string, heatScore float64) EnrichedFork {
	diffs := make([]forge.FileDiff, len(paths))
	for i, p := range paths {
		diffs[i] = forge.FileDiff{Path: p, Additions: 5, Deletions: 1}
	}
	hr := &heat.HeatResult{Score: heatScore, Tier: 2}
	owner, name := "o", id
	if slash := strings.IndexByte(id, '/'); slash > 0 {
		owner, name = id[:slash], id[slash+1:]
	}
	return EnrichedFork{
		T1: forge.T1Data{
			ID:            id,
			Owner:         owner,
			Name:          name,
			Stars:         10,
			PushedAt:      time.Now().Add(-24 * time.Hour),
			DefaultBranch: "main",
			Language:      "Go",
		},
		T2: &forge.T2Data{
			AheadCount: ahead,
			Diffs:      diffs,
			Commits: []forge.AheadCommit{
				{Message: "implement " + name + " plugin"},
				{Message: "wire " + name + " into the auth flow"},
			},
		},
		Heat: hr,
	}
}

func parentDataFixture() forge.ParentData {
	return forge.ParentData{
		FullName:      "up/stream",
		Description:   "Upstream test fixture",
		DefaultBranch: "main",
		PushedAt:      time.Now().Add(-2 * 24 * time.Hour),
	}
}

// ─── Tests ────────────────────────────────────────────────────────────────

func TestPipeline_ClustersAndHeuristicLabels(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	// Three forks clustered together via the stub embedder (shared first byte).
	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go", "Alpha/y.go"}, 90),
		makePipelineFork("o/a2", 4, []string{"Alpha/z.go", "Alpha/w.go"}, 85),
		makePipelineFork("o/a3", 5, []string{"Alpha/m.go", "Alpha/n.go"}, 80),
	}

	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              10,
		Epsilon:           0.6,
		MinClusterSize:    3,
		Embedder:          pipelineStubEmbedder{},
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
	}

	var buf bytes.Buffer
	skip, err := RunPipeline(context.Background(), opts, inputs, &buf)
	if err != nil {
		t.Fatalf("RunPipeline: %v\nlog: %s", err, buf.String())
	}
	if skip != nil {
		t.Fatalf("expected no skip, got %+v\nlog: %s", skip, buf.String())
	}
	// At least one fork should land in a non-noise cluster with a non-empty
	// heuristic label written back.
	saw := false
	for _, ef := range forks {
		if ef.Heat.ClusterID == "" || ef.Heat.ClusterID == "noise" {
			continue
		}
		saw = true
		if ef.Heat.ClusterLabel == "" {
			t.Errorf("fork %s: expected heuristic ClusterLabel, got empty", ef.T1.ID)
		}
	}
	if !saw {
		t.Errorf("no fork landed in a non-noise cluster\nlog: %s", buf.String())
	}
}

func TestPipeline_BuiltinEmbedderEndToEnd(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	// No EmbedderForTest: the pipeline must run on the built-in lexical
	// embedder with zero configuration. Two groups with disjoint paths and
	// commit vocabulary plus one outlier.
	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"auth/oauth.go", "auth/token.go"}, 90),
		makePipelineFork("o/a2", 4, []string{"auth/oauth.go", "auth/session.go"}, 85),
		makePipelineFork("o/a3", 5, []string{"auth/token.go", "auth/middleware.go"}, 80),
		makePipelineFork("o/ci", 1, []string{"zci/workflow.yml"}, 50),
	}

	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              10,
		Epsilon:           0.55,
		MinClusterSize:    3,
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
	}

	var buf bytes.Buffer
	skip, err := RunPipeline(context.Background(), opts, inputs, &buf)
	if err != nil {
		t.Fatalf("RunPipeline: %v\nlog: %s", err, buf.String())
	}
	if skip != nil {
		t.Fatalf("builtin embedder must never skip, got %+v\nlog: %s", skip, buf.String())
	}
	// Every candidate fork must receive a cluster assignment (cluster or noise).
	for _, ef := range forks {
		if ef.Heat.ClusterID == "" {
			t.Errorf("fork %s: no cluster assignment\nlog: %s", ef.T1.ID, buf.String())
		}
	}
	// The three auth forks share paths and commit vocabulary; they should
	// cluster together.
	for _, ef := range forks[:3] {
		if ef.Heat.ClusterID == "noise" {
			t.Errorf("fork %s: expected non-noise cluster, got noise\nlog: %s", ef.T1.ID, buf.String())
		}
	}
}

func TestPipeline_NoiseAssignment(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	// Build two disjoint groups + a singleton. With MinClusterSize=3 the
	// singleton becomes part of the noise pseudo-cluster. Path-prefix letters
	// are chosen so their first byte mod 8 maps to distinct vector axes in
	// the stub embedder: A=1, B=2, D=4 — disjoint enough that the lone
	// fork on D is far from Alpha (A) and Beta (B).
	forks := []EnrichedFork{
		// Cluster Alpha (3 members, shared first byte 'A')
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go"}, 90),
		makePipelineFork("o/a2", 4, []string{"Alpha/y.go"}, 85),
		makePipelineFork("o/a3", 5, []string{"Alpha/z.go"}, 80),
		// Cluster Beta (3 members, shared first byte 'B')
		makePipelineFork("o/b1", 2, []string{"Beta/q.go"}, 75),
		makePipelineFork("o/b2", 3, []string{"Beta/r.go"}, 70),
		makePipelineFork("o/b3", 4, []string{"Beta/s.go"}, 65),
		// Lone wolf (cluster of 1 → noise). First letter 'D' = 68 mod 8 = 4.
		makePipelineFork("o/lone", 1, []string{"Delta/lone.go"}, 50),
	}

	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              20,
		Epsilon:           0.2,
		MinClusterSize:    3,
		Embedder:          pipelineStubEmbedder{},
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
	}

	var buf bytes.Buffer
	if _, err := RunPipeline(context.Background(), opts, inputs, &buf); err != nil {
		t.Fatalf("RunPipeline: %v", err)
	}

	// Lone fork should be in noise; the two groups should form distinct
	// non-noise clusters.
	clusterIDs := make(map[string]struct{})
	for _, ef := range forks {
		if ef.T1.ID == "o/lone" {
			if ef.Heat.ClusterID != "noise" {
				t.Errorf("lone fork: expected ClusterID=noise, got %q", ef.Heat.ClusterID)
			}
			continue
		}
		if ef.Heat.ClusterID == "noise" || ef.Heat.ClusterID == "" {
			t.Errorf("fork %s: expected non-noise cluster, got %q", ef.T1.ID, ef.Heat.ClusterID)
			continue
		}
		clusterIDs[ef.Heat.ClusterID] = struct{}{}
	}
	if len(clusterIDs) != 2 {
		t.Errorf("expected 2 non-noise clusters, got %d\nlog: %s", len(clusterIDs), buf.String())
	}
}

func TestPipelineOptions_CentralityBackend(t *testing.T) {
	// Smoke test for the field. Real MDG behavior is covered by
	// internal/mdg/centrality_test.go. The dispatcher's silent-fallback path
	// is tested implicitly: any existing pipeline_test that omits the field
	// continues to pass because "" maps to the directory backend.
	opts := PipelineOptions{CentralityBackend: "mdg"}
	if opts.CentralityBackend != "mdg" {
		t.Fatalf("backend should round-trip; got %q", opts.CentralityBackend)
	}
}

// TestPipelineOptions_CentralityHeadSHA pins the contract that the new
// MDG-cache pin field round-trips. The R1 plumbing guarantees that
// forge.ParentData.HeadSHA is forwarded to loadOrComputeMDG; this is the
// structural test that the field exists and is settable. The actual
// cache-hit behavior is covered by TestPipeline_CentralityHeadSHACacheHit.
func TestPipelineOptions_CentralityHeadSHA(t *testing.T) {
	opts := PipelineOptions{CentralityHeadSHA: "deadbeefcafe1234"}
	if opts.CentralityHeadSHA != "deadbeefcafe1234" {
		t.Fatalf("CentralityHeadSHA should round-trip; got %q", opts.CentralityHeadSHA)
	}
	// Empty value must remain a valid opt-out: loadOrComputeMDG skips the
	// cache entirely when the SHA is empty (see cache.go fast-path check).
	empty := PipelineOptions{}
	if empty.CentralityHeadSHA != "" {
		t.Fatalf("zero-value CentralityHeadSHA should be empty, got %q", empty.CentralityHeadSHA)
	}
}

// TestPipeline_CentralityHeadSHACacheHit exercises the full MDG-cache
// fast-path: pre-seed a cache entry with a known SHA, then run the
// pipeline with that same SHA on CentralityHeadSHA. The pipeline must
// surface a non-empty Centrality through ChangeImpact (via the cached
// adapter) without calling the network. With Refresh=true or a different
// SHA, the cache should be bypassed.
func TestPipeline_CentralityHeadSHACacheHit(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmp)

	sha := "abc1234def5678"
	owner, repo := "cachetest", "cached"

	// Pre-seed the MDG cache. The adapter serves ScoreFork by exact
	// touched-file match against the score table, so seed with the
	// exact path the T2 diff below will carry.
	if err := mdg.SaveMDGCache(mdg.MDGCache{
		SchemaVersion: mdg.CacheSchemaVersion,
		Provider:      "github",
		Owner:         owner,
		Repo:          repo,
		HeadSHA:       sha,
		ComputedAt:    time.Now(),
		Scores: map[string]float64{
			"cluster/pipeline.go": 0.5,
		},
	}); err != nil {
		t.Fatalf("seed MDG cache: %v", err)
	}

	// Build a single fork whose T2 diffs target the seeded path.
	fork := makePipelineFork(owner+"/"+repo, 3, []string{"cluster/pipeline.go"}, 80)

	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: owner,
		UpstreamRepo:  repo,
		Upstream:      parentDataFixture(),
		Forks:         []EnrichedFork{fork},
		// No TreeSource → without the cache, the dispatcher would fall
		// back to the directory proxy and produce zero ChangeImpact.
	}
	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              1,
		Epsilon:           0.6,
		MinClusterSize:    3,
		CentralityBackend: "mdg",
		CentralityHeadSHA: sha,
		Embedder:          pipelineStubEmbedder{},
		EmbedderID:        "stub",
	}

	var log bytes.Buffer
	if _, err := RunPipeline(context.Background(), opts, inputs, &log); err != nil {
		t.Fatalf("RunPipeline: %v", err)
	}

	// The cached adapter should have served the seeded score through to
	// ChangeImpact. Without a real file→module bridge we can't pin an
	// exact value, but the field must be > 0 because the cached adapter's
	// ScoreFork returned non-zero for at least one input — and 0 with no
	// inputs would mean the cache was bypassed. We assert > 0 to lock the
	// fast-path wire-up; the exact fidelity is documented degraded at
	// mdgCachedAdapter.
	if fork.Heat.ChangeImpact <= 0 {
		t.Fatalf("expected ChangeImpact > 0 from MDG cache, got %v (log: %s)",
			fork.Heat.ChangeImpact, log.String())
	}

	// Cluster assignments may be reused only for the same graph.
	for _, tc := range []struct {
		backend, revision string
		hit               bool
	}{
		{"mdg", sha, true},
		{"directory", sha, false},
		{"mdg", sha, false},
		{"mdg", "next", false},
		{"mdg", "next", false}, // directory fallback must not be stored as an MDG result
	} {
		log.Reset()
		// Reusing the cold Heat would hide fields missing from the cache.
		inputs.Forks[0].Heat = &heat.HeatResult{Score: 80}
		opts.CentralityBackend, opts.CentralityHeadSHA = tc.backend, tc.revision
		opts.CentralityRepoPath = tmp + "/missing"
		if skip, err := RunPipeline(t.Context(), opts, inputs, &log); skip != nil || err != nil {
			t.Fatalf("skip=%v err=%v", skip, err)
		}
		if tc.hit && inputs.Forks[0].Heat.ChangeImpact != fork.Heat.ChangeImpact {
			t.Errorf("warm impact %v, cold %v", inputs.Forks[0].Heat.ChangeImpact, fork.Heat.ChangeImpact)
		}
		if strings.Contains(log.String(), "[cluster] cache hit") != tc.hit {
			t.Errorf("%s at %s: want hit=%t, log=%s", tc.backend, tc.revision, tc.hit, log.String())
		}
	}
}

// TestApplyAssignmentsToForks_EmptyNoiseDemotion pins the R3 contract:
// noise-clustered forks with no T2 data signal must have their
// NoveltyScore clamped to 0.5 (not the unconditional 1.0 the
// upstream assignment carries). The heat-level test
// TestApplyNoveltyToScore_EmptyNoise covers the score math; this
// test covers the branch in applyAssignmentsToForks that decides
// what to write into HeatResult.NoveltyScore in the first place.
func TestApplyAssignmentsToForks_EmptyNoiseDemotion(t *testing.T) {
	// Build a single fork with T2 = nil (the strongest "empty" signal:
	// the upstream compare call never returned a diff).
	emptyFork := EnrichedFork{
		T1: forge.T1Data{ID: "o/empty", Owner: "o", Name: "empty"},
		Heat: &heat.HeatResult{
			Score: 40,
		},
	}
	// Build a non-empty fork with T2.AheadCount > 0 — the demotion
	// must NOT apply.
	liveFork := EnrichedFork{
		T1: forge.T1Data{ID: "o/live", Owner: "o", Name: "live"},
		T2: &forge.T2Data{AheadCount: 3, MNA: 1},
		Heat: &heat.HeatResult{
			Score: 40,
		},
	}
	forks := []EnrichedFork{emptyFork, liveFork}

	clusters := []Cluster{
		{ID: "noise", Members: []string{"o/empty", "o/live"}},
	}
	// Both assignments carry Novelty=1.0 from the cluster run; the
	// empty-noise branch must override only the empty fork.
	assignments := []Assignment{
		{ForkID: "o/empty", Cluster: "noise", Novelty: 1.0},
		{ForkID: "o/live", Cluster: "noise", Novelty: 1.0},
	}

	applyAssignmentsToForks(clusters, assignments, forks)

	// Empty noise: NoveltyScore demoted to 0.5.
	if got := forks[0].Heat.NoveltyScore; got != 0.5 {
		t.Errorf("empty noise: NoveltyScore = %v, want 0.5", got)
	}
	// Non-empty noise: NoveltyScore passes through at 1.0.
	if got := forks[1].Heat.NoveltyScore; got != 1.0 {
		t.Errorf("live noise: NoveltyScore = %v, want 1.0", got)
	}
	// Both should be marked noise.
	if forks[0].Heat.ClusterID != "noise" {
		t.Errorf("empty: ClusterID = %q, want noise", forks[0].Heat.ClusterID)
	}
	if forks[1].Heat.ClusterID != "noise" {
		t.Errorf("live: ClusterID = %q, want noise", forks[1].Heat.ClusterID)
	}
	// Score should be bumped by the novelty bonus. Empty noise:
	// 40 + 0.5*5 = 42.5; live noise: 40 + 1.0*5 = 45.
	if got := forks[0].Heat.Score; got != 42.5 {
		t.Errorf("empty noise: Score = %v, want 42.5", got)
	}
	if got := forks[1].Heat.Score; got != 45 {
		t.Errorf("live noise: Score = %v, want 45", got)
	}

	// Sanity: an empty fork in a non-noise cluster is NOT demoted.
	// The branch is noise-only; a demoted empty fork in a real
	// cluster would be a separate (and unjustified) change.
	emptyInCluster := EnrichedFork{
		T1:   forge.T1Data{ID: "o/emptyc", Owner: "o", Name: "emptyc"},
		Heat: &heat.HeatResult{Score: 40},
	}
	forks2 := []EnrichedFork{emptyInCluster}
	applyAssignmentsToForks(
		[]Cluster{{ID: "c0", Label: "real", Members: []string{"o/emptyc"}}},
		[]Assignment{{ForkID: "o/emptyc", Cluster: "c0", Novelty: 0.2}},
		forks2,
	)
	if got := forks2[0].Heat.NoveltyScore; got != 0.2 {
		t.Errorf("empty-in-cluster: NoveltyScore = %v, want 0.2 (no demotion outside noise)", got)
	}
}

func TestMDGCachedAdapter_ScoreFork(t *testing.T) {
	a := &mdgCachedAdapter{cache: mdg.MDGCache{
		Scores: map[string]float64{
			"example.com/m/internal/auth": 0.4,
			"example.com/m/internal/util": 0.2,
		},
	}}
	// Exact path match against the score table.
	got := a.ScoreFork([]string{"example.com/m/internal/auth"})
	if got <= 0 || got > 1 {
		t.Fatalf("ScoreFork(auth) out of (0,1]: %v", got)
	}
	// Unknown path → 0.
	if got := a.ScoreFork([]string{"unknown/path"}); got != 0 {
		t.Fatalf("ScoreFork(unknown) = %v, want 0", got)
	}
	// Empty input → 0.
	if got := a.ScoreFork(nil); got != 0 {
		t.Fatalf("ScoreFork(nil) = %v, want 0", got)
	}
}

type pipelineSiblingSearcher struct {
	upstreamSim float64
	forkSims    map[string]float64
	forkCalls   int
}

func (p *pipelineSiblingSearcher) SearchSiblings(_ context.Context, _ forge.ParentData, _ embed.Embedder, _ ReadmeFetcher, _ int) (float64, int, error) {
	return p.upstreamSim, 5, nil
}

func (p *pipelineSiblingSearcher) SearchForkIntentSiblings(_ context.Context, _ forge.ParentData, _ []ForkIntentSiblingInput, _ embed.Embedder, _ ReadmeFetcher, _ int) (map[string]float64, int, error) {
	p.forkCalls++
	return p.forkSims, 5, nil
}

func TestPipeline_ForkIntentSiblingSimAssignsPerForkScores(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go"}, 10),
		makePipelineFork("o/a2", 3, []string{"Alpha/y.go"}, 10),
	}
	searcher := &pipelineSiblingSearcher{forkSims: map[string]float64{
		"o/a1": 0.2,
		"o/a2": 0.8,
	}}
	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              10,
		Epsilon:           0.6,
		MinClusterSize:    2,
		Embedder:          pipelineStubEmbedder{},
		SiblingSimEnabled: true,
		SiblingSimMode:    SiblingSimModeForkIntent,
		SiblingSearcher:   searcher,
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
		ReadmeFetcher: &dummyReadmeFetcher{},
	}
	var buf bytes.Buffer
	skip, err := RunPipeline(context.Background(), opts, inputs, &buf)
	if err != nil || skip != nil {
		t.Fatalf("RunPipeline err=%v skip=%+v log=%s", err, skip, buf.String())
	}
	if forks[0].Heat.SiblingSim != 0.2 || forks[1].Heat.SiblingSim != 0.8 {
		t.Fatalf("SiblingSim=(%v,%v), want (0.2,0.8)", forks[0].Heat.SiblingSim, forks[1].Heat.SiblingSim)
	}
	if forks[1].Heat.Score <= forks[0].Heat.Score {
		t.Fatalf("higher fork-intent sim should produce higher score: fork1=%v fork2=%v", forks[0].Heat.Score, forks[1].Heat.Score)
	}
}

func TestPipeline_ForkIntentSiblingSimBypassesClusterCache(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmp)
	t.Setenv("HOME", tmp)
	if err := SaveCache(ClusterCache{
		SchemaVersion:     SchemaVersion,
		ComputedAt:        time.Now().UTC(),
		EmbedderModel:     embed.BuiltinModelName,
		ConfigFingerprint: "test-fingerprint",
		Provider:          "github",
		Owner:             "up",
		Repo:              "stream",
		Epsilon:           0.6,
		MinClusterSize:    2,
		TopM:              10,
		Clusters:          []Cluster{{ID: "cached", Members: []string{"o/a1", "o/a2"}, Label: "cached"}},
		Assignments: []Assignment{
			{ForkID: "o/a1", Cluster: "cached", Novelty: 0.1},
			{ForkID: "o/a2", Cluster: "cached", Novelty: 0.1},
		},
	}); err != nil {
		t.Fatalf("SaveCache: %v", err)
	}
	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go"}, 10),
		makePipelineFork("o/a2", 3, []string{"Alpha/y.go"}, 10),
	}
	searcher := &pipelineSiblingSearcher{forkSims: map[string]float64{"o/a1": 0.6}}
	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              10,
		Epsilon:           0.6,
		MinClusterSize:    2,
		Embedder:          pipelineStubEmbedder{},
		SiblingSimEnabled: true,
		SiblingSimMode:    SiblingSimModeForkIntent,
		SiblingSearcher:   searcher,
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
		ReadmeFetcher: &dummyReadmeFetcher{},
	}
	var buf bytes.Buffer
	skip, err := RunPipeline(context.Background(), opts, inputs, &buf)
	if err != nil || skip != nil {
		t.Fatalf("RunPipeline err=%v skip=%+v log=%s", err, skip, buf.String())
	}
	if searcher.forkCalls != 1 {
		t.Fatalf("fork-intent search calls=%d want 1 (log=%s)", searcher.forkCalls, buf.String())
	}
	if forks[0].Heat.SiblingSim != 0.6 {
		t.Fatalf("fork o/a1 SiblingSim=%v want 0.6", forks[0].Heat.SiblingSim)
	}
}

func TestPipeline_UpstreamSiblingSimStillAssignsRunWideScore(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go"}, 10),
		makePipelineFork("o/a2", 3, []string{"Alpha/y.go"}, 10),
	}
	searcher := &pipelineSiblingSearcher{upstreamSim: 0.4}
	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              10,
		Epsilon:           0.6,
		MinClusterSize:    2,
		Embedder:          pipelineStubEmbedder{},
		SiblingSimEnabled: true,
		SiblingSearcher:   searcher,
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
		ReadmeFetcher: &dummyReadmeFetcher{},
	}
	var buf bytes.Buffer
	skip, err := RunPipeline(context.Background(), opts, inputs, &buf)
	if err != nil || skip != nil {
		t.Fatalf("RunPipeline err=%v skip=%+v log=%s", err, skip, buf.String())
	}
	for _, fork := range forks {
		if fork.Heat.SiblingSim != 0.4 {
			t.Fatalf("%s SiblingSim=%v want 0.4", fork.T1.ID, fork.Heat.SiblingSim)
		}
	}
}

func TestRunPipeline_InsufficientCandidates(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	forks := make([]EnrichedFork, 8)
	for i := range forks {
		forks[i] = makePipelineFork(fmt.Sprintf("o/f%d", i), 3, []string{"Alpha/x.go"}, 10)
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Forks:         forks,
	}

	var log bytes.Buffer
	skip, err := RunPipeline(context.Background(), PipelineOptions{
		Enabled:        true,
		TopN:           10,
		Epsilon:        0.6,
		MinClusterSize: 3,
	}, inputs, &log)
	if err != nil {
		t.Fatalf("RunPipeline: %v", err)
	}
	if skip == nil || skip.Code != "insufficient_candidates" {
		t.Fatalf("skip = %+v, want insufficient_candidates; log: %s", skip, log.String())
	}
	for _, fork := range forks {
		if fork.Heat.ClusterID != "" || fork.Heat.NoveltyScore != 0 {
			t.Errorf("fork %s received assignment %+v", fork.T1.ID, fork.Heat)
		}
	}
}

func TestRunPipeline_CacheBypassedByThreshold(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", tmp)
	t.Setenv("HOME", tmp)

	forks := make([]EnrichedFork, 8)
	assignments := make([]Assignment, 8)
	members := make([]string, 8)
	for i := range forks {
		id := fmt.Sprintf("o/f%d", i)
		forks[i] = makePipelineFork(id, 3, []string{"Alpha/x.go"}, 10)
		assignments[i] = Assignment{ForkID: id, Cluster: "cached", Novelty: 0.5}
		members[i] = id
	}
	// Write the cache under the exact fingerprint RunPipeline would compute
	// for these options, so the entry is a genuine cache hit. Without this
	// the fingerprint mismatch alone would reject the cache and the test
	// would pass even if the candidate gate ran after the cache lookup.
	// TopN is pinned to len(candidates) because the cap (10) exceeds the 8
	// eligible forks, and MinimumCandidates is the default 10.
	fingerprint, err := Config{
		EmbedderID:        embed.BuiltinModelName,
		PreprocessID:      "v1",
		Weights:           [4]float32{0.3, 0.3, 0.2, 0.2},
		WeakSignalsID:     "v1",
		Epsilon:           0.6,
		MinClusterSize:    3,
		TopN:              len(forks),
		MinimumCandidates: 10,
	}.Fingerprint()
	if err != nil {
		t.Fatalf("Fingerprint: %v", err)
	}
	if err := SaveCache(ClusterCache{
		SchemaVersion:         SchemaVersion,
		ComputedAt:            time.Now().UTC(),
		EmbedderModel:         embed.BuiltinModelName,
		ComparisonFingerprint: comparisonFingerprint("", forks),
		ConfigFingerprint:     fingerprint,
		Provider:              "github",
		Owner:                 "up",
		Repo:                  "stream",
		Epsilon:               0.6,
		MinClusterSize:        3,
		TopM:                  10,
		Clusters:              []Cluster{{ID: "cached", Members: members}},
		Assignments:           assignments,
	}); err != nil {
		t.Fatalf("SaveCache: %v", err)
	}

	// Guard the guard: if this entry is not a loadable cache hit, the
	// assertions below pass for the wrong reason and no longer detect a
	// cache lookup that runs ahead of the candidate gate.
	if _, ok := LoadCache("github", "up", "stream", "", embed.BuiltinModelName, fingerprint); !ok {
		t.Fatal("seeded cache is not a valid hit; test would be vacuous")
	}

	var log bytes.Buffer
	skip, err := RunPipeline(context.Background(), PipelineOptions{
		Enabled:        true,
		TopN:           10,
		Epsilon:        0.6,
		MinClusterSize: 3,
	}, PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Forks:         forks,
	}, &log)
	if err != nil {
		t.Fatalf("RunPipeline: %v", err)
	}
	if skip == nil || skip.Code != "insufficient_candidates" {
		t.Fatalf("skip = %+v, want insufficient_candidates; log: %s", skip, log.String())
	}
	for _, fork := range forks {
		if fork.Heat.ClusterID != "" || fork.Heat.NoveltyScore != 0 {
			t.Errorf("cached assignment applied to %s: %+v", fork.T1.ID, fork.Heat)
		}
	}
}

// TestRunPipeline_ZeroValueOptionDefaults pins the review contract that
// zero-value options (uncapped TopN, unset Epsilon / MinClusterSize) and a
// nil logger are defaulted rather than skipped as invalid_config.
func TestRunPipeline_ZeroValueOptionDefaults(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go"}, 90),
		makePipelineFork("o/a2", 4, []string{"Alpha/y.go"}, 85),
		makePipelineFork("o/a3", 5, []string{"Alpha/z.go"}, 80),
	}
	skip, err := RunPipeline(context.Background(), PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		Embedder:          pipelineStubEmbedder{},
	}, PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
	}, nil)
	if err != nil {
		t.Fatalf("RunPipeline: %v", err)
	}
	if skip != nil {
		t.Fatalf("zero-value options must not skip, got %+v", skip)
	}
	for _, fork := range forks {
		if fork.Heat.ClusterID == "" {
			t.Errorf("fork %s: no cluster assignment", fork.T1.ID)
		}
	}
}

func TestRunPipeline_ExplicitZeroEpsilon(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	// Reuse one cache location: explicit zero must not reuse the default's clusters.
	for _, explicit := range []bool{false, true, false} {
		forks := []EnrichedFork{
			makePipelineFork("o/a", 3, []string{"Alpha/x.go"}, 90),
			makePipelineFork("o/b", 3, []string{"Beta/x.go"}, 85),
			makePipelineFork("o/c", 3, []string{"Gamma/x.go"}, 80),
		}
		skip, err := RunPipeline(context.Background(), PipelineOptions{
			Enabled: true, MinimumCandidates: 1, EpsilonSet: explicit,
			Embedder: pipelineStubEmbedder{},
		}, PipelineInputs{
			Provider: "github", UpstreamOwner: "up", UpstreamRepo: "stream",
			Upstream: parentDataFixture(), Forks: forks,
		}, nil)
		if err != nil || skip != nil {
			t.Fatalf("explicit zero=%v: err=%v skip=%+v", explicit, err, skip)
		}
		want := "c0"
		if explicit {
			want = "noise"
		}
		for _, fork := range forks {
			if fork.Heat.ClusterID != want {
				t.Errorf("explicit zero=%v: %s cluster=%q, want %q", explicit, fork.T1.ID, fork.Heat.ClusterID, want)
			}
		}
	}
}

// failingEmbedder succeeds at construction and fails at embed time — the shape
// of a corrupt model_optimized.onnx or an ONNX allocation failure.
type failingEmbedder struct{ calls int }

func (f *failingEmbedder) Embed(_ context.Context, _ []string) ([]embed.Vector, error) {
	f.calls++
	return nil, errors.New("onnx allocation failed")
}
func (f *failingEmbedder) Dim() int { return 8 }

// README.md and docs/embedders.md both promise that an unavailable embedder
// degrades to lexical with a warning and leaves clustering working. That held
// only when init failed; a failure *after* init dropped clustering entirely.
func TestPipeline_PostInitEmbedFailureFallsBackToLexical(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go", "Alpha/y.go"}, 90),
		makePipelineFork("o/a2", 4, []string{"Alpha/z.go", "Alpha/w.go"}, 85),
		makePipelineFork("o/a3", 5, []string{"Alpha/m.go", "Alpha/n.go"}, 80),
	}
	broken := &failingEmbedder{}
	opts := PipelineOptions{
		Enabled:           true,
		MinimumCandidates: 1,
		TopN:              10,
		Epsilon:           0.6,
		MinClusterSize:    3,
		Embedder:          broken,
	}
	inputs := PipelineInputs{
		Provider:      "github",
		UpstreamOwner: "up",
		UpstreamRepo:  "stream",
		Upstream:      parentDataFixture(),
		Forks:         forks,
	}

	var buf bytes.Buffer
	skip, err := RunPipeline(context.Background(), opts, inputs, &buf)
	if err != nil {
		t.Fatalf("RunPipeline: %v\nlog: %s", err, buf.String())
	}
	if broken.calls == 0 {
		t.Fatal("the failing embedder was never called; test proves nothing")
	}
	if skip != nil && skip.Code == "embedder_failed" {
		t.Errorf("clustering was skipped instead of falling back to lexical: %+v\nlog: %s", skip, buf.String())
	}
	if !strings.Contains(buf.String(), "falling back to lexical") {
		t.Errorf("no lexical-fallback warning emitted\nlog: %s", buf.String())
	}
}

// A cancelled context is the caller leaving, not embedder degradation — it must
// not trigger a full lexical re-embed of the same work.
func TestPipeline_CancelledContextDoesNotFallBack(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	forks := []EnrichedFork{
		makePipelineFork("o/a1", 3, []string{"Alpha/x.go"}, 90),
		makePipelineFork("o/a2", 4, []string{"Alpha/z.go"}, 85),
		makePipelineFork("o/a3", 5, []string{"Alpha/m.go"}, 80),
	}
	broken := &failingEmbedder{}
	opts := PipelineOptions{
		Enabled: true, MinimumCandidates: 1, TopN: 10,
		Epsilon: 0.6, MinClusterSize: 3, Embedder: broken,
	}
	inputs := PipelineInputs{
		Provider: "github", UpstreamOwner: "up", UpstreamRepo: "stream",
		Upstream: parentDataFixture(), Forks: forks,
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var buf bytes.Buffer
	if _, err := RunPipeline(ctx, opts, inputs, &buf); err == nil && strings.Contains(buf.String(), "falling back to lexical") {
		t.Errorf("cancelled run re-embedded lexically instead of bailing\nlog: %s", buf.String())
	}
}

// The archive must match the SHA used to key the resulting MDG cache.
func TestLoadOrComputeMDGRequestsPinnedArchive(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	want := errors.New("stop after resolving snapshot")
	called := false
	_, ok, err := loadOrComputeMDG(context.Background(), PipelineOptions{CentralityHeadSHA: "deadbeef"}, PipelineInputs{
		Provider: "github", UpstreamOwner: "owner", UpstreamRepo: "repo",
		ArchiveLink: func(ctx context.Context, owner, repo, ref string) (*url.URL, error) {
			called = true
			if owner != "owner" || repo != "repo" || ref != "deadbeef" {
				t.Fatalf("unexpected snapshot: %s/%s@%s", owner, repo, ref)
			}
			return nil, want
		},
	}, io.Discard)
	if !called || ok || !errors.Is(err, want) {
		t.Fatalf("called=%v ok=%v err=%v", called, ok, err)
	}
}

type countingCentralityTree int

func (c *countingCentralityTree) Tree(context.Context, string, string) ([]string, error) {
	*c++
	return []string{"src/main.go"}, nil
}

func TestDirectoryCentralitySourceHost(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	var calls countingCentralityTree
	inputs := PipelineInputs{Provider: "github", UpstreamOwner: "o", UpstreamRepo: "r", TreeSource: &calls}
	for _, host := range []string{"git.example.com", "github.com", "github.com"} {
		inputs.Host = host
		if _, ok := loadOrComputeDirCentrality(t.Context(), inputs, io.Discard); !ok {
			t.Fatal("centrality unavailable")
		}
	}
	if calls != 2 {
		t.Fatalf("expected a fresh computation per host and a same-host hit, got %d computations", calls)
	}
}

func TestTopicIDFDefaultRejectsPreUpgradeMembership(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	run := func(applyTopics bool) ([]EnrichedFork, bool) {
		t.Helper()
		forks := []EnrichedFork{
			makePipelineFork("o/first", 3, []string{"src/core.go"}, 20),
			makePipelineFork("o/second", 3, []string{"src/core.go"}, 19),
			makePipelineFork("o/third", 3, []string{"src/core.go"}, 18),
		}
		// The previous TUI omitted these topics. The embedded table now
		// displaces the first fork even though TopN and the model stay fixed.
		if applyTopics {
			heat.NewScorer(nil).Finalize(forks[0].Heat, 0, heat.PenaltyInput{
				AheadKnown: true, AheadAllBranches: 3, ForkTopics: []string{"cert-manager"}, ParentTopics: []string{"kubernetes"},
			})
			if forks[0].Heat.Score >= forks[2].Heat.Score {
				t.Fatal("fixture no longer changes membership")
			}
		}
		var log bytes.Buffer
		skip, err := RunPipeline(t.Context(), PipelineOptions{Enabled: true, MinimumCandidates: 2, TopN: 2, MinClusterSize: 2, Embedder: pipelineStubEmbedder{}}, PipelineInputs{Provider: "github", UpstreamOwner: "up", UpstreamRepo: "r", Forks: forks}, &log)
		if err != nil || skip != nil {
			t.Fatalf("pipeline skip=%v err=%v log=%s", skip, err, log.String())
		}
		return forks, strings.Contains(log.String(), "cache hit")
	}
	old, _ := run(false)
	if old[0].Heat.ClusterID == "" || old[2].Heat.ClusterID != "" {
		t.Fatal("invalid pre-upgrade fixture")
	}
	if _, hit := run(false); !hit {
		t.Fatal("pre-upgrade fixture did not seed a usable cache")
	}
	current, hit := run(true)
	if hit || current[0].Heat.ClusterID != "" || current[2].Heat.ClusterID == "" {
		t.Fatalf("reused stale assignments: hit=%t first=%q third=%q", hit, current[0].Heat.ClusterID, current[2].Heat.ClusterID)
	}
	if _, hit := run(true); !hit {
		t.Fatal("current membership should remain cacheable")
	}
}
