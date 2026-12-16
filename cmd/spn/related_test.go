package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/cluster"
	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	"github.com/svnbjrn/spoon/internal/store"
)

type relatedFakeForge struct {
	fakeForge
	configured []string
	discovery  bool
	authHost   string
}

func (f *relatedFakeForge) Auth(context.Context) (forge.AuthInfo, error) {
	return forge.AuthInfo{Provider: forge.ProviderGitHub, Host: f.authHost, Tier: forge.AuthCLI, Concurrency: 2}, nil
}

func (f *relatedFakeForge) ConfigureRelatedRepos(repos []string) error {
	f.configured = repos
	return nil
}

func (f *relatedFakeForge) ConfigureRelatedDiscovery(enabled bool) error {
	f.discovery = enabled
	return nil
}

func (f *relatedFakeForge) ListForks(ctx context.Context, owner, name string) (<-chan forge.ForkMsg, error) {
	if !f.discovery {
		return f.fakeForge.ListForks(ctx, owner, name)
	}
	ch := make(chan forge.ForkMsg, len(f.forks)+1)
	for _, fork := range f.forks {
		ch <- forge.ForkMsg{Fork: fork}
	}
	var outcomes []forge.RelatedRepoOutcome
	for _, fork := range f.forks {
		if fork.IsRelated() {
			outcomes = append(outcomes, forge.RelatedRepoOutcome{Repository: fork.ID, Status: "verified"})
		}
	}
	ch <- forge.ForkMsg{Report: &forge.AcquisitionReport{
		Related: outcomes,
		RelatedDiscovery: &forge.RelatedDiscoveryReport{
			Enabled: true, Scope: "github_default_branch_index", Status: "searched", Candidates: len(f.forks), Queries: 1, Pages: 1,
		},
	}}
	close(ch)
	return ch, nil
}

func TestRelatedDiscoveryRequiresOptIn(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		enabled  bool
		manual   bool
		authHost string
	}{
		// Only --related-discovery authorizes commit search, even with manual candidates.
		{"default", []string{"up/repo"}, false, false, ""},
		{"opt in", []string{"up/repo", "--related-discovery"}, true, false, ""},
		{"manual", []string{"up/repo", "--related-repo", "other/copy"}, false, true, ""},
		{"both", []string{"up/repo", "--related-discovery", "--related-repo", "other/copy"}, true, true, ""},
		{"gitlab URL", []string{"gitlab.com/up/repo"}, false, false, ""},
		{"gitea flag", []string{"up/repo", "--forge", "gitea"}, false, false, ""},
		{"enterprise host", []string{"up/repo", "--forge-host", "github.example.com"}, false, false, ""},
		{"enterprise effective auth", []string{"up/repo", "--related-discovery"}, false, false, "github.example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateSpoonRun(t)
			fake := &relatedFakeForge{authHost: tc.authHost, fakeForge: fakeForge{parent: forge.ParentData{FullName: "up/repo", DefaultBranch: "main"}}}
			old := providerFactory
			t.Cleanup(func() { providerFactory = old })
			providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
				return fake, "up/repo", nil
			}
			args := append([]string{"list"}, tc.args...)
			args = append(args, "--tier", "1", "--no-embed", "--no-voyage", "--no-cluster")
			var stdout, stderr bytes.Buffer
			if code := runForksWith(args, &stdout, &stderr); code != 0 {
				t.Fatalf("code=%d stderr=%s", code, stderr.String())
			}
			if fake.discovery != tc.enabled || (len(fake.configured) > 0) != tc.manual {
				t.Fatalf("discovery=%v manual=%v", fake.discovery, fake.configured)
			}
			if tc.enabled && !strings.Contains(stderr.String(), `"relatedDiscovery"`) {
				t.Fatalf("empty native report dropped discovery evidence: %s", stderr.String())
			}
		})
	}
}

type relatedCacheEmbedder struct {
	stubEmbedder
	calls atomic.Int32
}

func (e *relatedCacheEmbedder) Embed(ctx context.Context, texts []string) ([]embed.Vector, error) {
	e.calls.Add(1)
	return e.stubEmbedder.Embed(ctx, texts)
}

