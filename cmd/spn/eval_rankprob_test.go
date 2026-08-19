package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/config"
	"github.com/svnbjrn/spoon/internal/forge"
)

// evalWithRankProb runs `forks eval` against the shared makeClusterForks stub
// and returns raw stdout. clusterForks is streamed with real heat scoring, so
// the rank-probability bootstrap has genuine component breakdowns to resample.
func evalWithRankProb(t *testing.T, extraArgs ...string) string {
	t.Helper()
	isolateSpoonRun(t)
	t.Setenv("SPOON_NO_EMBED", "1")
	t.Setenv("SPOON_NO_VOYAGE", "1")

	prev := providerFactory
	t.Cleanup(func() { providerFactory = prev })
	now := time.Now()
	parentPushed := now.Add(-7 * 24 * time.Hour)
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		return makeClusterForks(now, parentPushed), "up/stream", nil
	}

	judgments := filepath.Join(t.TempDir(), "judgments.json")
	if err := os.WriteFile(judgments, []byte(`{"forks":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	effective := config.ResolveEffectiveConfig(&config.Config{}, nil, map[string]string{})
	args := append([]string{"up/stream", "--judgments", judgments, "--no-cluster"}, extraArgs...)
	var stdout, stderr bytes.Buffer
	if exit := runEvalWithEffective(args, &stdout, &stderr, effective, map[string]string{}); exit != 0 {
		t.Fatalf("eval exit=%d stderr=%s", exit, stderr.String())
	}
	return stdout.String()
}

func TestForksEval_RankProbEmitsBootstrapSection(t *testing.T) {
	out := evalWithRankProb(t, "--rank-prob")

	var payload struct {
		Report          json.RawMessage `json:"report"`
		RankProbability []struct {
			ID       string    `json:"id"`
			Score    float64   `json:"score"`
			MeanRank float64   `json:"mean_rank"`
			TopKProb float64   `json:"top_k_prob"`
			SUCRA    float64   `json:"sucra"`
			RankDist []float64 `json:"rank_dist"`
		} `json:"rankProbability"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		t.Fatalf("parse combined payload: %v\n%s", err, out)
	}
	if len(payload.Report) == 0 {
		t.Error("report section missing from --rank-prob output")
	}
	if len(payload.RankProbability) == 0 {
		t.Fatalf("rankProbability section empty:\n%s", out)
	}
	n := len(payload.RankProbability)
	for _, r := range payload.RankProbability {
		if r.ID == "" {
			t.Error("rank-probability entry missing fork id")
		}
		if r.SUCRA < 0 || r.SUCRA > 1 {
			t.Errorf("fork %s SUCRA=%v out of [0,1]", r.ID, r.SUCRA)
		}
		if r.TopKProb < 0 || r.TopKProb > 1 {
			t.Errorf("fork %s TopKProb=%v out of [0,1]", r.ID, r.TopKProb)
		}
		if len(r.RankDist) != n {
			t.Errorf("fork %s RankDist len=%d, want %d (one slot per fork)", r.ID, len(r.RankDist), n)
		}
		if r.MeanRank < 1 || r.MeanRank > float64(n) {
			t.Errorf("fork %s MeanRank=%v out of [1,%d]", r.ID, r.MeanRank, n)
		}
	}
}

func TestForksEval_RankProbDeterministicAtCommandLevel(t *testing.T) {
	// The bootstrap ranking is what this feature guarantees is reproducible.
	// The passthrough `score` field is the heat score, which jitters in its
	// low-order bits run to run (wall-clock recency inside the scorer); that is
	// the pipeline's concern, not the bootstrap's, so compare the ranking
	// fields (id order, SUCRA, rank distribution) with score elided.
	type rankRow struct {
		ID       string    `json:"id"`
		MeanRank float64   `json:"mean_rank"`
		TopKProb float64   `json:"top_k_prob"`
		SUCRA    float64   `json:"sucra"`
		RankDist []float64 `json:"rank_dist"`
	}
	ranking := func() []rankRow {
		var p struct {
			RankProbability []rankRow `json:"rankProbability"`
		}
		if err := json.Unmarshal([]byte(evalWithRankProb(t, "--rank-prob")), &p); err != nil {
			t.Fatalf("parse: %v", err)
		}
		return p.RankProbability
	}
	if a, b := ranking(), ranking(); !reflect.DeepEqual(a, b) {
		t.Errorf("rank-probability ranking must be reproducible:\n%+v\n---\n%+v", a, b)
	}
}

func TestForksEval_DefaultOutputHasNoRankProbability(t *testing.T) {
	out := evalWithRankProb(t) // no --rank-prob
	if strings.Contains(out, "rankProbability") {
		t.Errorf("default eval output must not carry the rank-probability section:\n%s", out)
	}
}
