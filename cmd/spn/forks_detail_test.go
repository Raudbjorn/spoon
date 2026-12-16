package main

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/svnbjrn/spoon/internal/forge"
	"github.com/svnbjrn/spoon/internal/forksops"
)

func TestDetailedForkJSONGatesAndAttributesFiles(t *testing.T) {
	r := forksops.Result{T2: &forge.T2Data{
		AheadCount: 1,
		Diffs:      []forge.FileDiff{{Path: "new.go", PreviousPath: "old.go", Status: "renamed", Patch: "@@", PatchSource: "compare_rest"}},
		Commits:    []forge.AheadCommit{{SHA: "abc", Message: "change", Timestamp: time.Unix(1, 0), Files: []forge.FileDiff{{Path: "new.go", PatchSource: "commit_rest"}}}},
	}, CommitFilesComplete: true}
	plain := forkToJSON(r)
	if _, ok := plain["t2"].(map[string]any)["files"]; ok {
		t.Fatal("default wire shape unexpectedly includes files")
	}
	if got := plain["t2"].(map[string]any)["files_truncated"]; got != false {
		t.Fatalf("files_truncated = %v, want false", got)
	}
	detailed := forkToJSONDetailed(r, detailOptions{files: true, commits: true, commitFiles: true})
	t2 := detailed["t2"].(map[string]any)
	files := t2["files"].([]map[string]any)
	if files[0]["previousPath"] != "old.go" || files[0]["patchSource"] != "compare_rest" {
		t.Fatalf("file attribution lost: %+v", files[0])
	}
	if t2["commit_files_complete"] != true {
		t.Fatalf("completion marker missing: %+v", t2)
	}
}

func TestForkToJSONTouchingBlock(t *testing.T) {
	r := forksops.Result{Touching: &forksops.TouchMatch{Status: forksops.TouchMatched, Files: []forksops.TouchedFile{{Path: "a.go", Status: "added", Additions: 3, Pattern: "*.go"}}}}
	out := forkToJSON(r)
	tb, ok := out["touching"].(map[string]any)
	if !ok || tb["status"] != "matched" {
		t.Fatalf("touching block missing: %v", out["touching"])
	}
	if _, has := forkToJSON(forksops.Result{})["touching"]; has {
		t.Fatal("touching must be omitted when the option was not set")
	}
}

func TestChangeUnitsOutput(t *testing.T) {
	r := forksops.Result{Fork: forge.T1Data{ID: "fork/repo", SourceFullPath: "root/repo"}, T2: &forge.T2Data{Performed: true, BaseSHA: "base", HeadSHA: "head", ComparedBranch: "dev"}}
	if _, ok := forkToJSON(r)["changeUnits"]; ok {
		t.Fatal("experimental output enabled by default")
	}
	check := func(complete bool, units int) {
		t.Helper()
		var out bytes.Buffer
		if err := emitForkRecord(&out, r, detailOptions{changeUnits: true}, "seed/repo"); err != nil {
			t.Fatal(err)
		}
		var doc struct {
			ChangeUnits struct {
				Version, Seed, Upstream, Fork, Branch, Base, Head string
				Complete                                          bool
				Units                                             []json.RawMessage
				Unknown                                           []json.RawMessage
			}
		}
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		v := doc.ChangeUnits
		if v.Version != "v0" || v.Seed != "seed/repo" || v.Upstream != "root/repo" || v.Fork != "fork/repo" || v.Complete != complete || v.Units == nil || len(v.Units) != units || (len(v.Unknown) == 0) != complete {
			t.Fatal(out.String())
		}
		if r.T2 != nil && (v.Base != "base" || v.Head != "head" || v.Branch != "dev") {
			t.Fatal(out.String())
		}
	}
	check(true, 0)
	r.T2.AheadCount = 1
	check(true, 0) // An empty commit can be ahead without any changed files.
	r.T2FromCache = true
	r.T2.TotalAdditions = 1
	check(false, 0) // Cached scalar totals survive missing file rows.
	r.T2.TotalAdditions, r.T2.TotalDeletions = 0, 1
	check(false, 0)
	r.T2.TotalDeletions = 0
	check(true, 0)
	r.T2FromCache = false
	r.T2.Diffs = []forge.FileDiff{{Path: "a.go", Patch: "@@ -1 +1 @@ func Count() {\n-a\n+b\n@@ -8 +8 @@ func Run() {\n-c\n+d\n"}}
	check(true, 2)
	r.T2.FilesTruncated = true
	check(false, 2)
	r.T2.FilesTruncated = false
	r.T2.Diffs[0].Additions = 3
	check(false, 0)
	r.T2.Diffs[0].Patch = ""
	check(false, 0)
	r.T2FilesUnfetched = true
	check(false, 0)
	r.T2 = nil
	check(false, 0)
}

func TestAtlasViewRejectsCSV(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runForksWith([]string{"list", "o/r", "--csv", "--view=atlas"}, &out, &errOut); code != 2 || out.Len() != 0 || !json.Valid(errOut.Bytes()) || !bytes.Contains(errOut.Bytes(), []byte("bad_input")) {
		t.Fatalf("%d %q %q", code, out.String(), errOut.String())
	}
}

func TestChangeUnitsRejectCSV(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := runForksWith([]string{"list", "o/r", "--csv", "--change-units"}, &out, &errOut); code != 2 || out.Len() != 0 || !json.Valid(errOut.Bytes()) || !bytes.Contains(errOut.Bytes(), []byte("bad_input")) || !bytes.Contains(errOut.Bytes(), []byte("requires NDJSON")) {
		t.Fatalf("%d %q %q", code, out.String(), errOut.String())
	}
}
