// cmd/spn/forks_test.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/embed"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	"github.com/svnbjrn/spoon/internal/heat"
)

type fakeForge struct {
	parent     forge.ParentData
	forks      []forge.T1Data
	t2         map[string]forge.T2Data
	compareErr map[string]error
}

func (f *fakeForge) Auth(_ context.Context) (forge.AuthInfo, error) {
	return forge.AuthInfo{Tier: forge.AuthCLI, Concurrency: 2}, nil
}
func (f *fakeForge) Parent(_ context.Context, _, _ string) (forge.ParentData, error) {
	return f.parent, nil
}
func (f *fakeForge) ListForks(_ context.Context, _, _ string) (<-chan forge.ForkMsg, error) {
	ch := make(chan forge.ForkMsg, len(f.forks))
	for _, fk := range f.forks {
		ch <- forge.ForkMsg{Fork: fk}
	}
	close(ch)
	return ch, nil
}
func (f *fakeForge) Branches(_ context.Context, fk forge.T1Data, _ int) ([]forge.BranchRef, error) {
	return []forge.BranchRef{{Name: fk.DefaultBranch}}, nil
}
func (f *fakeForge) Compare(_ context.Context, fk forge.T1Data, _ string) (forge.T2Data, error) {
	if err := f.compareErr[fk.ID]; err != nil {
		return forge.T2Data{}, err
	}
	if t2, ok := f.t2[fk.ID]; ok {
		return t2, nil
	}
	return forge.T2Data{}, nil
}
func (f *fakeForge) Contributors(_ context.Context, _ forge.T1Data) (forge.T3Data, error) {
	return forge.T3Data{}, nil
}
func (f *fakeForge) Headroom() float64 { return 1.0 }

// isolateSpoonRun points every path a command writes at a temp tree and clears
// the Voyage environment. Tests that run a command end to end must call it.
//
// SPOON_NO_CONFIG is not isolation on its own, which is what these tests relied
// on: it suppresses reading config.json, but the durable store's location comes
// from XDG_CONFIG_HOME (store.DefaultPath), so runForksWith opened
// store.OpenDefault against the developer's real ~/.config/spoon/spoon.db and
// persisted its fixture forks into it. The Voyage variables are cleared for the
// same reason — with a key exported, an unisolated run is free to send fixture
// documents to a paid API.
func isolateSpoonRun(t *testing.T) {
	t.Helper()
	t.Setenv("SPOON_NO_CONFIG", "1")
	isolateSpoonHome(t)
}

func TestSpnForksList_emitsNDJSON(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", PushedAt: time.Now()},
			forks: []forge.T1Data{
				{ID: "o/a", Owner: "o", Name: "a", PushedAt: time.Now()},
				{ID: "o/b", Owner: "o", Name: "b", PushedAt: time.Now()},
			},
		}, "o/r", nil
	}
	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{"list", "o/r", "--tier", "1", "--no-cluster"}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 NDJSON lines, got %d:\n%s", len(lines), stdout.String())
	}
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Errorf("invalid JSON line %q: %v", line, err)
		}
	}
}

// TestSpnForksList_NetworkScopeAllDefaultsMaxDepth locks the contract that
// `spn forks list --network-scope=all` succeeds without an explicit
// --network-max-depth, because cmd/spn/forks.go defaults NetworkMaxDepth to
// 3 before validating the depth-must-be-positive constraint. Removing the
// default would break every existing flag combination that relies on it.
func TestSpnForksList_NetworkScopeAllDefaultsMaxDepth(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", PushedAt: time.Now()},
			forks: []forge.T1Data{
				{ID: "o/a", Owner: "o", Name: "a", PushedAt: time.Now()},
			},
		}, "o/r", nil
	}
	var stdout, stderr bytes.Buffer
	// No --network-max-depth. fakeForge does not implement ListForksBounded,
	// so Stream falls back to ListForks — that's fine; the test only asserts
	// the CLI accepts the flag combination.
	exit := runForksWith([]string{
		"list", "o/r", "--tier", "1", "--no-cluster",
		"--network-scope", "all",
	}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	// No bad-input envelope should appear; the run must accept the
	// --network-scope=all flag without an explicit --network-max-depth
	// because cmd/spn/forks.go defaults NetworkMaxDepth to 3 before
	// validating the depth-must-be-positive constraint.
	if strings.Contains(stderr.String(), "\"error\":") {
		t.Fatalf("unexpected error envelope in stderr:\n%s", stderr.String())
	}
}

func TestSpnForksList_NetworkScopeEqualsForm(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", PushedAt: time.Now()},
			forks: []forge.T1Data{
				{ID: "o/a", Owner: "o", Name: "a", PushedAt: time.Now()},
			},
		}, "o/r", nil
	}

	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{
		"list", "o/r", "--tier=1", "--no-cluster",
		"--network-scope=all",
		"--network-max-nodes=100",
		"--network-max-depth=2",
		"--network-max-pages=10",
		"--network-max-elapsed=30s",
	}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("= form failed: exit=%d stderr=%s", exit, stderr.String())
	}
	if strings.Contains(stderr.String(), "\"error\":") {
		t.Fatalf("unexpected error envelope in stderr:\n%s", stderr.String())
	}

	// Invalid or empty values with = must still fail with exit 2.
	for _, args := range [][]string{
		{"list", "o/r", "--network-scope=bogus"},
		{"list", "o/r", "--network-scope="},
		{"list", "o/r", "--csv=true"},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := runForksWith(args, &stdout, &stderr); code != 2 {
			t.Fatalf("args=%v: exit=%d want 2, stderr=%s", args, code, stderr.String())
		}
	}

	// Splitting must not rewrite flag values or tokens after --, and must
	// keep forks list --format=json intact for --view=atlas.
	gotQuery := splitForksListEqualsFlags("list", []string{"o/r", "--query", "--network-scope=all", "--", "--tier=1"})
	wantQuery := []string{"o/r", "--query", "--network-scope=all", "--", "--tier=1"}
	if strings.Join(gotQuery, "\x00") != strings.Join(wantQuery, "\x00") {
		t.Fatalf("splitForksListEqualsFlags mutated value/positional: got=%q want=%q", gotQuery, wantQuery)
	}
	gotListFmt := splitForksListEqualsFlags("list", []string{"o/r", "--view=atlas", "--format=json"})
	if strings.Join(gotListFmt, "\x00") != "o/r\x00--view=atlas\x00--format=json" {
		t.Fatalf("forks list --format=json was split unexpectedly: %q", gotListFmt)
	}
	gotExportFmt := splitForksListEqualsFlags("export", []string{"o/r", "--format=ndjson", "--out=out.ndjson", "-o=out2.ndjson"})
	if strings.Join(gotExportFmt, "\x00") != "o/r\x00--format\x00ndjson\x00--out\x00out.ndjson\x00-o\x00out2.ndjson" {
		t.Fatalf("forks export = flags not split: %q", gotExportFmt)
	}
}

