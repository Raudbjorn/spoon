package atlas

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExportPatchesWritesOnlySelected(t *testing.T) {
	dir := t.TempDir()
	units := []ChangeUnit{
		{UnitID: "aaaaaaaaaaaa", PatchPreview: "patch-a\n"},
		{UnitID: "bbbbbbbbbbbb", PatchPreview: "patch-b\n"},
	}
	missing, err := ExportPatches(dir, units, []string{"aaaaaaaaaaaa", "missing-id"})
	if err != nil {
		t.Fatal(err)
	}
	if len(missing) != 1 || missing[0] != "missing-id" {
		t.Fatalf("missing: %v", missing)
	}
	body, err := os.ReadFile(filepath.Join(dir, "01-aaaaaaaaaaaa.patch"))
	if err != nil || string(body) != "patch-a\n" {
		t.Fatalf("%v %q", err, body)
	}
	if _, err := os.Stat(filepath.Join(dir, "02-bbbbbbbbbbbb.patch")); !os.IsNotExist(err) {
		t.Fatal("unselected patch was written")
	}
}
