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

func TestComposeLedgerAppliesLargeFileUnitAboveSliceThreshold(t *testing.T) {
	// Build a >64 KiB file patch (> maxPatchBytes) so Project emits a fileUnit
	// rather than slicing hunks, and verify both PatchPayload and PatchPreview
	// are populated and compose cleanly via WriteLedger + ReadUnits + ComposeLedger.
	const lineCount = 1200
	var baseBuf, patchBuf strings.Builder
	patchBuf.WriteString("@@ -1,1200 +1,1200 @@\n")
	for i := 0; i < lineCount; i++ {
		oldLine := strings.Repeat("a", 30)
		newLine := strings.Repeat("b", 30)
		baseBuf.WriteString(oldLine + "\n")
		patchBuf.WriteString("-" + oldLine + "\n+" + newLine + "\n")
	}
	if patchBuf.Len() <= maxPatchBytes {
		t.Fatalf("test patch len %d <= maxPatchBytes %d", patchBuf.Len(), maxPatchBytes)
	}
	repo := testRepo(t, map[string]string{"src/big.txt": baseBuf.String()})
	proj := Project(ForkView{
		ForkID: "o/f", HeadSHA: "0123456789012345678901234567890123456789", MergeBaseSHA: "base", Branch: "feat", Ahead: 1,
		Diffs: []forge.FileDiff{{Path: "src/big.txt", Status: "modified", Patch: patchBuf.String()}},
	})
	units := ledgerUnits(t, proj.Units)
	if len(units) != 1 {
		t.Fatalf("expected 1 fileUnit, got %d", len(units))
	}
	if units[0].PatchPayload == "" {
		t.Fatal("large fileUnit dropped patch_payload")
	}
	if units[0].PatchPreview == "" || units[0].PatchTruncated == nil || !*units[0].PatchTruncated {
		t.Fatalf("expected truncated preview on >80-line fileUnit, got previewLen=%d trunc=%v", len(units[0].PatchPreview), units[0].PatchTruncated)
	}
	out := t.TempDir()
	got, err := ComposeLedger(t.Context(), repo, out, units, []string{units[0].UnitID})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "clean" || got.CleanupError != "" {
		t.Fatalf("compose large fileUnit failed: %+v", got)
	}
}

func TestPatchPayloadOversizedOmittedToRespectLedgerLimit(t *testing.T) {
	// Patch exceeding maxPatchPayloadBytes must not produce a payload that
	// could exceed MaxLedgerLineBytes after JSON escaping.
	huge := "@@ -1,1 +1,1 @@\n-" + strings.Repeat("x", maxPatchPayloadBytes/2) + "\n+" + strings.Repeat("y", maxPatchPayloadBytes/2+64) + "\n"
	proj := Project(ForkView{
		ForkID: "o/f", HeadSHA: "0123456789012345678901234567890123456789", MergeBaseSHA: "base", Ahead: 1,
		Diffs: []forge.FileDiff{{Path: "gen/huge.txt", Status: "modified", Patch: huge}},
	})
	if len(proj.Units) != 1 {
		t.Fatalf("expected 1 unit, got %d", len(proj.Units))
	}
	if proj.Units[0].PatchPayload != "" {
		t.Fatalf("oversized patch emitted %d-byte payload", len(proj.Units[0].PatchPayload))
	}
	if proj.Units[0].PatchTruncated == nil || !*proj.Units[0].PatchTruncated {
		t.Fatalf("oversized patch did not set patch_truncated: %v", proj.Units[0].PatchTruncated)
	}
}