func TestSpnHelpDocumentsNetworkScope(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := dispatch([]string{"--no-color", "--help"}, &stdout, &stderr); code != 0 {
		t.Fatalf("--help exit=%d stderr=%s", code, stderr.String())
	}
	help := stdout.String()
	for _, needle := range []string{
		"--network-scope direct|all",
		"--network-max-nodes N",
		"--network-max-depth N",
		"--network-max-pages N",
		"--network-max-elapsed DUR",
	} {
		if !strings.Contains(help, needle) {
			t.Fatalf("spn --help missing %q", needle)
		}
	}
}

// stubEmbedder mirrors the one in internal/dump/cluster_pipeline_test.go.
// First byte of each input text drives a deterministic axis.
type stubEmbedder struct{ dim int }

func (s *stubEmbedder) Embed(_ context.Context, texts []string) ([]embed.Vector, error) {
	dim := s.dim
	if dim == 0 {
		dim = 8
	}
	out := make([]embed.Vector, len(texts))
	for i, t := range texts {
		v := make(embed.Vector, dim)
		if t == "" {
			out[i] = v
			continue
		}
		seed := byte(0)
		if len(t) > 0 {
			seed = t[0]
		}
		axis := int(seed) % dim
		v[axis] = 1.0
		out[i] = v
	}
	return out, nil
}

func (s *stubEmbedder) Dim() int {
	if s.dim == 0 {
		return 8
	}
	return s.dim
}

// makeClusterForks returns ten fake forks split across two axes so the
// cluster pipeline's minimum-candidate gate is satisfied.
func makeClusterForks(now time.Time, parentPushed time.Time) *fakeForge {
	ids := []string{"o/a1", "o/a2", "o/a3", "o/a4", "o/a5", "o/z1", "o/z2", "o/z3", "o/z4", "o/z5"}
	paths := map[string]string{}
	for _, id := range ids {
		if strings.Contains(id, "/a") {
			paths[id] = "Alpha/" + id[3:] + ".go"
		} else {
			paths[id] = "Zeta/" + id[3:] + ".go"
		}
	}
	t2 := map[string]forge.T2Data{}
	forks := []forge.T1Data{}
	for _, id := range ids {
		parts := strings.SplitN(id, "/", 2)
		forks = append(forks, forge.T1Data{
			ID:            id,
			Owner:         parts[0],
			Name:          parts[1],
			PushedAt:      now,
			DefaultBranch: "main",
			Language:      "Go",
			Stars:         3,
		})
		t2[id] = forge.T2Data{
			AheadCount: 3,
			Diffs: []forge.FileDiff{
				{Path: paths[id], Additions: 5, Deletions: 1},
			},
		}
	}
	return &fakeForge{
		parent: forge.ParentData{DefaultBranch: "main", PushedAt: parentPushed},
		forks:  forks,
		t2:     t2,
	}
}

func TestSpnForksList_clusterFieldsPopulated(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()

	now := time.Now()
	parentPushed := now.Add(-7 * 24 * time.Hour)
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return makeClusterForks(now, parentPushed), "up/stream", nil
	}

	// We must reach into doForksList to install the test embedder before
	// Stream runs. The cleanest path is to override the embedder via a
	// post-parse hook; since we don't have one, drive the pipeline through
	// the public option struct directly by calling forksops.Stream after
	// configuring it. But the test entry point we're asked to extend is
	// runForksWith. Use an env-keyed test hook installed below.
	embedderHookForTest = &stubEmbedder{dim: 8}
	defer func() { embedderHookForTest = nil }()

	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{
		"list", "up/stream",
		"--tier", "2",
		"--cluster-epsilon", "0.6",
		"--cluster-min-size", "3",
	}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(lines) != 10 {
		t.Fatalf("expected 10 NDJSON lines, got %d:\n%s", len(lines), stdout.String())
	}
	gotCluster := 0
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if cid, ok := obj["clusterId"].(string); ok && cid != "" && cid != "noise" {
			gotCluster++
			if _, hasCount := obj["clusterMemberCount"]; !hasCount {
				t.Errorf("expected clusterMemberCount for fork with clusterId=%s", cid)
			}
		}
	}
	if gotCluster == 0 {
		t.Errorf("expected at least one fork in a non-noise cluster\nstdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
	}
}

