package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
	"github.com/svnbjrn/spoon/internal/tui"
)

type exportForge struct {
	*fakeForge
	calls      int
	listingErr bool
	err        error
}

func (f *exportForge) Parent(context.Context, string, string) (forge.ParentData, error) {
	f.calls++
	return f.parent, f.err
}

func (f *exportForge) ListForks(ctx context.Context, owner, repo string) (<-chan forge.ForkMsg, error) {
	if !f.listingErr {
		return f.fakeForge.ListForks(ctx, owner, repo)
	}
	ch := make(chan forge.ForkMsg, 1)
	ch <- forge.ForkMsg{Err: errors.New("incomplete listing")}
	close(ch)
	return ch, nil
}

func TestForksExport(t *testing.T) {
	isolateSpoonRun(t)
	t.Setenv("TURSO_DATABASE_URL", "")
	t.Setenv("TURSO_AUTH_TOKEN", "")
	f := &exportForge{fakeForge: &fakeForge{
		parent: forge.ParentData{FullName: "team/project", DefaultBranch: "main", SourceFullPath: "root/project", SourceDefaultBranch: "next", PushedAt: time.Now()},
		forks:  []forge.T1Data{{ID: "alice/project", Owner: "alice", Name: "project", DefaultBranch: "fix/one#2", PushedAt: time.Now()}},
	}}
	prev := providerFactory
	t.Cleanup(func() { providerFactory = prev })
	providerFactory = func(context.Context, string, string, string) (forge.Forge, string, *agentio.Error) {
		return f, "team/project", nil
	}
	var stdout, stderr bytes.Buffer
	run := func(flags ...string) int {
		stdout.Reset()
		stderr.Reset()
		args := []string{"export", "team/project", "--no-embed", "--no-voyage", "--no-cluster", "--tier", "1"}
		return runForksWith(append(args, flags...), &stdout, &stderr)
	}
	if run() != 0 {
		t.Fatalf("export: %s", stderr.String())
	}
	var doc tui.ExportData
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || doc.Parent.FullName != f.parent.FullName || !doc.Degraded || doc.EnrichedCount != 0 || doc.TotalCount != 1 || len(doc.Forks) != 1 {
		t.Fatalf("parent calls %d, unexpected export %s", f.calls, stdout.String())
	}
	if got := doc.Forks[0].CompareURL; got != "https://github.com/root/project/compare/next...alice:fix%2Fone%232" {
		t.Errorf("compare URL %q", got)
	}
	if run("--format", "ndjson", "-o", "-") != 0 {
		t.Fatal(stderr.String())
	}
	var row tui.ExportFork
	if err := json.Unmarshal(stdout.Bytes(), &row); err != nil || row.FullName != "alice/project" || row.CompareURL != doc.Forks[0].CompareURL || strings.Count(stdout.String(), "\n") != 1 {
		t.Fatalf("ndjson %q, %v", stdout.String(), err)
	}
	path := filepath.Join(t.TempDir(), "export.json")
	if run("--out", path) != 0 || stdout.Len() != 0 {
		t.Fatalf("file export: %q %s", stdout.String(), stderr.String())
	}
	if pool, err := loadExportPool(path); err != nil || len(pool) != 1 || pool[0].Fork.ID != row.FullName {
		t.Fatalf("offline eval read %v: %v", pool, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f.err = errors.New("fixture failure")
	if run("-o", path) == 0 {
		t.Fatal("parent failure should abort the export")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("lost previous export: %v", err)
	}
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Fatalf("left staging file: %v %v", files, err)
	}
	f.err = nil
	f.listingErr = true
	for _, format := range []string{"json", "ndjson"} {
		if run("--format", format, "-o", path) == 0 || !strings.Contains(stderr.String(), "upstream_error") {
			t.Errorf("%s accepted a failed listing: %s", format, stderr.String())
		}
		if data, err := os.ReadFile(path); err != nil || !bytes.Equal(before, data) {
			t.Fatalf("%s lost earlier file: %v", format, err)
		}
	}
	f.listingErr = false
	f.t2 = map[string]forge.T2Data{"alice/project": {Performed: true, IsBranchWork: true, ActiveBranch: "work/side", AheadCount: 1}}
	if run("--tier", "2", "--refresh", "--format", "ndjson") != 0 || !strings.Contains(stdout.String(), ":work%2Fside") {
		t.Fatalf("branch link: %s %s", stdout.String(), stderr.String())
	}
	f.t2["alice/project"] = forge.T2Data{Performed: true, AheadCount: 1, Diffs: []forge.FileDiff{{Path: "hit.go", Additions: 1}}, FilesTruncated: true, FilesTruncatedReason: "provider cap"}
	for _, format := range []string{"json", "ndjson"} {
		if run("--tier", "2", "--refresh", "--touching", "*.go", "--format", format) != 0 {
			t.Fatal(stderr.String())
		}
		if format == "json" {
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil || len(doc.Forks) != 1 {
				t.Fatalf("document: %s %v", stdout.String(), err)
			}
			row = doc.Forks[0]
		} else {
			row = tui.ExportFork{}
			if err := json.Unmarshal(stdout.Bytes(), &row); err != nil {
				t.Fatal(err)
			}
		}
		if row.Touching["status"] != "matched" || row.Touching["partial"] != true || row.Divergence == nil || !row.Divergence.FilesTruncated || row.Divergence.FilesTruncatedReason != "provider cap" {
			t.Fatalf("%s lost capped match: %s", format, stdout.String())
		}
	}
	// An unavailable compare may still have a non-nil T2. Only performed work counts.
	f.forks = append(f.forks, forge.T1Data{ID: "bob/project", Owner: "bob", Name: "project", DefaultBranch: "main", PushedAt: time.Now()})
	for _, format := range []string{"json", "ndjson"} {
		if run("--tier", "2", "--refresh", "--format", format) != 0 {
			t.Fatal(stderr.String())
		}
		var rows []tui.ExportFork
		if format == "json" {
			var mixed tui.ExportData
			if err := json.Unmarshal(stdout.Bytes(), &mixed); err != nil || mixed.TotalCount != 2 || mixed.EnrichedCount != 1 || !mixed.Degraded {
				t.Fatalf("mixed coverage: %s %v", stdout.String(), err)
			}
			rows = mixed.Forks
		} else {
			for line := range strings.Lines(stdout.String()) {
				var fork tui.ExportFork
				if err := json.Unmarshal([]byte(line), &fork); err != nil {
					t.Fatal(err)
				}
				rows = append(rows, fork)
			}
		}
		seen := map[string]bool{}
		for _, fork := range rows {
			seen[fork.FullName] = true
			switch fork.FullName {
			case "alice/project":
				// A measured zero must survive the round trip alongside nonzero counts.
				if !fork.Enriched || fork.Divergence == nil || fork.Divergence.Ahead != 1 || fork.Divergence.Additions == nil || *fork.Divergence.Additions != 1 ||
					fork.Divergence.Deletions == nil || *fork.Divergence.Deletions != 0 {
					t.Errorf("%s dropped performed work: %+v", format, fork)
				}
			case "bob/project":
				if fork.Enriched || fork.Divergence != nil {
					t.Errorf("%s reported an unavailable comparison: %+v", format, fork)
				}
			}
		}
		if !seen["alice/project"] || !seen["bob/project"] || len(rows) != 2 {
			t.Fatalf("%s: expected both forks, got %v", format, seen)
		}
	}
	f.forks = f.forks[:1]
	f.forks[0].Relationship = &forge.RelationshipEvidence{Kind: "shared_ancestry", CommonAncestorSHA: "abc"}
	if run("--format", "ndjson") != 0 {
		t.Fatal(stderr.String())
	}
	row = tui.ExportFork{}
	if err := json.Unmarshal(stdout.Bytes(), &row); err != nil || row.Relationship == nil || row.CompareURL != "" {
		t.Fatalf("related export %s, %v", stdout.String(), err)
	}
	f.forks = nil
	if run() != 0 || !strings.Contains(stdout.String(), `"forks": []`) {
		t.Fatalf("empty export %s %s", stdout.String(), stderr.String())
	}
}

func TestForksExportRejectsBadInput(t *testing.T) {
	isolateSpoonRun(t)
	for _, args := range []string{"export a/b --format csv", "export a/b --out", "export topic:go", "export a/b --files", "export a/b --patterns", "export a/b --csv", "list a/b -o x"} {
		var out, diagnostic bytes.Buffer
		if code := runForksWith(strings.Fields(args), &out, &diagnostic); code == 0 || out.Len() != 0 || !strings.Contains(diagnostic.String(), "bad_input") {
			t.Errorf("%s: %d %s %s", args, code, out.String(), diagnostic.String())
		}
	}
}

func TestForksExportPartialEvidence(t *testing.T) {
	opts := forksops.Options{Report: &forge.AcquisitionReport{Scope: "all", CapReason: "max_nodes", Unresolved: 3}, Touching: []string{"*.go"}}
	auth := forge.AuthInfo{Provider: forge.ProviderGitHub}
	for _, format := range []string{"json", "ndjson"} {
		e := forkExport{format: format, parent: forge.ParentData{FullName: "team/project", DefaultBranch: "main"}}
		var out bytes.Buffer
		for _, owner := range []string{"alice", "bob"} {
			r := forksops.Result{
				Fork:             forge.T1Data{ID: owner + "/project", Owner: owner, DefaultBranch: "main"},
				Touching:         &forksops.TouchMatch{Status: forksops.TouchUnmatched, Reason: "last_touch"},
				T2FilesUnfetched: true,
				T2: &forge.T2Data{
					Performed: true, AheadCount: 2, BehindCount: 1, HeadSHA: owner, CompareSource: "graphql_batch",
					IsBranchWork: true, ActiveBranch: "work/side", ComparedBranch: "work/side",
				},
			}
			if !shouldEmitFork(opts, r) {
				t.Fatal("skipped comparison should be visible")
			}
			if err := e.add(&out, auth, r); err != nil {
				t.Fatal(err)
			}
		}
		if err := e.finish(t.Context(), &out, auth, opts, 2); err != nil {
			t.Fatal(err)
		}
		var rows []tui.ExportFork
		if format == "json" {
			var doc tui.ExportData
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
			if l := doc.Listing; !doc.Degraded || l == nil || l.Scope != "all" || l.CapReason != "max_nodes" || l.Unresolved != 3 {
				t.Errorf("partial listing lost: %+v", l)
			}
			rows = doc.Forks
		} else {
			for line := range strings.Lines(out.String()) {
				var row tui.ExportFork
				if err := json.Unmarshal([]byte(line), &row); err != nil {
					t.Fatal(err)
				}
				rows = append(rows, row)
			}
		}
		if len(rows) != 2 {
			t.Fatalf("%s: got %d rows", format, len(rows))
		}
		for _, row := range rows {
			d := row.Divergence
			if d == nil || d.Ahead != 2 || d.Behind != 1 || d.HeadSHA != row.Owner || d.Source != "graphql_batch" ||
				d.ActiveBranch != "work/side" || d.ComparedBranch != "work/side" || !strings.HasSuffix(row.CompareURL, ":work%2Fside") {
				t.Errorf("%s lost branch evidence for %s: %+v", format, row.Owner, d)
			}
			// Different heads with unknown file sets cannot establish matching diff shapes.
			if row.Enriched || row.SiblingCandidate != "" || d == nil || !d.FilesUnfetched || d.FilesChanged != nil || d.Additions != nil || d.Deletions != nil {
				t.Errorf("%s fabricated file evidence for %s: %+v", format, row.Owner, d)
			}
		}
	}
}
