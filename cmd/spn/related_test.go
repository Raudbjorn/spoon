package main

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	"github.com/svnbjrn/spoon/internal/store"
)

type relatedFakeForge struct {
	fakeForge
	configured []string
}

func (f *relatedFakeForge) ConfigureRelatedRepos(repos []string) error {
	f.configured = repos
	return nil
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