func TestSpnForksList_ExplicitZeroEpsilon(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		t.Run(fmt.Sprintf("explicit=%v", explicit), func(t *testing.T) {
			isolateSpoonRun(t)
			prev := providerFactory
			t.Cleanup(func() { providerFactory = prev })
			providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
				now := time.Now()
				provider := makeClusterForks(now, now.Add(-7*24*time.Hour))
				for i, fork := range provider.forks {
					t2 := provider.t2[fork.ID]
					t2.Diffs[0].Path = fmt.Sprintf("%c/file.go", 'A'+i)
					t2.Commits = []forge.AheadCommit{{Message: "implement feature"}}
					provider.t2[fork.ID] = t2
				}
				return provider, "up/stream", nil
			}
			embedderHookForTest = &stubEmbedder{dim: 8}
			t.Cleanup(func() { embedderHookForTest = nil })
			args := []string{"list", "up/stream", "--tier", "2"}
			wantCluster := "c0"
			if explicit {
				args = append(args, "--cluster-epsilon", "0")
				wantCluster = "noise"
			}
			var stdout, stderr bytes.Buffer
			if exit := runForksWith(args, &stdout, &stderr); exit != 0 {
				t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
			}
			lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
			if len(lines) != 10 {
				t.Fatalf("got %d rows, want 10: %s", len(lines), stdout.String())
			}
			for _, line := range lines {
				var row struct {
					ClusterID string `json:"clusterId"`
				}
				if err := json.Unmarshal([]byte(line), &row); err != nil {
					t.Fatal(err)
				}
				if row.ClusterID != wantCluster {
					t.Errorf("cluster=%q, want %q; stderr=%s", row.ClusterID, wantCluster, stderr.String())
				}
			}
		})
	}
}

func TestSpnForksList_noCluster_omitsClusterFields(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()

	now := time.Now()
	parentPushed := now.Add(-7 * 24 * time.Hour)
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return makeClusterForks(now, parentPushed), "up/stream", nil
	}

	// Even though we install a stub embedder, --no-cluster should bypass it.
	embedderHookForTest = &stubEmbedder{dim: 8}
	defer func() { embedderHookForTest = nil }()

	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{
		"list", "up/stream",
		"--tier", "2",
		"--no-cluster",
	}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	for _, line := range strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n") {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		if _, ok := obj["clusterId"]; ok {
			t.Errorf("--no-cluster: clusterId should be omitted, got: %s", line)
		}
		if _, ok := obj["clusterLabel"]; ok {
			t.Errorf("--no-cluster: clusterLabel should be omitted, got: %s", line)
		}
		if _, ok := obj["networkRank"]; ok {
			t.Errorf("--no-cluster: networkRank should be omitted, got: %s", line)
		}
	}
	// No warning either.
	if strings.Contains(stderr.String(), "embedder_model_missing") {
		t.Errorf("--no-cluster: expected no embedder warning, got: %s", stderr.String())
	}
}

// TestForkToJSON_NoveltyGatedOnClusterID verifies that noveltyScore is
// emitted only when the fork was clustered (ClusterID != ""), and that a
// genuine zero novelty for a clustered fork still serializes as
// "noveltyScore": 0. Omission means "not computed".
func TestForkToJSON_NoveltyGatedOnClusterID(t *testing.T) {
	cases := []struct {
		name           string
		heat           heat.HeatResult
		wantNovelty    bool
		wantNoveltyVal float64
		wantClusterID  bool
	}{
		{
			name:           "clustered with zero novelty emits noveltyScore: 0",
			heat:           heat.HeatResult{ClusterID: "c0", NoveltyScore: 0},
			wantNovelty:    true,
			wantNoveltyVal: 0,
			wantClusterID:  true,
		},
		{
			name:           "clustered with positive novelty emits noveltyScore",
			heat:           heat.HeatResult{ClusterID: "c1", NoveltyScore: 0.42},
			wantNovelty:    true,
			wantNoveltyVal: 0.42,
			wantClusterID:  true,
		},
		{
			name:          "not clustered omits noveltyScore",
			heat:          heat.HeatResult{ClusterID: "", NoveltyScore: 0},
			wantNovelty:   false,
			wantClusterID: false,
		},
		{
			name:          "not clustered ignores stale novelty value",
			heat:          heat.HeatResult{ClusterID: "", NoveltyScore: 0.99},
			wantNovelty:   false,
			wantClusterID: false,
		},
		{
			name:           "noise cluster still emits noveltyScore (ClusterID is non-empty)",
			heat:           heat.HeatResult{ClusterID: "noise", NoveltyScore: 0.1},
			wantNovelty:    true,
			wantNoveltyVal: 0.1,
			wantClusterID:  true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := forksops.Result{
				Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
				Heat: tc.heat,
			}
			out := forkToJSON(r)
			b, err := json.Marshal(out)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			s := string(b)
			_, hasNovelty := out["noveltyScore"]
			if hasNovelty != tc.wantNovelty {
				t.Errorf("noveltyScore present = %v, want %v (json=%s)", hasNovelty, tc.wantNovelty, s)
			}
			if tc.wantNovelty {
				got, ok := out["noveltyScore"].(float64)
				if !ok {
					t.Fatalf("noveltyScore not float64: %T (json=%s)", out["noveltyScore"], s)
				}
				if got != tc.wantNoveltyVal {
					t.Errorf("noveltyScore = %v, want %v (json=%s)", got, tc.wantNoveltyVal, s)
				}
			}
			_, hasClusterID := out["clusterId"]
			if hasClusterID != tc.wantClusterID {
				t.Errorf("clusterId present = %v, want %v (json=%s)", hasClusterID, tc.wantClusterID, s)
			}
		})
	}
}

// TestForkToJSON_EmitsComponents verifies that the v2 Components slice, when
// populated by the v2 scoring path, is emitted as a "components" array.
func TestForkToJSON_EmitsComponents(t *testing.T) {
	r := forksops.Result{
		Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		Heat: heat.HeatResult{
			Components: []heat.Component{
				{Name: "novelty", Points: 2.1, Max: 5, Raw: 0.42},
				{Name: "recency", Points: 4.0, Max: 10, Raw: 30},
			},
		},
	}
	out := forkToJSON(r)
	comps, ok := out["components"].([]map[string]any)
	if !ok {
		t.Fatalf("components missing or wrong type: %T", out["components"])
	}
	if len(comps) != 2 {
		t.Fatalf("components len = %d, want 2", len(comps))
	}
	if comps[0]["name"] != "novelty" {
		t.Errorf("comps[0].name = %v, want novelty", comps[0]["name"])
	}
	if comps[0]["points"] != 2.1 {
		t.Errorf("comps[0].points = %v, want 2.1", comps[0]["points"])
	}
}

