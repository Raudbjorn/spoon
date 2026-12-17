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
func TestArenaRunsCommandInDetachedWorktree(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dir, "a"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a")
	run("commit", "-m", "base")
	patch := filepath.Join(t.TempDir(), "change.patch")
	if err := os.WriteFile(patch, []byte("diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-one\n+two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Arena(t.Context(), dir, []string{patch}, "test \"$(cat a)\" = two")
	if len(got) != 1 || got[0].Status != "passed" {
		t.Fatalf("%+v", got)
	}
	content, err := os.ReadFile(filepath.Join(dir, "a"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "one\n" {
		t.Fatalf("baseline changed: %q", content)
	}
}
