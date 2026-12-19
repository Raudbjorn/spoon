package atlas

import (
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestProjectFillsSchemaAndDoesNotCollide(t *testing.T) {
	patch := func(sym, body string) string {
		return "@@ -1 +1 @@ func " + sym + "() {\n-" + body + "\n+" + body + "2\n"
	}
	in := ForkView{
		ForkID: "o/f", HeadSHA: "head", MergeBaseSHA: "base", Branch: "feat", Ahead: 1,
		Diffs: []forge.FileDiff{
			{Path: "cmake-build-debug/a.o", Patch: patch("Junk", "x"), Status: "modified"},
			{Path: "src/a.go", Patch: patch("Count", "a") + "@@ -9 +9 @@ func Run() {\n-c\n+d\n", Status: "modified", Additions: 2, Deletions: 2},
			{Path: "src/a_test.go", Patch: "@@ -0,0 +1 @@\n+func TestCount() {}\n", Status: "added", Additions: 1},
		},
	}
	// Additions on the source file disagree with the two-hunk patch on purpose
	// only if we set them. Leave them zero so Slice accepts the patch.
	in.Diffs[1].Additions, in.Diffs[1].Deletions = 0, 0
	got := Project(in)
	if len(got.Filtered) != 1 || got.Filtered[0] != "cmake-build-debug/a.o" {
		t.Fatalf("filtered: %+v", got.Filtered)
	}
	if len(got.Units) < 2 {
		t.Fatalf("units: %+v gaps %+v", got.Units, got.Gaps)
	}
	seen := map[string]bool{}
	for _, u := range got.Units {
		if u.HeadSHA == "" || len(u.FileOps) == 0 || len(u.FileSpans) == 0 || u.PatchPreview == "" || u.PatchOID == "" {
			t.Fatalf("incomplete unit: %+v", u)
		}
		key := u.SourceFork + "\x00" + u.UnitID
		if seen[key] {
			t.Fatalf("duplicate unit id %s", u.UnitID)
		}
		seen[key] = true
	}
}

func TestProjectAttributesEmptyCompare(t *testing.T) {
	got := Project(ForkView{ForkID: "o/f", HeadSHA: "h", Behind: 4})
	if len(got.Gaps) != 1 || got.Gaps[0].Reason != "behind_only" || got.Gaps[0].SourceFork != "o/f" {
		t.Fatalf("%+v", got.Gaps)
	}
}

func TestJunkDoesNotStarveSource(t *testing.T) {
	files := make([]forge.FileDiff, 0, 40)
	for i := 0; i < 20; i++ {
		files = append(files, forge.FileDiff{Path: "cmake-build-debug/f", Patch: "@@ -1 +1 @@\n-a\n+b\n"})
	}
	files = append(files, forge.FileDiff{Path: "ggml/src/ggml.c", Patch: "@@ -1 +1 @@ func Quant() {\n-a\n+b\n"})
	got := Project(ForkView{ForkID: "o/f", HeadSHA: "h", Ahead: 1, Diffs: files})
	if len(got.Units) == 0 || got.Units[0].FileOps[0].HeadPath != "ggml/src/ggml.c" {
		t.Fatalf("%+v", got.Units)
	}
}

func TestProjectRecordsGapOnInvalidUTF8UnitID(t *testing.T) {
	got := Project(ForkView{
		ForkID: "o/f", HeadSHA: "h", Ahead: 1,
		Diffs: []forge.FileDiff{{Path: "src/bad\xff.go", Patch: "@@ -1 +1 @@\n-a\n+b\n", Status: "modified"}},
	})
	if len(got.Units) != 0 || len(got.Gaps) != 1 {
		t.Fatalf("expected 0 units and 1 gap, got units=%+v gaps=%+v", got.Units, got.Gaps)
	}
}

func TestProjectSetsAbsentBlobsOnAddedAndDeletedSlices(t *testing.T) {
	got := Project(ForkView{
		ForkID: "o/f", HeadSHA: "h", MergeBaseSHA: "b", Ahead: 1,
		Diffs: []forge.FileDiff{
			{Path: "src/add.go", Status: "added", Patch: "@@ -0,0 +1 @@\n+package a\n"},
			{Path: "src/del.go", Status: "removed", Patch: "@@ -1 +0,0 @@\n-package old\n"},
		},
	})
	if len(got.Units) != 2 {
		t.Fatalf("units=%+v gaps=%+v", got.Units, got.Gaps)
	}
	var sawAdd, sawDel bool
	for _, u := range got.Units {
		for _, op := range u.FileOps {
			switch op.Op {
			case OpAdd:
				sawAdd = true
				if op.BaseBlobSHA == nil || !op.BaseBlobSHA.Null || op.HeadBlobSHA != nil {
					t.Fatalf("add op missing absent base blob: %+v", op)
				}
			case OpDelete:
				sawDel = true
				if op.HeadBlobSHA == nil || !op.HeadBlobSHA.Null || op.BaseBlobSHA != nil {
					t.Fatalf("delete op missing absent head blob: %+v", op)
				}
			}
		}
	}
	if !sawAdd || !sawDel {
		t.Fatalf("expected both add and delete ops, sawAdd=%v sawDel=%v units=%+v", sawAdd, sawDel, got.Units)
	}
}