// TestForkToJSON_NoComponents verifies that an empty Components slice is
// omitted from the NDJSON output (v1 scoring path).
func TestForkToJSON_NoComponents(t *testing.T) {
	r := forksops.Result{
		Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		Heat: heat.HeatResult{},
	}
	out := forkToJSON(r)
	if _, ok := out["components"]; ok {
		t.Errorf("components should be omitted when empty, got: %+v", out["components"])
	}
}

func TestForkToJSON_EmitsVisibilityVisible(t *testing.T) {
	out := forkToJSON(forksops.Result{Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"}})
	visibility, ok := out["visibility"].(map[string]any)
	if !ok {
		t.Fatalf("visibility missing or wrong type: %T", out["visibility"])
	}
	if visibility["status"] != "visible" {
		t.Fatalf("visibility.status = %v, want visible", visibility["status"])
	}
	if _, ok := visibility["reasons"]; ok {
		t.Fatalf("visibility.reasons should be omitted for visible fork: %+v", visibility["reasons"])
	}
}

func TestForkToJSON_EmitsVisibilityDemoted(t *testing.T) {
	out := forkToJSON(forksops.Result{
		Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		Heat: heat.HeatResult{Penalties: []string{"archived", "low_recency"}},
	})
	visibility := out["visibility"].(map[string]any)
	if visibility["status"] != "demoted" {
		t.Fatalf("visibility.status = %v, want demoted", visibility["status"])
	}
	reasons, ok := visibility["reasons"].([]string)
	if !ok {
		t.Fatalf("visibility.reasons missing or wrong type: %T", visibility["reasons"])
	}
	if len(reasons) != 2 || reasons[0] != "archived" || reasons[1] != "low_recency" {
		t.Fatalf("visibility.reasons = %#v, want archived, low_recency", reasons)
	}
}

func TestForkToJSON_EmitsVisibilityHidden(t *testing.T) {
	for _, penalty := range []string{"upstreamed", "no_ahead"} {
		out := forkToJSON(forksops.Result{
			Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
			Heat: heat.HeatResult{Penalties: []string{penalty}},
		})
		visibility := out["visibility"].(map[string]any)
		if visibility["status"] != "hidden" {
			t.Fatalf("penalty %s: visibility.status = %v, want hidden", penalty, visibility["status"])
		}
	}
}

func TestForkToJSON_EmitsDegradedStages(t *testing.T) {
	out := forkToJSON(forksops.Result{
		Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		BudgetSkip: &forksops.StageSkip{
			Stage:  "compare",
			ForkID: "o/r",
			Reason: "rate reserve",
		},
		T3Skip: &forksops.StageSkip{
			Stage:  "contributors",
			ForkID: "o/r",
			Reason: "contributors o/r: stats timeout",
		},
		OwnerProfileSkip: &forksops.StageSkip{
			Stage:  "owner_profile",
			ForkID: "o/r",
			Reason: "owner cap",
		},
	})
	degraded, ok := out["degraded"].([]map[string]any)
	if !ok {
		t.Fatalf("degraded missing or wrong type: %T", out["degraded"])
	}
	if len(degraded) != 3 {
		t.Fatalf("degraded len = %d, want 3", len(degraded))
	}
	wantStages := []string{"compare", "contributors", "owner_profile"}
	wantReasons := []string{"rate reserve", "contributors o/r: stats timeout", "owner cap"}
	for i := range wantStages {
		if degraded[i]["stage"] != wantStages[i] || degraded[i]["reason"] != wantReasons[i] {
			t.Fatalf("degraded[%d] = %+v, want stage=%s reason=%s", i, degraded[i], wantStages[i], wantReasons[i])
		}
	}
}

func TestForkToJSON_EmitsNetworkRank(t *testing.T) {
	out := forkToJSON(forksops.Result{
		Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		NetworkRank: &forksops.NetworkRank{
			Position:   3,
			Total:      147,
			Percentile: 0.986,
			Band:       forksops.RankBandTop5Pct,
		},
	})
	rank, ok := out["networkRank"].(map[string]any)
	if !ok {
		t.Fatalf("networkRank missing or wrong type: %T", out["networkRank"])
	}
	if rank["position"] != 3 || rank["total"] != 147 || rank["percentile"] != 0.986 || rank["band"] != "top_5pct" {
		t.Fatalf("networkRank = %+v", rank)
	}
}

func TestForkToJSON_EmitsMomentum(t *testing.T) {
	out := forkToJSON(forksops.Result{
		Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		Momentum: forksops.MomentumInfo{
			Status:           forksops.MomentumRising,
			StarsDelta30d:    12,
			SubForksDelta30d: 3,
			ObservedDays:     30,
		},
	})
	momentum, ok := out["momentum"].(map[string]any)
	if !ok {
		t.Fatalf("momentum missing or wrong type: %T", out["momentum"])
	}
	if momentum["status"] != "rising" || momentum["starsDelta30d"] != 12 || momentum["subForksDelta30d"] != 3 || momentum["observedDays"] != 30 {
		t.Fatalf("momentum = %+v", momentum)
	}
}

func TestSpnForksList_csv_emitsHeaderAndRows(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", PushedAt: time.Now()},
			forks: []forge.T1Data{
				{ID: "o/a", Owner: "o", Name: "a", URL: "https://github.com/o/a", Stars: 5, PushedAt: time.Now()},
				{ID: "o/b", Owner: "o", Name: "b", URL: "https://github.com/o/b", Stars: 3, PushedAt: time.Now()},
			},
		}, "o/r", nil
	}
	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{"list", "o/r", "--tier", "1", "--no-cluster", "--csv"}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 1 header + 2 data rows, got %d:\n%s", len(lines), stdout.String())
	}
	// Relationship provenance is appended after the existing rank columns,
	// preserving every existing column position and blank native-row values.
	wantHeader := "id,owner,name,url,stars,pushed_at,is_archived,sub_forks,releases,heat,tier,t2_ahead,t2_behind,t2_mna,t3_contributors,t3_commit_span_days,cluster_name,cluster_score,expected_rank,p_score,p_top_k,p_first,rank_lo,rank_hi,relationship,related_upstream,common_ancestor_sha,related_upstream_branch,related_candidate_branch,related_upstream_head_sha,related_candidate_head_sha,comparison_baseline,comparison_branch,comparison_upstream_head_sha,relationship_invalidated,comparison_unavailable"
	if !strings.HasSuffix(lines[1], ",,,,,,") {
		t.Errorf("rank columns should be empty without --shortlist: %s", lines[1])
	}
	if lines[0] != wantHeader {
		t.Errorf("header mismatch:\n got: %s\nwant: %s", lines[0], wantHeader)
	}
}

