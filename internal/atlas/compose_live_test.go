package atlas

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLedgerComposePreservesPatchPayload(t *testing.T) {
	unit := ChangeUnit{UnitID: "u1", PatchPayload: "full patch", PatchPreview: "preview"}
	var ledger bytes.Buffer
	if err := WriteLedger(&ledger, LedgerMeta{TargetRepo: "owner/repo"}, []Cluster{{HeadSHA: "head", Forks: []string{"owner/fork"}, Units: []ChangeUnit{unit}}}); err != nil {
		t.Fatal(err)
	}
	units, err := ReadUnits(bytes.NewReader(ledger.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(units) != 1 || units[0].PatchPayload != unit.PatchPayload {
		t.Fatalf("patch payload was not preserved: %+v", units)
	}
}

func TestComposeLedgerAgainstCheckout(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = sanitizedGitEnv()
		cmd.Env = append(cmd.Env, "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(args, err, string(out))
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.txt")
	run("commit", "-m", "base")
	unit := ChangeUnit{UnitID: "u1", PatchPayload: "diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-one\n+two\n", FileOps: []FileOp{{Op: OpModify, BasePath: "a.txt", HeadPath: "a.txt"}}}
	out := t.TempDir()
	got, err := ComposeLedger(t.Context(), dir, out, []ChangeUnit{unit}, []string{"u1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "clean" || len(got.PatchFiles) != 1 {
		t.Fatalf("%+v", got)
	}
	content, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "one\n" {
		t.Fatalf("caller checkout changed: %q", content)
	}
}