func TestRelatedDiscoveryBypassesAndPreservesNativeClusterCache(t *testing.T) {
	isolateSpoonRun(t)
	now := time.Now()
	fake := &relatedFakeForge{fakeForge: *makeClusterForks(now, now.Add(-7*24*time.Hour))}
	oldProvider, oldEmbedder := providerFactory, embedderHookForTest
	t.Cleanup(func() { providerFactory, embedderHookForTest = oldProvider, oldEmbedder })
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		return fake, "up/stream", nil
	}
	embedder := &relatedCacheEmbedder{stubEmbedder: stubEmbedder{dim: 8}}
	embedderHookForTest = embedder
	run := func(extra ...string) {
		t.Helper()
		args := append([]string{"list", "up/stream", "--tier", "2", "--no-embed", "--no-voyage"}, extra...)
		var stdout, stderr bytes.Buffer
		if code := runForksWith(args, &stdout, &stderr); code != 0 {
			t.Fatalf("code=%d stderr=%s", code, stderr.String())
		}
	}
	run()
	cachePath := cluster.CachePath("github", "up", "stream")
	before, err := os.ReadFile(cachePath)
	if err != nil || embedder.calls.Load() == 0 {
		t.Fatalf("native fixture did not create cluster cache: %v; embed calls=%d", err, embedder.calls.Load())
	}
	embedder.calls.Store(0)
	run()
	if embedder.calls.Load() != 0 {
		t.Fatal("native fixture did not reuse the populated cluster cache")
	}
	// Identical candidate counts intentionally exercise the cache-hit condition:
	// automatic membership may change even when the capped count stays equal.
	for _, extra := range [][]string{{"--related-discovery"}, {"--related-repo", "known/copy"}} {
		embedder.calls.Store(0)
		run(extra...)
		if embedder.calls.Load() == 0 {
			t.Fatalf("related run reused native assignments: args=%v", extra)
		}
		after, err := os.ReadFile(cachePath)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("related run replaced native cluster cache: args=%v err=%v", extra, err)
		}
	}
}