func TestSpnForksList_csv_noNDJSONLeak(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", PushedAt: time.Now()},
			forks:  []forge.T1Data{{ID: "o/a", Owner: "o", Name: "a", PushedAt: time.Now()}},
		}, "o/r", nil
	}
	var stdout, stderr bytes.Buffer
	runForksWith([]string{"list", "o/r", "--tier", "1", "--no-cluster", "--csv"}, &stdout, &stderr)
	// CSV output should not contain JSON-shaped lines.
	if strings.Contains(stdout.String(), `{"id":`) || strings.Contains(stdout.String(), `"id":`) {
		t.Errorf("CSV output contains JSON object: %s", stdout.String())
	}
}

func TestSpnForksList_unknownEmbedderFlag_rejected(t *testing.T) {
	// The external-embedder flags were removed along with the external
	// services; passing one must fail fast with a structured bad_input error.
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{
		"list", "up/stream",
		"--embedder", "http://127.0.0.1:1",
	}, &stdout, &stderr)
	if exit != 2 {
		t.Fatalf("exit=%d want 2\nstderr=%s", exit, stderr.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stderr.Bytes(), &env); err != nil {
		t.Fatalf("stderr is not a JSON error envelope: %v\n%s", err, stderr.String())
	}
	e, _ := env["error"].(map[string]any)
	if e == nil || e["code"] != "bad_input" {
		t.Errorf("expected bad_input error, got: %s", stderr.String())
	}
}

func TestSpnForksList_siblingSimModeConflict(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{
		"list", "up/stream",
		"--sibling-sim-mode", "fork_intent",
		"--no-sibling-sim",
	}, &stdout, &stderr)
	if exit != 2 {
		t.Fatalf("exit=%d want 2\nstderr=%s", exit, stderr.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stderr.Bytes(), &env); err != nil {
		t.Fatalf("stderr is not a JSON error envelope: %v\n%s", err, stderr.String())
	}
	e, _ := env["error"].(map[string]any)
	if e == nil || e["code"] != "bad_input" {
		t.Errorf("expected bad_input error, got: %s", stderr.String())
	}
	if msg, _ := e["message"].(string); !strings.Contains(msg, "conflicts with --no-sibling-sim") {
		t.Errorf("unexpected message: %s", stderr.String())
	}
}

func TestSpnForksList_topicLanesRequireTopicMode(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{
		"list", "up/stream",
		"--topic-lanes", "stars,updated",
	}, &stdout, &stderr)
	if exit != 2 {
		t.Fatalf("exit=%d want 2\nstderr=%s", exit, stderr.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stderr.Bytes(), &env); err != nil {
		t.Fatalf("stderr is not a JSON error envelope: %v\n%s", err, stderr.String())
	}
	e, _ := env["error"].(map[string]any)
	if e == nil || e["code"] != "bad_input" {
		t.Errorf("expected bad_input error, got: %s", stderr.String())
	}
	if msg, _ := e["message"].(string); !strings.Contains(msg, "only apply to topic:NAME mode") {
		t.Errorf("unexpected message: %s", stderr.String())
	}
}

