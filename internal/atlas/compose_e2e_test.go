package atlas

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

var composeBase = map[string]string{
	"src/a.go":     "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n",
	"docs/gone.md": "bye\n",
	"old/r.txt":    "r1\nr2\n",
}

func composeFork() ForkView {
	return ForkView{
		ForkID: "o/f", HeadSHA: "head", MergeBaseSHA: "base", Branch: "feat", Ahead: 1,
		Diffs: []forge.FileDiff{
			{Path: "src/a.go", Status: "modified", Patch: "@@ -1,2 +1,2 @@\n-1\n+one\n 2\n@@ -11,2 +11,2 @@\n 11\n-12\n+twelve\n"},
			{Path: "src/new.go", Status: "added", Patch: "@@ -0,0 +1,2 @@\n+package a\n+// new\n"},
			{Path: "docs/gone.md", Status: "removed", Patch: "@@ -1 +0,0 @@\n-bye\n"},
			{Path: "new/r.txt", PreviousPath: "old/r.txt", Status: "renamed", Patch: "@@ -1,2 +1,2 @@\n r1\n-r2\n+r2b\n"},
		},
	}
}

// ledgerUnits round-trips projected units through the ledger, as compose sees them.
func ledgerUnits(t *testing.T, units []ChangeUnit) []ChangeUnit {
	t.Helper()
	var ledger bytes.Buffer
	if err := WriteLedger(&ledger, LedgerMeta{TargetRepo: "owner/repo"}, []Cluster{{HeadSHA: "head", Forks: []string{"o/f"}, Units: units}}); err != nil {
		t.Fatal(err)
	}
	got, err := ReadUnits(&ledger)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Units projected from forge diffs must compose cleanly. Forge patches start
// at @@ with no file headers, so this exercises the payload rendering.
func TestComposeLedgerAppliesProjectedUnits(t *testing.T) {
	repo := testRepo(t, composeBase)
	units := ledgerUnits(t, Project(composeFork()).Units)
	if len(units) < 4 {
		t.Fatalf("expected a unit per file, got %d", len(units))
	}
	var ids []string
	for _, u := range units {
		if u.PatchPayload == "" {
			t.Fatalf("unit %s lost its payload in the ledger", u.UnitID)
		}
		ids = append(ids, u.UnitID)
	}
	out := t.TempDir()
	got, err := ComposeLedger(t.Context(), repo, out, units, ids)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "clean" || got.CleanupError != "" || len(got.PatchFiles) != len(ids) {
		t.Fatalf("%+v", got)
	}
	if n := worktreeCount(t, repo); n != 0 {
		t.Fatalf("%d worktrees left registered", n)
	}

	// The written patch files must reproduce the fork's tree.
	check := testRepo(t, composeBase)
	sort.Strings(got.PatchFiles)
	for _, patch := range got.PatchFiles {
		cmd := exec.Command("git", "-C", check, "apply", patch)
		cmd.Env = sanitizedGitEnv()
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", patch, err, raw)
		}
	}
	want := map[string]string{
		"src/a.go":   "one\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\ntwelve\n",
		"src/new.go": "package a\n// new\n",
		"new/r.txt":  "r1\nr2b\n",
	}
	for name, body := range want {
		content, err := os.ReadFile(filepath.Join(check, name))
		if err != nil || string(content) != body {
			t.Fatalf("%s = %q, %v; want %q", name, content, err, body)
		}
	}
	for _, gone := range []string{"docs/gone.md", "old/r.txt"} {
		if _, err := os.Stat(filepath.Join(check, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s should be gone: %v", gone, err)
		}
	}
}

// A unit without patch_payload (an older ledger) must not be composed from
// its capped preview.
func TestComposeLedgerRefusesPreviewOnlyUnit(t *testing.T) {
	repo := testRepo(t, map[string]string{"a.txt": "one\n"})
	unit := ChangeUnit{UnitID: "u1", PatchPreview: "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-one\n+two\n"}
	out := t.TempDir()
	_, err := ComposeLedger(t.Context(), repo, out, []ChangeUnit{unit}, []string{"u1"})
	if err == nil || !strings.Contains(err.Error(), "no patch_payload") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("wrote %d files for a refused unit", len(entries))
	}
}

func TestComposeLedgerRejectsTraversalID(t *testing.T) {
	repo := testRepo(t, map[string]string{"a.txt": "one\n"})
	id := "../../../a"
	unit := ChangeUnit{UnitID: id, PatchPayload: "x"}
	parent := t.TempDir()
	out := filepath.Join(parent, "out", "nested")
	if _, err := ComposeLedger(t.Context(), repo, out, []ChangeUnit{unit}, []string{id}); err == nil || !strings.Contains(err.Error(), "invalid unit id") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(filepath.Join(parent, "out")); !os.IsNotExist(err) {
		t.Fatalf("created output before validating ids: %v", err)
	}
}

func TestPatchPayloadSelectsUnitHunks(t *testing.T) {
	f := composeFork().Diffs[0]
	got := PatchPayload(f, map[int]bool{2: true})
	if strings.Contains(got, "+one") || !strings.Contains(got, "+twelve") || !strings.HasPrefix(got, "diff --git a/src/a.go b/src/a.go\n--- a/src/a.go\n+++ b/src/a.go\n@@ -11,2") {
		t.Fatalf("%q", got)
	}
	if PatchPayload(f, map[int]bool{9: true}) != "" || PatchPayload(forge.FileDiff{Path: "x"}, nil) != "" {
		t.Fatal("expected no payload when nothing is selectable")
	}
}