func TestRelatedDiscoveryExportsWithoutManualCandidates(t *testing.T) {
	isolateSpoonRun(t)
	now := time.Now().UTC()
	fake := &relatedFakeForge{fakeForge: fakeForge{
		parent: forge.ParentData{FullName: "up/repo", DefaultBranch: "main", PushedAt: now},
		forks: []forge.T1Data{{ID: "discovered/copy", Owner: "discovered", Name: "copy", PushedAt: now.Add(time.Hour),
			Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", CommonAncestorSHA: "abc"}}},
	}}
	old := providerFactory
	t.Cleanup(func() { providerFactory = old })
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		return fake, "up/repo", nil
	}
	var stdout, stderr bytes.Buffer
	if code := runForksWith([]string{"list", "up/repo", "--related-discovery", "--tier", "1", "--no-embed", "--no-voyage", "--no-cluster"}, &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	var row map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &row); err != nil || row["relationship"] == nil || row["id"] != "discovered/copy" {
		t.Fatalf("discovered row missing: stdout=%s err=%v", stdout.String(), err)
	}
	if !fake.discovery || len(fake.configured) != 0 || !strings.Contains(stderr.String(), `"candidates":1`) {
		t.Fatalf("discovery=%v manual=%v stderr=%s", fake.discovery, fake.configured, stderr.String())
	}
}

func TestRelatedDiscoveryDiagnosticPreservesPartialCoverage(t *testing.T) {
	discovery := &forge.RelatedDiscoveryReport{
		Enabled: true, Status: "partial", Scope: "github_default_branch_index", Candidates: 2,
		Queries: 4, Pages: 6, Truncated: true, Incomplete: true, Reasons: []string{"rate_reserve", "page_limit"},
	}
	var stderr bytes.Buffer
	emitAcquisitionReport(&stderr, &forge.AcquisitionReport{RelatedDiscovery: discovery})
	var envelope struct {
		Info struct {
			Message string                  `json:"message"`
			Details forge.AcquisitionReport `json:"details"`
		} `json:"info"`
	}
	if err := json.Unmarshal(stderr.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	got := envelope.Info.Details.RelatedDiscovery
	if got == nil || !got.Incomplete || !got.Truncated || got.Status != "partial" || got.Candidates != 2 {
		t.Fatalf("partial coverage lost: %s", stderr.String())
	}
	for _, text := range []string{"best effort", "default-branch index", "rate_reserve", "page_limit"} {
		if !strings.Contains(envelope.Info.Message, text) {
			t.Fatalf("missing %q in %s", text, envelope.Info.Message)
		}
	}
}

func TestRelatedInputsRejectBeforeProvider(t *testing.T) {
	isolateSpoonRun(t)
	old := providerFactory
	t.Cleanup(func() { providerFactory = old })
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		t.Fatal("invalid related input reached provider")
		return nil, "", nil
	}
	for _, args := range [][]string{
		{"list", "up/repo", "--related-repo"},
		{"list", "up/repo", "--related-repo", "../bad"},
		{"list", "topic:go", "--related-repo", "other/repo"},
		{"list", "gitlab.com/up/repo", "--related-repo", "other/repo"},
		{"list", "up/repo", "--forge-host", "github.example.com", "--related-repo", "other/repo"},
		{"list", "up/repo", "second/repo", "--related-repo", "other/repo"},
		{"list", "--related-repo", "other/repo", "up/repo", "--", "second/repo"},
	} {
		var stdout, stderr bytes.Buffer
		if code := runForksWith(args, &stdout, &stderr); code != 2 || !strings.Contains(stderr.String(), "bad_input") {
			t.Fatalf("args=%v code=%d stderr=%s", args, code, stderr.String())
		}
	}
}

func TestRelatedFlagsReachProviderAndExports(t *testing.T) {
	isolateSpoonRun(t)
	proof := &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "up/repo", CandidateRepo: "other/repo", CommonAncestorSHA: "abc", CandidateHeadSHA: "def"}
	now := time.Now().UTC()
	fake := &relatedFakeForge{fakeForge: fakeForge{
		parent: forge.ParentData{FullName: "up/repo", DefaultBranch: "main", PushedAt: now},
		forks:  []forge.T1Data{{ID: "other/repo", Owner: "other", Name: "repo", PushedAt: now.Add(time.Hour), Relationship: proof}},
	}}
	old := providerFactory
	t.Cleanup(func() { providerFactory = old })
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		return fake, "up/repo", nil
	}
	for _, format := range []string{"json", "csv"} {
		args := []string{"list", "up/repo", "--related-repo", "Other/Repo", "--related-repo", "other/repo", "--tier", "1", "--no-embed", "--no-voyage", "--no-cluster"}
		if format == "csv" {
			args = append(args, "--csv")
		}
		var stdout, stderr bytes.Buffer
		if code := runForksWith(args, &stdout, &stderr); code != 0 {
			t.Fatalf("%s: code=%d stderr=%s", format, code, stderr.String())
		}
		if len(fake.configured) != 1 || fake.configured[0] != "other/repo" {
			t.Fatalf("configured=%v", fake.configured)
		}
		if format == "json" {
			var row map[string]any
			if err := json.Unmarshal(bytes.TrimSpace(stdout.Bytes()), &row); err != nil || row["relationship"] == nil || row["t2"] != nil {
				t.Fatalf("JSON=%s err=%v", stdout.String(), err)
			}
		} else {
			rows, err := csv.NewReader(&stdout).ReadAll()
			if err != nil || len(rows) != 2 || len(rows[0]) != len(rows[1]) {
				t.Fatalf("CSV=%v err=%v", rows, err)
			}
			if rows[0][24] != "relationship" || rows[1][24] != "shared_ancestry" || rows[1][11] != "" {
				t.Fatalf("CSV relationship or unknown divergence lost: %v", rows)
			}
		}
	}
}