func TestForkToJSON_EmitsPriorScore(t *testing.T) {
	// A prior match emits both fields.
	out := forkToJSON(forksops.Result{
		Fork:         forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		PriorScore:   1,
		PriorReasons: []string{"path:internal/auth"},
	})
	if s, ok := out["priorScore"].(float64); !ok || s != 1 {
		t.Fatalf("priorScore = %v (%T), want 1", out["priorScore"], out["priorScore"])
	}
	reasons, ok := out["priorReasons"].([]string)
	if !ok || len(reasons) != 1 || reasons[0] != "path:internal/auth" {
		t.Fatalf("priorReasons = %#v, want [path:internal/auth]", out["priorReasons"])
	}

	// A deny-only match scores 0 but keeps its reason, so it still emits.
	deny := forkToJSON(forksops.Result{
		Fork:         forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		PriorReasons: []string{"owner_deny:farmer"},
	})
	if s, ok := deny["priorScore"].(float64); !ok || s != 0 {
		t.Errorf("deny-only priorScore should emit as 0, got %v", deny["priorScore"])
	}
	if _, ok := deny["priorReasons"]; !ok {
		t.Errorf("deny-only priorReasons should be emitted")
	}

	// No priors ran → both fields omitted (omission = not computed).
	bare := forkToJSON(forksops.Result{Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"}})
	if _, ok := bare["priorScore"]; ok {
		t.Errorf("priorScore should be omitted when no priors ran: %v", bare["priorScore"])
	}
	if _, ok := bare["priorReasons"]; ok {
		t.Errorf("priorReasons should be omitted when no priors ran: %v", bare["priorReasons"])
	}
}

func TestForkToJSON_EmitsProfile(t *testing.T) {
	// A hidden/upstreamed result derives profile "hidden" with its reasons.
	hidden := forkToJSON(forksops.Result{
		Fork:       forge.T1Data{ID: "o/r", Owner: "o", Name: "r"},
		Visibility: forksops.VisibilityDecision{Status: forksops.VisibilityHidden, Reasons: []string{"upstreamed"}},
	})
	if hidden["profile"] != "hidden" {
		t.Fatalf("profile = %v, want hidden", hidden["profile"])
	}
	reasons, ok := hidden["profileReasons"].([]string)
	if !ok || len(reasons) != 1 || reasons[0] != "upstreamed" {
		t.Fatalf("profileReasons = %#v, want [upstreamed]", hidden["profileReasons"])
	}

	// A plain enriched fork is "standard" with no reasons.
	plain := forkToJSON(forksops.Result{Fork: forge.T1Data{ID: "o/r", Owner: "o", Name: "r"}})
	if plain["profile"] != "standard" {
		t.Fatalf("profile = %v, want standard", plain["profile"])
	}
	if _, ok := plain["profileReasons"]; ok {
		t.Errorf("profileReasons should be omitted for the standard floor: %v", plain["profileReasons"])
	}
}

func TestSpnForksList_priorsFlag_rejectsMissingFile(t *testing.T) {
	t.Setenv("SPOON_NO_CONFIG", "1")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{
		"list", "o/r",
		"--priors", t.TempDir() + "/does-not-exist.json",
	}, &stdout, &stderr)
	if exit != 2 {
		t.Fatalf("exit=%d want 2\nstderr=%s", exit, stderr.String())
	}
	var env map[string]any
	if err := json.Unmarshal(stderr.Bytes(), &env); err != nil {
		t.Fatalf("stderr is not a JSON error envelope: %v\n%s", err, stderr.String())
	}
	e, _ := env["error"].(map[string]any)
	if e == nil || e["code"] != "bad_input" {
		t.Errorf("expected bad_input error, got: %s", stderr.String())
	}
}

func TestSpnForksList_defaultOutputHasNoPriorFields(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	defer func() { providerFactory = prev }()
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", PushedAt: time.Now()},
			forks: []forge.T1Data{
				{ID: "o/a", Owner: "o", Name: "a", PushedAt: time.Now()},
				{ID: "o/b", Owner: "o", Name: "b", PushedAt: time.Now()},
			},
		}, "o/r", nil
	}
	var stdout, stderr bytes.Buffer
	exit := runForksWith([]string{"list", "o/r", "--tier", "1", "--no-cluster"}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit=%d stderr=%s", exit, stderr.String())
	}
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 NDJSON lines, got %d:\n%s", len(lines), stdout.String())
	}
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("invalid JSON line %q: %v", line, err)
		}
		if _, ok := obj["priorScore"]; ok {
			t.Errorf("default output must not contain priorScore: %s", line)
		}
		if _, ok := obj["priorReasons"]; ok {
			t.Errorf("default output must not contain priorReasons: %s", line)
		}
		// profile is the one net-new always-on field and must be present.
		if _, ok := obj["profile"]; !ok {
			t.Errorf("every record should carry a profile: %s", line)
		}
	}
}

// splitRepoArg splits the owner/repo key used by search, eval, repo and threads
// commands. The parsing is pure and deterministic, and every malformed shape
// collapses to ("", ""), which callers reject as bad input — a partially-parsed
// key would route queries to store rows that do not exist (#87).
//
// The cases that matter are the nested ones: the repo is the LAST segment, so a
// GitLab subgroup path splits the same way forge.ParseRepoURL splits it. It did
// not always — see TestSplitRepoArgAgreesWithForgeParse for the guard.
func TestSplitRepoArg(t *testing.T) {
	cases := []struct {
		name  string
		in    string
		owner string
		repo  string
	}{
		{"standard owner and repo", "owner/repo", "owner", "repo"},
		// The repo is the last segment; the owner keeps the rest. A GitLab
		// subgroup repo is stored exactly this way, so splitting on the first
		// slash instead made --repo match nothing.
		{"gitlab nested group", "group/subgroup/repo", "group/subgroup", "repo"},
		{"deeply nested group", "a/b/c/d", "a/b/c", "d"},
		{"no slash", "noslash", "", ""},
		{"empty string", "", "", ""},
		// Every malformed shape yields the same sentinel, so callers need only
		// one check rather than one per slash position.
		{"leading slash", "/repo", "", ""},
		{"trailing slash", "owner/", "", ""},
		{"doubled interior slash", "owner//repo", "", ""},
		{"only a slash", "/", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owner, repo := splitRepoArg(tc.in)
			if owner != tc.owner || repo != tc.repo {
				t.Fatalf("splitRepoArg(%q) = (%q, %q), want (%q, %q)", tc.in, owner, repo, tc.owner, tc.repo)
			}
		})
	}
}

func TestSplitRepoArgDoesNotAllocate(t *testing.T) {
	allocs := testing.AllocsPerRun(100, func() {
		owner, repo := splitRepoArg("group/subgroup/repo")
		if owner != "group/subgroup" || repo != "repo" {
			t.Fatalf("splitRepoArg returned (%q, %q)", owner, repo)
		}
	})
	if allocs != 0 {
		t.Fatalf("splitRepoArg allocated %v times per call", allocs)
	}
}

