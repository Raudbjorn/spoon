package gitea

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestParseUnifiedDiff(t *testing.T) {
	diff := `diff --git a/main.go b/main.go
index 111..222 100644
--- a/main.go
+++ b/main.go
@@ -1,3 +1,4 @@
 package main
+import "fmt"
-var x = 1
+var x = 2
+var y = 3
diff --git a/README.md b/README.md
--- a/README.md
+++ b/README.md
@@ -1 +1,2 @@
 # title
+a new line
`
	files := parseUnifiedDiff(diff)
	if len(files) != 2 {
		t.Fatalf("want 2 files, got %d (%+v)", len(files), files)
	}
	if files[0].Path != "main.go" {
		t.Errorf("path[0]=%q", files[0].Path)
	}
	// main.go: +import, +var x=2, +var y=3 = 3 additions; -var x=1 = 1 deletion.
	if files[0].Additions != 3 || files[0].Deletions != 1 {
		t.Errorf("main.go counts: +%d/-%d want +3/-1", files[0].Additions, files[0].Deletions)
	}
	if files[1].Path != "README.md" || files[1].Additions != 1 || files[1].Deletions != 0 {
		t.Errorf("README: %+v want path=README.md +1/-0", files[1])
	}
}

func TestParseUnifiedDiff_empty(t *testing.T) {
	if files := parseUnifiedDiff(""); files != nil {
		t.Errorf("empty diff should yield nil, got %+v", files)
	}
}

func TestParseUnifiedDiff_contentLinesWithMarkerPrefix(t *testing.T) {
	// Content lines whose text begins with "++"/"--" render as "+++"/"---" in
	// the diff. They must be counted as additions/deletions, not skipped as
	// file headers (headers always have a trailing space after the marker).
	diff := `diff --git a/x.txt b/x.txt
--- a/x.txt
+++ b/x.txt
@@ -1,2 +1,2 @@
+++foo
---bar
`
	files := parseUnifiedDiff(diff)
	if len(files) != 1 {
		t.Fatalf("want 1 file, got %d (%+v)", len(files), files)
	}
	// "+++foo" is an added "++foo"; "---bar" is a removed "--bar".
	if files[0].Additions != 1 || files[0].Deletions != 1 {
		t.Errorf("counts: +%d/-%d want +1/-1", files[0].Additions, files[0].Deletions)
	}
}

func TestParseUnifiedDiff_crlf(t *testing.T) {
	// CRLF line endings must parse identically to LF without corrupting paths
	// or miscounting content lines.
	diff := "diff --git a/main.go b/main.go\r\n--- a/main.go\r\n+++ b/main.go\r\n@@ -1 +1,2 @@\r\n package main\r\n+var x = 1\r\n"
	files := parseUnifiedDiff(diff)
	if len(files) != 1 {
		t.Fatalf("want 1 file, got %d (%+v)", len(files), files)
	}
	if files[0].Path != "main.go" || files[0].Additions != 1 || files[0].Deletions != 0 {
		t.Errorf("got %+v want path=main.go +1/-0", files[0])
	}
}

func TestGitDiffPath(t *testing.T) {
	if got := gitDiffPath("diff --git a/src/x.go b/src/x.go"); got != "src/x.go" {
		t.Errorf("got %q", got)
	}
}

func TestGitDiffPath_quoted(t *testing.T) {
	// Git C-quotes paths with special chars. Both an octal-escaped non-ASCII
	// path and a quoted space path must decode to the real b-side path.
	cases := map[string]string{
		`diff --git "a/wei\303\237.txt" "b/wei\303\237.txt"`: "weiß.txt",
		`diff --git "a/a b.txt" "b/a b.txt"`:                 "a b.txt",
		`diff --git "a/dir/q\"x.go" "b/dir/q\"x.go"`:         `dir/q"x.go`,
	}
	for header, want := range cases {
		if got := gitDiffPath(header); got != want {
			t.Errorf("gitDiffPath(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestComputeMNA_perFileTruncation(t *testing.T) {
	// Two docs files (weight 0.5) each with net +1 contribute 0.5 apiece.
	// Truncating per file yields int(0.5)+int(0.5)=0 (matching the
	// GitHub/GitLab providers), not int(0.5+0.5)=1 from a single end-truncate.
	diffs := []forge.FileDiff{
		{Path: "a.md", Additions: 1, Deletions: 0},
		{Path: "b.md", Additions: 1, Deletions: 0},
	}
	if got := computeMNA(diffs); got != 0 {
		t.Errorf("computeMNA = %d, want 0 (per-file truncation)", got)
	}
}

func TestIsMergeOrSync(t *testing.T) {
	for _, m := range []string{"Merge branch 'main'", "merge pull request #3", "Sync with upstream"} {
		if !isMergeOrSync(m) {
			t.Errorf("should be merge/sync: %q", m)
		}
	}
	if isMergeOrSync("Add real feature") {
		t.Error("feature commit misclassified as merge/sync")
	}
}

func TestRestoreCompareBaselineDropsPendingTip(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/repos/original/base/branches/stable" {
			t.Errorf("unexpected lookup %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"commit":{"id":"restored"}}`))
	}))
	defer server.Close()
	client := NewClient(strings.TrimPrefix(server.URL, "http://"), "")
	client.scheme = "http"
	p := &Provider{client: client, sourceOwner: "other", sourceRepo: "base", sourceDefault: "dev", sourceTip: "pending"}
	setter, ok := any(p).(forge.CompareBaselineSetter)
	if !ok {
		t.Fatal("cannot restore the displayed list's comparison baseline")
	}
	// A failed refresh must keep comparing against the displayed revision even if the branch moved.
	setter.SetCompareBaseline("original", "base", "stable", "retained")
	if _, _, tip, err := p.upstreamTip(t.Context()); err != nil || tip != "retained" {
		t.Errorf("retained tip = %q, err = %v", tip, err)
	}
	setter.SetCompareBaseline("original", "base", "stable", "")
	owner, repo, tip, err := p.upstreamTip(t.Context())
	if err != nil || owner != "original" || repo != "base" || tip != "restored" {
		t.Fatalf("baseline %s/%s at %s: %v", owner, repo, tip, err)
	}
}

func TestCompareRecordsUpstreamTip(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/repos/fork/repo/commits":
			_, _ = w.Write([]byte(`[{"sha":"base"}]`))
		case "/api/v1/repos/up/repo/git/commits/base":
			w.WriteHeader(http.StatusOK)
		case "/api/v1/repos/up/repo/compare/base...tip":
			_, _ = w.Write([]byte(`{"total_commits":4}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := NewClient(strings.TrimPrefix(server.URL, "http://"), "")
	client.scheme = "http"
	p := &Provider{client: client}
	p.SetCompareBaseline("up", "repo", "main", "tip")
	got, err := p.Compare(t.Context(), forge.T1Data{ID: "fork/repo", DefaultBranch: "main"}, "")
	if err != nil || got.BehindCount != 4 || got.UpstreamHeadSHA != "tip" {
		t.Fatalf("behind=%d upstream=%q err=%v", got.BehindCount, got.UpstreamHeadSHA, err)
	}
}
