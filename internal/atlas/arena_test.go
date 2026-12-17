package atlas

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestArenaPreflight(t *testing.T) {
	dir := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("git", "add", "a")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "base")
	cmd.Dir = dir
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	clean := filepath.Join(t.TempDir(), "clean.patch")
	if err := os.WriteFile(clean, []byte("diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-one\n+two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := ArenaPreflight(t.Context(), dir, []string{clean, filepath.Join(t.TempDir(), "missing.patch")})
	if len(got) != 2 || got[0].Status != "clean" || got[1].Status != "invalid" {
		t.Fatalf("%+v", got)
	}
}
