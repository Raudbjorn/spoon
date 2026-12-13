// cmd/spn/forks_export_test.go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/export"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	"github.com/svnbjrn/spoon/internal/heat"
)

// cannedExportStream returns an exportStream backed by a pre-filled, closed
// channel so doForksExport can be exercised without any network/provider.
func cannedExportStream(results []forksops.Result) *exportStream {
	ch := make(chan forksops.Result, len(results))
	for _, r := range results {
		ch <- r
	}
	close(ch)
	return &exportStream{
		parent: forge.ParentData{
			FullName:      "o/parent",
			URL:           "https://github.com/o/parent",
			Stars:         42,
			DefaultBranch: "main",
		},
		provider: forge.ProviderGitHub,
		host:     "github.com",
		results:  ch,
		cleanup:  func() {},
	}
}

func threeForkResults() []forksops.Result {
	return []forksops.Result{
		{
			Fork: forge.T1Data{ID: "a/x", Owner: "a", Name: "x", Stars: 5, DefaultBranch: "main"},
			Heat: heat.HeatResult{Score: 80, Tier: 3, NoveltyScore: 0.5, ClusterID: "c0", ClusterLabel: "feature", ClusterMemberCount: 3},
			T2:   &forge.T2Data{AheadCount: 12, BehindCount: 1, Diffs: []forge.FileDiff{{Path: "a.go", Additions: 200, Deletions: 5}}},
		},
		{
			Fork: forge.T1Data{ID: "b/y", Owner: "b", Name: "y", Stars: 3, DefaultBranch: "dev"},
			Heat: heat.HeatResult{Score: 60, Tier: 2}, // unclustered: NoveltyScore 0
		},
		{
			Fork: forge.T1Data{ID: "c/z", Owner: "c", Name: "z", Stars: 1, DefaultBranch: "main"},
			Heat: heat.HeatResult{Score: 40, Tier: 1, NoveltyScore: 1.0, ClusterID: "noise"},
		},
	}
}

// withCannedStream installs a canned newExportStream for the duration of the
// test, restoring the original afterward.
func withCannedStream(t *testing.T, results []forksops.Result) {
	t.Helper()
	prev := newExportStream
	t.Cleanup(func() { newExportStream = prev })
	newExportStream = func(_ context.Context, _ []string, _ io.Writer) (*exportStream, *agentio.Error) {
		return cannedExportStream(results), nil
	}
}

func TestDoForksExport_JSON(t *testing.T) {
	withCannedStream(t, threeForkResults())

	var stdout, stderr bytes.Buffer
	exit := doForksExport([]string{"--format", "json", "o/parent"}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit %d; stderr=%s", exit, stderr.String())
	}

	var doc export.ExportData
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal ExportData: %v\noutput: %s", err, stdout.String())
	}
	if doc.Parent.FullName != "o/parent" {
		t.Errorf("parent.full_name = %q, want o/parent", doc.Parent.FullName)
	}
	if len(doc.Forks) != 3 {
		t.Fatalf("forks = %d, want 3", len(doc.Forks))
	}
	if doc.TotalCount != 3 {
		t.Errorf("total_count = %d, want 3", doc.TotalCount)
	}
	// One result carries T2 (enriched); two do not.
	if doc.EnrichedCount != 1 {
		t.Errorf("enriched_count = %d, want 1", doc.EnrichedCount)
	}

	// novelty_score MUST be present (non-null) for every fork — the
	// omitempty-removal contract on the export path end to end.
	var raw struct {
		Forks []map[string]json.RawMessage `json:"forks"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for i, fk := range raw.Forks {
		if _, ok := fk["novelty_score"]; !ok {
			t.Errorf("fork %d missing novelty_score key", i)
		}
	}

	// CompareURL must be built from the provider context, not empty.
	if doc.Forks[0].CompareURL == "" {
		t.Errorf("fork[0] compare_url empty")
	}
	if !strings.Contains(doc.Forks[0].CompareURL, "github.com/o/parent/compare/main...a:main") {
		t.Errorf("fork[0] compare_url unexpected: %q", doc.Forks[0].CompareURL)
	}
}

func TestDoForksExport_NDJSON(t *testing.T) {
	withCannedStream(t, threeForkResults())

	var stdout, stderr bytes.Buffer
	exit := doForksExport([]string{"--format", "ndjson", "o/parent"}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit %d; stderr=%s", exit, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("ndjson lines = %d, want 3\noutput: %s", len(lines), stdout.String())
	}
	for i, ln := range lines {
		var ef export.ExportFork
		if err := json.Unmarshal([]byte(ln), &ef); err != nil {
			t.Fatalf("line %d not a valid ExportFork: %v\nline: %s", i, err, ln)
		}
		if ef.FullName == "" {
			t.Errorf("line %d: empty full_name", i)
		}
		if !strings.Contains(ln, `"novelty_score"`) {
			t.Errorf("line %d missing novelty_score key: %s", i, ln)
		}
	}
}

func TestDoForksExport_OutFile(t *testing.T) {
	withCannedStream(t, threeForkResults())

	out := filepath.Join(t.TempDir(), "export.json")
	var stdout, stderr bytes.Buffer
	exit := doForksExport([]string{"--format", "json", "--out", out, "o/parent"}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit %d; stderr=%s", exit, stderr.String())
	}

	// With --out, stdout must be empty (output went to the file).
	if stdout.Len() != 0 {
		t.Errorf("stdout should be empty with --out, got: %s", stdout.String())
	}

	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read out file: %v", err)
	}
	var doc export.ExportData
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("out file not valid ExportData: %v", err)
	}
	if len(doc.Forks) != 3 {
		t.Errorf("out file forks = %d, want 3", len(doc.Forks))
	}
	if doc.Parent.FullName != "o/parent" {
		t.Errorf("out file parent.full_name = %q, want o/parent", doc.Parent.FullName)
	}
}

func TestDoForksExport_BadFormat(t *testing.T) {
	withCannedStream(t, threeForkResults())
	var stdout, stderr bytes.Buffer
	exit := doForksExport([]string{"--format", "yaml", "o/parent"}, &stdout, &stderr)
	if exit == 0 {
		t.Fatalf("expected non-zero exit for bad --format")
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout should be empty on error, got: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "format") {
		t.Errorf("stderr should mention format error, got: %s", stderr.String())
	}
}

func TestDoForksExport_DefaultFormatJSON(t *testing.T) {
	withCannedStream(t, threeForkResults())
	var stdout, stderr bytes.Buffer
	// No --format flag → defaults to json (single envelope).
	exit := doForksExport([]string{"o/parent"}, &stdout, &stderr)
	if exit != 0 {
		t.Fatalf("exit %d; stderr=%s", exit, stderr.String())
	}
	var doc export.ExportData
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("default format should be json envelope: %v", err)
	}
	if len(doc.Forks) != 3 {
		t.Errorf("forks = %d, want 3", len(doc.Forks))
	}
}
