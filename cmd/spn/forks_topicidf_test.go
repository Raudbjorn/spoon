package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/forge"
)

// Fork commands must never read a developer's local corpus during tests.
// Individual override tests opt in with t.Setenv against a temporary file.
func TestMain(m *testing.M) {
	if err := os.Unsetenv("SPOON_TOPIC_IDF"); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestTopicIDFForksList(t *testing.T) {
	isolateSpoonRun(t)
	previous := providerFactory
	t.Cleanup(func() { providerFactory = previous })
	calls := 0
	now := time.Now().UTC()
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		calls++
		return &fakeForge{
			parent: forge.ParentData{DefaultBranch: "main", Topics: []string{"upstream-fixture"}, PushedAt: now.Add(-time.Hour)},
			forks:  []forge.T1Data{{ID: "fork/r", Owner: "fork", Name: "r", DefaultBranch: "main", Topics: []string{"fork-fixture"}, PushedAt: now, Stars: 20}},
			t2:     map[string]forge.T2Data{"fork/r": {Performed: true, AheadCount: 10, MNA: 100}},
		}, "up/r", nil
	}
	path := filepath.Join(t.TempDir(), "topic.json")
	if err := os.WriteFile(path, []byte(`{"fork-fixture":4}`), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"list", "up/r", "--tier", "2", "--no-cluster", "--no-embed", "--no-voyage"}
	run := func(env string, extra ...string) float64 {
		t.Helper()
		t.Setenv("SPOON_TOPIC_IDF", env)
		var out, diag bytes.Buffer
		if code := runForksWith(append(args, extra...), &out, &diag); code != 0 {
			t.Fatalf("exit %d: %s", code, diag.String())
		}
		var row struct {
			Heat float64 `json:"heat"`
		}
		if err := json.Unmarshal(out.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		return row.Heat
	}
	baseline := run("")
	if got := run(path); baseline-got < 4.99 || baseline-got > 5.01 {
		t.Fatalf("expected five-point topic penalty from environment, got %.3f -> %.3f", baseline, got)
	}
	if got := run(path+".missing", "--topic-idf", path); baseline-got < 4.99 || baseline-got > 5.01 {
		t.Fatalf("flag did not override environment: %.3f -> %.3f", baseline, got)
	}
	if got := run(""); got < baseline-.01 || got > baseline+.01 {
		t.Fatalf("override leaked across runs: %.3f -> %.3f", baseline, got)
	}
	before := calls
	for _, extra := range [][]string{nil, {"--topic-idf"}, {"--topic-idf", ""}, {"--topic-idf", path + ".missing"}} {
		t.Setenv("SPOON_TOPIC_IDF", path+".missing")
		var out, diag bytes.Buffer
		source := "--topic-idf"
		if extra == nil {
			source = "SPOON_TOPIC_IDF"
		}
		var envelope struct{ Error agentio.Error }
		code := runForksWith(append(args, extra...), &out, &diag)
		if code != 2 || out.Len() != 0 || json.Unmarshal(diag.Bytes(), &envelope) != nil || envelope.Error.Code != agentio.CodeBadInput || !strings.Contains(envelope.Error.Message, source) || calls != before {
			t.Fatalf("expected %s failure before acquisition, got %d %s", source, code, diag.String())
		}
	}
}