func TestComposeLedgerMultiHunkSlicesDoNotDuplicateWholeFile(t *testing.T) {
	base := "func Alpha() {\n\toldA()\n}\n\n\n\n\n\n\n\nfunc Beta() {\n\toldB()\n}\n"
	patch := "@@ -1,3 +1,3 @@ func Alpha() {\n func Alpha() {\n-\toldA()\n+\tnewA()\n }\n" +
		"@@ -11,3 +11,3 @@ func Beta() {\n func Beta() {\n-\toldB()\n+\tnewB()\n }\n"
	repo := testRepo(t, map[string]string{"src/pair.go": base})
	proj := Project(ForkView{
		ForkID: "o/f", HeadSHA: "0123456789012345678901234567890123456789", MergeBaseSHA: "base", Ahead: 1,
		Diffs: []forge.FileDiff{{Path: "src/pair.go", Status: "modified", Patch: patch}},
	})
	units := ledgerUnits(t, proj.Units)
	if len(units) != 2 {
		t.Fatalf("expected 2 distinct hunk units, got %d", len(units))
	}
	for _, u := range units {
		hasA := strings.Contains(u.PatchPayload, "newA")
		hasB := strings.Contains(u.PatchPayload, "newB")
		if hasA == hasB {
			t.Fatalf("hunk unit %s payload did not isolate its own hunk:\n%s", u.UnitID, u.PatchPayload)
		}
	}
	got, err := ComposeLedger(t.Context(), repo, t.TempDir(), units, []string{units[0].UnitID, units[1].UnitID})
	if err != nil || got.Status != "clean" {
		t.Fatalf("compose multi-hunk units failed: %+v err=%v", got, err)
	}
}

func TestComposeLedgerEmptyStatusAndSpecialPaths(t *testing.T) {
	repo := testRepo(t, map[string]string{
		"dir/my file.txt": "old\n",
		`dir/a"b.txt`:     "q1\n",
		"dir/café.txt":    "c1\n",
		"docs/del.txt":    "gone\n",
		"old/name.txt":    "r1\n",
	})
	proj := Project(ForkView{
		ForkID: "o/f", HeadSHA: "0123456789012345678901234567890123456789", MergeBaseSHA: "base", Ahead: 1,
		Diffs: []forge.FileDiff{
			{Path: "dir/my file.txt", Patch: "@@ -1,1 +1,1 @@\n-old\n+new\n"},
			{Path: `dir/a"b.txt`, Patch: "@@ -1,1 +1,1 @@\n-q1\n+q2\n"},
			{Path: "dir/café.txt", Patch: "@@ -1,1 +1,1 @@\n-c1\n+c2\n"},
			{Path: "docs/added.txt", Patch: "@@ -0,0 +1,1 @@\n+hello\n"},
			{Path: "docs/del.txt", Patch: "@@ -1,1 +0,0 @@\n-gone\n"},
			{Path: "new/name.txt", PreviousPath: "old/name.txt", Patch: "@@ -1,1 +1,1 @@\n-r1\n+r2\n"},
		},
	})
	units := ledgerUnits(t, proj.Units)
	if len(units) != 6 {
		t.Fatalf("expected 6 units, got %d", len(units))
	}
	var ids []string
	for _, u := range units {
		ids = append(ids, u.UnitID)
	}
	out := t.TempDir()
	got, err := ComposeLedger(t.Context(), repo, out, units, ids)
	if err != nil || got.Status != "clean" || got.CleanupError != "" {
		t.Fatalf("compose special/empty-status paths failed: %+v err=%v", got, err)
	}

	// Verify applying the emitted patches deletes docs/del.txt rather than leaving an empty file.
	check := testRepo(t, map[string]string{
		"dir/my file.txt": "old\n",
		`dir/a"b.txt`:     "q1\n",
		"dir/café.txt":    "c1\n",
		"docs/del.txt":    "gone\n",
		"old/name.txt":    "r1\n",
	})
	sort.Strings(got.PatchFiles)
	for _, pf := range got.PatchFiles {
		cmd := exec.Command("git", "-C", check, "apply", pf)
		cmd.Env = sanitizedGitEnv()
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("apply %s: %v: %s", pf, err, raw)
		}
	}
	if _, err := os.Stat(filepath.Join(check, "docs/del.txt")); !os.IsNotExist(err) {
		t.Fatalf("docs/del.txt still exists after delete patch: %v", err)
	}
	if _, err := os.Stat(filepath.Join(check, "old/name.txt")); !os.IsNotExist(err) {
		t.Fatalf("old/name.txt still exists after rename patch: %v", err)
	}
	for name, want := range map[string]string{
		"dir/my file.txt": "new\n",
		`dir/a"b.txt`:     "q2\n",
		"dir/café.txt":    "c2\n",
		"docs/added.txt":  "hello\n",
		"new/name.txt":    "r2\n",
	} {
		raw, err := os.ReadFile(filepath.Join(check, name))
		if err != nil || string(raw) != want {
			t.Fatalf("%s = %q (%v), want %q", name, raw, err, want)
		}
	}
}

