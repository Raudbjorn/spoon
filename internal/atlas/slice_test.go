package atlas

import (
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestSliceBridge(t *testing.T) {
	file := func(path, words string) forge.FileDiff {
		return forge.FileDiff{Path: path, Patch: "@@ -0,0 +1 @@\n+" + words + "\n"}
	}
	files := []forge.FileDiff{
		file("a.go", "FetchRecords ParseRecords"),
		file("b.go", "FetchRecords ParseRecords OpenStream CloseStream"),
		file("c.go", "OpenStream CloseStream"),
		file("Cargo.lock", "OpenStream CloseStream"),
		{Path: "absent.go"},
	}
	r := Slice(files)
	if len(r.Units) != 3 || len(r.Units[0].Hunks) != 2 || len(r.Unknown) != 1 || r.Units[0].Hunks[1].Weight != 4 {
		t.Fatalf("%+v", r)
	}
}

func TestSliceSeparateDeclarationsAndSupportingTest(t *testing.T) {
	r := Slice([]forge.FileDiff{
		{Path: "foo.go", Patch: "@@ -1 +1 @@ func Count() {\n-a\n+b\n@@ -9 +9 @@ func Run() {\n-c\n+d\n"},
		{Path: "foo_test.go", Patch: "@@ -0,0 +1 @@\n+TestCount()\n"},
	})
	if len(r.Units) != 2 || len(r.Units[0].Hunks) != 2 || r.Units[1].Hunks[0].Anchor != "Run" {
		t.Fatalf("%+v", r)
	}
}

func TestSliceBudget(t *testing.T) {
	r := Slice([]forge.FileDiff{{Path: "big", Patch: strings.Repeat("x", maxPatchBytes+1)}})
	if len(r.Units) != 0 || len(r.Unknown) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestSliceTailBudget(t *testing.T) {
	files := make([]forge.FileDiff, forge.CompareFilesCap+3)
	r := Slice(files)
	if last := r.Unknown[len(r.Unknown)-1]; last.SkippedFiles != 3 || last.Reason != "comparison limit reached" {
		t.Fatalf("%+v", last)
	}
}

func TestSliceIncompletePatch(t *testing.T) {
	f := forge.FileDiff{Path: "a.go", Patch: "@@ -1 +1 @@\n-a\n+b\n", Additions: 2, Deletions: 2}
	if r := Slice([]forge.FileDiff{f}); len(r.Units) != 0 || len(r.Unknown) != 1 {
		t.Fatalf("incomplete patch: %+v", r)
	}
	f.Additions, f.Deletions = 1, 1
	if r := Slice([]forge.FileDiff{f}); len(r.Units) != 1 || len(r.Unknown) != 0 {
		t.Fatalf("complete patch: %+v", r)
	}
}