// TestSplitRepoArgAgreesWithForgeParse pins the invariant the bug violated:
// splitRepoArg and forge.ParseRepoURL must derive the same owner and repo, because
// one of them resolves the CLI argument while the other wrote the owner/name that
// is stored and queried. When they disagreed, a nested GitLab path produced a
// filter that matched zero rows and reported an empty result rather than an error.
func TestSplitRepoArgAgreesWithForgeParse(t *testing.T) {
	for _, in := range []string{
		"owner/repo",
		"group/subgroup/repo",
		"a/b/c/d",
		"ggml-org/llama.cpp", // a dot in the repo name must stay shorthand, not a host
	} {
		t.Run(in, func(t *testing.T) {
			gotOwner, gotRepo := splitRepoArg(in)
			_, _, wantOwner, wantRepo, err := forge.ParseRepoURL(in, "gitlab.com", forge.ProviderGitLab)
			if err != nil {
				t.Fatalf("forge.ParseRepoURL(%q): %v", in, err)
			}
			if gotOwner != wantOwner || gotRepo != wantRepo {
				t.Fatalf("splitRepoArg(%q) = (%q, %q), but forge.ParseRepoURL yields (%q, %q)",
					in, gotOwner, gotRepo, wantOwner, wantRepo)
			}
		})
	}
}

func TestShouldEmitForkUnderTouching(t *testing.T) {
	opts := forksops.Options{Touching: []string{"a.go"}}
	if shouldEmitFork(opts, forksops.Result{Touching: &forksops.TouchMatch{Status: forksops.TouchUnmatched}}) {
		t.Fatal("unmatched must be suppressed")
	}
	if !shouldEmitFork(opts, forksops.Result{Touching: &forksops.TouchMatch{Status: forksops.TouchUnmatched, Partial: true}}) {
		t.Fatal("partial unmatched must be emitted")
	}
	// I1: an unmatched verdict from a last-touch skip (Reason ==
	// "last_touch") must also reach stdout -- it never scanned Diffs, so
	// the "unmatched" answer rests on the tree-commit-info proof, same as
	// a partial verdict resting on the 300-file compare cap.
	if !shouldEmitFork(opts, forksops.Result{Touching: &forksops.TouchMatch{Status: forksops.TouchUnmatched, Reason: "last_touch"}}) {
		t.Fatal("last-touch-skipped unmatched must be emitted")
	}
	if !shouldEmitFork(forksops.Options{}, forksops.Result{}) {
		t.Fatal("no touching option: everything emits")
	}
}

// touchingWantsTreeCommitInfo gates the tree-commit-info client: on only for
// literal --touching patterns, off for no patterns, a wildcard, or an
// explicit --no-tree-commit-info (task 8).
func TestTouchingWantsTreeCommitInfo(t *testing.T) {
	cases := []struct {
		name     string
		touching []string
		noFlag   bool
		want     bool
	}{
		{"no touching", nil, false, false},
		{"single literal", []string{"a/b.go"}, false, true},
		{"multiple literal", []string{"a/b.go", "c.go"}, false, true},
		{"one wildcard among literals", []string{"a/b.go", "**/*.go"}, false, false},
		{"wildcard only", []string{"**/*.go"}, false, false},
		{"literal but disabled by flag", []string{"a/b.go"}, true, false},
		{"no touching and disabled by flag", nil, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := touchingWantsTreeCommitInfo(tc.touching, tc.noFlag); got != tc.want {
				t.Errorf("touchingWantsTreeCommitInfo(%v, %v) = %v, want %v", tc.touching, tc.noFlag, got, tc.want)
			}
		})
	}
}

// t2.source rides only when T2Data.CompareSource is non-empty,
// t2.files_unfetched only when Result.T2FilesUnfetched is true, and
// t2.files_truncated_reason only when T2Data.FilesTruncatedReason is
// non-empty (final-review M7) — all omit-when-not-computed, matching the
// rest of the t2 block (task 8).
func TestForkToJSON_T2SourceAndFilesUnfetched(t *testing.T) {
	r := forksops.Result{
		Fork: forge.T1Data{ID: "o/a"},
		T2: &forge.T2Data{
			Performed: true, CompareSource: "graphql_batch",
			FilesTruncatedReason: "diff fallback unavailable (compare not renderable as a diff, or exceeded the size cap)",
		},
		T2FilesUnfetched: true,
	}
	out := forkToJSON(r)
	t2, ok := out["t2"].(map[string]any)
	if !ok {
		t.Fatalf("t2 missing or wrong type: %#v", out["t2"])
	}
	if t2["source"] != "graphql_batch" {
		t.Errorf("t2.source = %v, want graphql_batch", t2["source"])
	}
	if t2["files_unfetched"] != true {
		t.Errorf("t2.files_unfetched = %v, want true", t2["files_unfetched"])
	}
	if t2["files_truncated_reason"] != r.T2.FilesTruncatedReason {
		t.Errorf("t2.files_truncated_reason = %v, want %q", t2["files_truncated_reason"], r.T2.FilesTruncatedReason)
	}
}

func TestForkToJSON_T2SourceAndFilesUnfetchedOmittedWhenNotComputed(t *testing.T) {
	r := forksops.Result{
		Fork: forge.T1Data{ID: "o/a"},
		T2:   &forge.T2Data{Performed: true},
	}
	out := forkToJSON(r)
	t2, ok := out["t2"].(map[string]any)
	if !ok {
		t.Fatalf("t2 missing or wrong type: %#v", out["t2"])
	}
	if _, present := t2["source"]; present {
		t.Errorf("t2.source should be omitted when CompareSource is empty, got %v", t2["source"])
	}
	if _, present := t2["files_unfetched"]; present {
		t.Errorf("t2.files_unfetched should be omitted when false, got %v", t2["files_unfetched"])
	}
	if _, present := t2["files_truncated_reason"]; present {
		t.Errorf("t2.files_truncated_reason should be omitted when empty, got %v", t2["files_truncated_reason"])
	}
}