func TestAllLedgerReadersAcceptSharedLineLimit(t *testing.T) {
	// A >8 MiB ledger line (larger than the legacy 8 MiB cap, under MaxLedgerLineBytes)
	// must be accepted uniformly by every ledger reader.
	bigPayload := strings.Repeat("a", (9 << 20))
	head := "0123456789012345678901234567890123456789"
	ledger := `{"type":"meta","schema_version":"atlas.v2","census":{"forks_discovered":1,"forks_acquired":1}}` + "\n" +
		`{"type":"fork_cluster","cluster_id":"cl_1","fork_count":1}` + "\n" +
		`{"type":"unit","unit_id":"u1","cluster_id":"cl_1","source_fork":"o/f","head_sha":"` + head + `","file_ops":[{"path":"src/big.c","op":"modify"}],"file_spans":[{"path":"src/big.c"}],"patch_oid":"sha256:abc","patch_preview":"needle","patch_payload":"` + bigPayload + `","numeric_outputs":[1.0,2.0]}` + "\n" +
		`{"type":"unit","unit_id":"u2","cluster_id":"cl_1","source_fork":"o/f","head_sha":"` + head + `","file_ops":[{"path":"src/other.c","op":"modify"}],"file_spans":[{"path":"src/other.c"}],"patch_oid":"sha256:def","patch_preview":"needle","numeric_outputs":[1.0,2.0]}` + "\n"

	units, err := ReadUnits(strings.NewReader(ledger))
	if err != nil || len(units) != 2 || len(units[0].PatchPayload) != len(bigPayload) {
		t.Fatalf("ReadUnits failed: len=%d err=%v", len(units), err)
	}
	hits, err := Search(strings.NewReader(ledger), "needle")
	if err != nil || len(hits) != 2 {
		t.Fatalf("Search failed: hits=%+v err=%v", hits, err)
	}
	problems, err := ValidateLedger(strings.NewReader(ledger))
	if err != nil || len(problems) != 0 {
		t.Fatalf("ValidateLedger failed: problems=%v err=%v", problems, err)
	}
	exportDir := t.TempDir()
	missing, err := ComposeFromLedger(strings.NewReader(ledger), exportDir, []string{"u1"})
	if err != nil || len(missing) != 0 {
		t.Fatalf("ComposeFromLedger failed: missing=%v err=%v", missing, err)
	}
	exported, err := os.ReadFile(filepath.Join(exportDir, "01-u1.patch"))
	if err != nil || len(exported) != len(bigPayload) {
		t.Fatalf("ComposeFromLedger did not write full payload: len=%d err=%v", len(exported), err)
	}
	eq, err := TextEquiv(strings.NewReader(ledger), "u1", "u2")
	if err != nil || eq != "text_identical" {
		t.Fatalf("TextEquiv failed: %q err=%v", eq, err)
	}
	neq, err := EquivLedger(strings.NewReader(ledger), "u1", "u2", 1e-3, 10)
	if err != nil || neq != "bit_identical" {
		t.Fatalf("EquivLedger failed: %q err=%v", neq, err)
	}
}
