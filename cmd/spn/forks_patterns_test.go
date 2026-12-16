package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/forge"
)

func TestForkPatternsOptIn(t *testing.T) {
	isolateSpoonRun(t)
	prev := providerFactory
	t.Cleanup(func() { providerFactory = prev })
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", PushedAt: time.Now().Add(-time.Hour)},
			forks:  []forge.T1Data{{ID: "fork/r", Owner: "fork", Name: "r", PushedAt: time.Now()}},
			t2: map[string]forge.T2Data{"fork/r": {
				Performed: true, AheadCount: 1,
				Commits: []forge.AheadCommit{{SHA: "abc", Message: "add retry with backoff and rate limit"}},
				Diffs:   []forge.FileDiff{{Path: "internal/client/net.go", Additions: 2}},
			}},
		}, "o/r", nil
	}
	run := func(flags ...string) []byte {
		t.Helper()
		var out, errOut bytes.Buffer
		args := []string{"list", "o/r", "--tier", "2", "--no-cluster", "--no-embed", "--refresh"}
		if code := runForksWith(append(args, flags...), &out, &errOut); code != 0 || out.Len() == 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		return out.Bytes()
	}
	if bytes.Contains(run(), []byte("patternProfile")) {
		t.Fatal("default NDJSON gained patterns")
	}
	var doc struct {
		Profile        string
		PatternProfile struct {
			ForcePairMethod string
			ForcePairs      []struct{ Name string }
		}
	}
	raw := run("--patterns")
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	p := doc.PatternProfile
	if doc.Profile == "" || p.ForcePairMethod != "keyword" || len(p.ForcePairs) != 1 || p.ForcePairs[0].Name != "throughput-vs-stability" {
		t.Fatalf("unexpected record %s", raw)
	}
	readCSV := func(flags ...string) [][]string {
		t.Helper()
		rows, err := csv.NewReader(bytes.NewReader(run(flags...))).ReadAll()
		if err != nil || len(rows) != 2 {
			t.Fatalf("CSV rows = %v, err = %v", rows, err)
		}
		return rows
	}
	base := readCSV("--csv")
	rows := readCSV("--csv", "--patterns")
	wantHeader := []string{"pattern_force_pair", "pattern_scale", "pattern_aliveness"}
	if slices.Contains(base[0], wantHeader[0]) || !slices.Equal(rows[0], append(base[0], wantHeader...)) ||
		!slices.Equal(rows[1][len(base[0]):], []string{"throughput-vs-stability", "local", "insufficient-evidence"}) {
		t.Fatalf("unexpected CSV %v", rows)
	}
}
