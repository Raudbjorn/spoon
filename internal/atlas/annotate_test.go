package atlas

import (
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestSquashedOrthogonalFeaturesSplit(t *testing.T) {
	r := Slice([]forge.FileDiff{
		{Path: "net/socks.go", Patch: "@@ -1 +1 @@ func DialSOCKS() {\n-a\n+b\n"},
		{Path: "store/disk.go", Patch: "@@ -1 +1 @@ func OpenDisk() {\n-c\n+d\n"},
	})
	if len(r.Units) != 2 {
		t.Fatalf("units %+v", r.Units)
	}
}

func TestWorkflowFileDoesNotGlueUnrelatedAnchors(t *testing.T) {
	r := Slice([]forge.FileDiff{{
		Path:  ".github/workflows/build.yml",
		Patch: "@@ -1 +1 @@ func OldBuild() {\n-a\n+b\n@@ -20 +20 @@ func NewBuild() {\n-c\n+d\n",
	}})
	if len(r.Units) != 2 {
		t.Fatalf("units %+v", r.Units)
	}
}

func TestFileFallbackIsNotAST(t *testing.T) {
	units, unknown := ChangeUnits([]forge.FileDiff{{
		Path:   "notes.txt",
		Status: "added",
		Patch:  "@@ -0,0 +1 @@\n+hello\n",
	}})
	if len(unknown) != 0 || len(units) != 1 {
		t.Fatalf("%+v %+v", units, unknown)
	}
	if units[0].Granularity != GranularityFile || units[0].Granularity == GranularityAST {
		t.Fatalf("granularity %s", units[0].Granularity)
	}
}

func TestSharedGoModIsEntangled(t *testing.T) {
	units, _ := ChangeUnits([]forge.FileDiff{
		{Path: "net/socks.go", Patch: "@@ -1 +1 @@ func DialSOCKS() {\n-a\n+b\n"},
		{Path: "store/disk.go", Patch: "@@ -1 +1 @@ func OpenDisk() {\n-c\n+d\n"},
		{Path: "go.mod", Patch: "@@ -1 +1 @@ module x\n-a\n+b\n"},
	})
	if len(units) < 2 {
		t.Fatal(units)
	}
	for _, u := range units {
		if u.SliceContainment != ContainmentEntangled || len(u.SharedGlueHunks) == 0 {
			t.Fatalf("%+v", u)
		}
	}
}

func TestMissingPatchStaysUnknown(t *testing.T) {
	_, unknown := ChangeUnits([]forge.FileDiff{{Path: "a.go", Patch: "@@ -1 +1 @@\n-a\n+b\n", Additions: 2, Deletions: 2}})
	if len(unknown) != 1 {
		t.Fatalf("%+v", unknown)
	}
}

func TestChangeUnitsRecordsGapOnInvalidUTF8(t *testing.T) {
	units, unknown := ChangeUnits([]forge.FileDiff{{Path: "bad\x80.go", Patch: "@@ -1 +1 @@\n-a\n+b\n"}})
	if len(units) != 0 || len(unknown) != 1 {
		t.Fatalf("expected 0 units and 1 gap, got units=%+v unknown=%+v", units, unknown)
	}
}