func TestRelatedUnavailableComparisonDoesNotExportZero(t *testing.T) {
	r := forksops.Result{Fork: forge.T1Data{Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry"}}, ComparisonUnavailable: "incomplete_history"}
	row := forkToJSON(r)
	if row["t2"] != nil || row["comparison_unavailable"] != "incomplete_history" {
		t.Fatalf("JSON=%v", row)
	}
	cols := forkToCSVRow(r)
	if cols[11] != "" || cols[len(cols)-1] != "incomplete_history" {
		t.Fatalf("CSV=%v", cols)
	}
}

func TestRelatedInvalidationDeletesInsteadOfRepersistingSnapshot(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "spoon.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	auth := forge.AuthInfo{Provider: forge.ProviderGitHub, Host: "github.com"}
	r := forksops.Result{Fork: forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", VerifiedAt: time.Now().UTC()}}}
	if _, err := persistForkSnapshot(ctx, db, auth, "up", "repo", "", r); err != nil {
		t.Fatal(err)
	}
	r.RelationshipInvalidated = true
	r.RelationshipCheckedAt = time.Now().UTC()
	r.ComparisonUnavailable = "witness_changed"
	if _, err := persistForkSnapshot(ctx, db, auth, "up", "repo", "", r); err != nil {
		t.Fatal(err)
	}
	snapshot, err := db.LoadRepoSnapshotExact(ctx, "github", "github.com", "up", "repo", "", "", "")
	if err != nil || snapshot != nil && len(snapshot.Forks) != 0 {
		t.Fatalf("invalidated relationship survived: %+v, err=%v", snapshot, err)
	}
	row := forkToJSON(r)
	if row["relationship_invalidated"] != true || row["relationship"] == nil || row["t2"] != nil {
		t.Fatalf("historical evidence lost invalidation: %v", row)
	}
}

func TestRelatedChangeUnitsUseComparisonBaseline(t *testing.T) {
	r := forksops.Result{
		Fork: forge.T1Data{ID: "related/copy", Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", UpstreamRepo: "seed/repo"}},
		T2: &forge.T2Data{Performed: true, CompareSource: "local_git", BaselineRepo: "root/project", ComparedBranch: "dev", BaseSHA: "base", HeadSHA: "head",
			Diffs: []forge.FileDiff{{Path: "a.go", Patch: "@@ -1 +1 @@ func Count() {\n-a\n+b\n", PatchSource: "local_git"}}},
	}
	row := forkToJSONDetailed(r, detailOptions{changeUnits: true, seed: "seed/repo"})
	units := row["changeUnits"].(map[string]any)
	if row["relationship"] == nil || units["complete"] != true || units["upstream"] != "root/project" || units["seed"] != "seed/repo" {
		t.Fatalf("related change units lost comparison identity: %+v", row)
	}
}

func TestRelatedShortlistExcludesInvalidatedRows(t *testing.T) {
	isolateSpoonRun(t)
	now := time.Now().UTC()
	stale := forge.T1Data{ID: "other/copy", Owner: "other", Name: "copy", PushedAt: now, Relationship: &forge.RelationshipEvidence{Kind: "shared_ancestry", VerifiedAt: now}}
	fake := &relatedFakeForge{fakeForge: fakeForge{
		parent: forge.ParentData{FullName: "up/repo", DefaultBranch: "main", PushedAt: now.Add(-time.Hour)},
		forks:  []forge.T1Data{stale},
		t2:     map[string]forge.T2Data{stale.ID: {RelationshipInvalidated: true, RelationshipCheckedAt: now.Add(time.Second), UnavailableReason: "witness_changed"}},
	}}
	old := providerFactory
	t.Cleanup(func() { providerFactory = old })
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		return fake, "up/repo", nil
	}
	for _, csv := range []bool{false, true} {
		args := []string{"list", "up/repo", "--related-discovery", "--shortlist", "1", "--no-cluster", "--no-embed", "--no-voyage"}
		if csv {
			args = append(args, "--csv")
		}
		var stdout, stderr bytes.Buffer
		if code := runForksWith(args, &stdout, &stderr); code != 0 || strings.Contains(stdout.String(), stale.ID) || !strings.Contains(stderr.String(), `"status":"changed"`) {
			t.Fatalf("csv=%v code=%d stdout=%s stderr=%s", csv, code, stdout.String(), stderr.String())
		}
	}
}
