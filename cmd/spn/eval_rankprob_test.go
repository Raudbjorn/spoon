package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func TestForksEval_RankProbability(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	t.Cleanup(func() { providerFactory = prev })
	const cap = forksops.RankPoolCap
	now := time.Now()
	providerFactory = func(_ context.Context, _, _, _ string) (forge.Forge, string, *agentio.Error) {
		f := &fakeForge{parent: forge.ParentData{DefaultBranch: "main", PushedAt: now.Add(-time.Hour)}}
		for i := cap; i >= 0; i-- {
			name := fmt.Sprintf("f%03d", i)
			f.forks = append(f.forks, forge.T1Data{ID: "o/" + name, Owner: "o", Name: name, PushedAt: now, DefaultBranch: "main"})
		}
		return f, "o/r", nil
	}

	// The only judged fork loses the tie at the cutoff. It must still
	// contribute to the original report, even with --rank-prob.
	path := filepath.Join(t.TempDir(), "judgments.json")
	judgments := fmt.Sprintf(`{"forks":[{"id":"o/f%03d","novelty":"novel"}]}`, cap)
	if err := os.WriteFile(path, []byte(judgments), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(target any, flags ...string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"o/r", "--judgments", path, "--no-cluster"}, flags...)
		if exit := runEvalWith(args, &stdout, &stderr); exit != 0 {
			t.Fatalf("eval exit=%d stderr=%s", exit, stderr.String())
		}
		if err := json.Unmarshal(stdout.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
	var bare map[string]any
	run(&bare)
	if bare["upstream"] != "o/r" || bare["noveltyRecall"] != 1.0 || bare["rankProbability"] != nil {
		t.Fatalf("unexpected default report: %+v", bare)
	}
	var payload struct {
		Report          map[string]any `json:"report"`
		RankCandidates  int            `json:"rankCandidates"`
		RankPoolCap     int            `json:"rankPoolCap"`
		RankTopK        int            `json:"rankTopK"`
		RankProbability []struct {
			ID       string    `json:"id"`
			MeanRank float64   `json:"mean_rank"`
			TopKProb float64   `json:"top_k_prob"`
			SUCRA    float64   `json:"sucra"`
			RankDist []float64 `json:"rank_dist"`
		} `json:"rankProbability"`
	}
	run(&payload, "--rank-prob")
	if !reflect.DeepEqual(bare, payload.Report) {
		t.Fatalf("report changed with --rank-prob: %+v vs %+v", bare, payload.Report)
	}
	if payload.RankCandidates != cap+1 || payload.RankPoolCap != cap || payload.RankTopK != 10 || len(payload.RankProbability) != cap {
		t.Fatalf("unexpected candidates=%d cap=%d k=%d rows=%d", payload.RankCandidates, payload.RankPoolCap, payload.RankTopK, len(payload.RankProbability))
	}
	for i, r := range payload.RankProbability {
		if r.ID != fmt.Sprintf("o/f%03d", i) || len(r.RankDist) != cap || r.MeanRank != (cap+1)/2.0 || r.SUCRA != 0.5 || math.Abs(r.TopKProb-10.0/cap) > 1e-12 {
			t.Fatalf("incorrect tie at position %d: %+v", i, r)
		}
	}
}