// touchingToJSON already emits reason unconditionally on any non-empty
// Reason (not just TouchUnknown); this pins the last-touch skip's verdict
// specifically so a regression is caught (task 8).
func TestTouchingToJSON_EmitsReasonForLastTouch(t *testing.T) {
	out := touchingToJSON(forksops.TouchMatch{Status: forksops.TouchUnmatched, Reason: "last_touch"})
	if out["reason"] != "last_touch" {
		t.Errorf("reason = %v, want last_touch", out["reason"])
	}
	if out["status"] != string(forksops.TouchUnmatched) {
		t.Errorf("status = %v, want %v", out["status"], forksops.TouchUnmatched)
	}
}

func TestEmitTouchReport_IncludesLastTouchCounters(t *testing.T) {
	var stderr bytes.Buffer
	emitTouchReport(&stderr, &forksops.TouchSummary{
		Matched: 1, LastTouchGated: 2, LastTouchLookedUp: 3, LastTouchSkipped: 4,
		LastTouchMismatch: 5, LastTouchUnavailable: 6,
	})
	var line map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(stderr.Bytes()), &line); err != nil {
		t.Fatalf("invalid NDJSON: %v (%s)", err, stderr.String())
	}
	touching, ok := line["touching"].(map[string]any)
	if !ok {
		t.Fatalf("touching envelope missing or wrong type: %#v", line)
	}
	lastTouch, ok := touching["last_touch"].(map[string]any)
	if !ok {
		t.Fatalf("touching.last_touch missing or wrong type: %#v", touching)
	}
	want := map[string]float64{"gated": 2, "looked_up": 3, "skipped": 4, "mismatch": 5, "unavailable": 6}
	for k, v := range want {
		if lastTouch[k] != v {
			t.Errorf("touching.last_touch.%s = %v, want %v", k, lastTouch[k], v)
		}
	}
}

// emitCompareSummary mirrors emitTouchReport: nil emits nothing, a non-nil
// report emits the compare_summary envelope, and batch_error rides only
// when set (task 8).
func TestEmitCompareSummary(t *testing.T) {
	t.Run("nil emits nothing", func(t *testing.T) {
		var stderr bytes.Buffer
		emitCompareSummary(&stderr, nil)
		if stderr.Len() != 0 {
			t.Fatalf("expected no output for a nil report, got %q", stderr.String())
		}
	})
	t.Run("populated report", func(t *testing.T) {
		var stderr bytes.Buffer
		emitCompareSummary(&stderr, &forksops.CompareSummary{
			Cached: 1, Batch: 2, REST: 3, DiffFallback: 4, LastTouchSkipped: 5,
			BatchQueries: 6, BatchCost: 7,
		})
		var line map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(stderr.Bytes()), &line); err != nil {
			t.Fatalf("invalid NDJSON: %v (%s)", err, stderr.String())
		}
		cs, ok := line["compare_summary"].(map[string]any)
		if !ok {
			t.Fatalf("compare_summary missing or wrong type: %#v", line)
		}
		want := map[string]float64{
			"cached": 1, "graphql_batch": 2, "rest": 3, "diff_fallback": 4,
			"last_touch_skipped": 5, "batch_queries": 6, "batch_cost": 7,
		}
		for k, v := range want {
			if cs[k] != v {
				t.Errorf("compare_summary.%s = %v, want %v", k, cs[k], v)
			}
		}
		if _, present := cs["batch_error"]; present {
			t.Errorf("batch_error should be omitted when empty, got %v", cs["batch_error"])
		}
	})
	t.Run("batch_error rides when non-empty", func(t *testing.T) {
		var stderr bytes.Buffer
		emitCompareSummary(&stderr, &forksops.CompareSummary{BatchError: "boom"})
		var line map[string]any
		if err := json.Unmarshal(bytes.TrimSpace(stderr.Bytes()), &line); err != nil {
			t.Fatalf("invalid NDJSON: %v (%s)", err, stderr.String())
		}
		cs := line["compare_summary"].(map[string]any)
		if cs["batch_error"] != "boom" {
			t.Errorf("batch_error = %v, want boom", cs["batch_error"])
		}
	})
}

// enableTreeCommitInfoIfRequested is the single source of truth
// cmd/spn/forks.go negates into opts.NoLastTouch: it must report false
// (never touching the provider) both when the caller didn't ask for it and
// when the provider isn't GitHub, even if the caller did ask (task 8 fix
// round 1).
func TestEnableTreeCommitInfoIfRequested(t *testing.T) {
	if got := enableTreeCommitInfoIfRequested(&fakeForge{}, false); got {
		t.Error("enabled=false must return false")
	}
	if got := enableTreeCommitInfoIfRequested(&fakeForge{}, true); got {
		t.Error("a non-GitHub provider must return false even when enabled=true")
	}
}

// --no-tree-commit-info must reach forksops.Options as NoLastTouch == true
// once dispatch creates the provider. Without this wiring, the last-touch
// gate still engaged and spent an upstream lookup even though the CLI never
// enabled a last-touch source on the provider, misreporting every fork as
// "unavailable" (task 8 fix round 1).
func TestForksListNoTreeCommitInfoSetsNoLastTouch(t *testing.T) {
	blockEmbedderCache(t)
	stubTwoForkProvider(t)

	var got []bool
	noLastTouchHookForTest = func(v bool) { got = append(got, v) }
	defer func() { noLastTouchHookForTest = nil }()

	var stdout, stderr bytes.Buffer
	runForksWith([]string{"list", "o/r", "--no-cluster", "--touching", "a.go", "--no-tree-commit-info"}, &stdout, &stderr)

	if len(got) != 1 {
		t.Fatalf("noLastTouchHookForTest fired %d times, want 1 (stderr:\n%s)", len(got), stderr.String())
	}
	if !got[0] {
		t.Errorf("opts.NoLastTouch = %v, want true with --no-tree-commit-info", got[0])
	}
}
