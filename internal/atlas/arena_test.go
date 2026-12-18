package atlas

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
func arenaRepo(t *testing.T) string {
	t.Helper()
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
	return dir
}

func arenaPatch(t *testing.T) string {
	t.Helper()
	patch := filepath.Join(t.TempDir(), "change.patch")
	if err := os.WriteFile(patch, []byte("diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-one\n+two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return patch
}

// assertNoArenaWorktrees fails if a candidate worktree is still registered.
func assertNoArenaWorktrees(t *testing.T, repo string) {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain")
	cmd.Env = sanitizedGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	if n := strings.Count(string(out), "worktree "); n != 1 {
		t.Fatalf("want only the main worktree, got %d:\n%s", n, out)
	}
}

func TestArenaRunsCommandInDetachedWorktree(t *testing.T) {
	dir := arenaRepo(t)
	got := Arena(t.Context(), dir, []string{arenaPatch(t)}, ArenaRunOptions{Command: "test \"$(cat a)\" = two"})
	if len(got) != 1 || got[0].Status != "passed" || got[0].CleanupError != "" {
		t.Fatalf("%+v", got)
	}
	content, err := os.ReadFile(filepath.Join(dir, "a"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "one\n" {
		t.Fatalf("baseline changed: %q", content)
	}
	assertNoArenaWorktrees(t, dir)
}

func TestArenaCommandDoesNotInheritCredentials(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "sentinel-not-a-secret")
	t.Setenv("VOYAGE_API_KEY", "sentinel-not-a-secret")
	dir := arenaRepo(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory to compare against")
	}
	cmd := `test -z "$GITHUB_TOKEN" && test -z "$VOYAGE_API_KEY" && test -n "$PATH" && test "$HOME" != "` + home + `"`
	got := Arena(t.Context(), dir, []string{arenaPatch(t)}, ArenaRunOptions{Command: cmd})
	if len(got) != 1 || got[0].Status != "passed" {
		t.Fatalf("command saw the caller's environment: %+v", got)
	}
}

func TestArenaCommandTimeoutCleansUp(t *testing.T) {
	dir := arenaRepo(t)
	got := Arena(t.Context(), dir, []string{arenaPatch(t)}, ArenaRunOptions{Command: "sleep 30", Timeout: 200 * time.Millisecond})
	if len(got) != 1 || got[0].Status != "timeout" || got[0].CleanupError != "" {
		t.Fatalf("%+v", got)
	}
	assertNoArenaWorktrees(t, dir)
}

func TestArenaCanceledContextStopsAndCleansUp(t *testing.T) {
	dir := arenaRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	got := Arena(ctx, dir, []string{arenaPatch(t), arenaPatch(t)}, ArenaRunOptions{Command: "true"})
	if len(got) != 2 || got[0].Status != "canceled" || got[1].Status != "canceled" {
		t.Fatalf("%+v", got)
	}
	assertNoArenaWorktrees(t, dir)
}

func TestArenaCommandOutputKeepsTail(t *testing.T) {
	dir := arenaRepo(t)
	cmd := `i=0; while [ $i -lt 2000 ]; do echo "line $i"; i=$((i+1)); done; echo LAST; exit 1`
	got := Arena(t.Context(), dir, []string{arenaPatch(t)}, ArenaRunOptions{Command: cmd, OutputCap: 256})
	if len(got) != 1 || got[0].Status != "failed" {
		t.Fatalf("%+v", got)
	}
	out := got[0].Output
	if !strings.HasPrefix(out, "[spoon: output truncated to last 256 bytes]") || !strings.HasSuffix(out, "LAST\n") || len(out) > 256+64 {
		t.Fatalf("output not capped to its tail (%d bytes): %q", len(out), out)
	}
}

func TestTailBufferBoundsMemory(t *testing.T) {
	tb := &tailBuffer{limit: 4}
	for _, chunk := range []string{"ab", "cdef", "0123456789", "xy"} {
		if _, err := tb.Write([]byte(chunk)); err != nil {
			t.Fatal(err)
		}
		if len(tb.buf) > tb.limit {
			t.Fatalf("buffer grew to %d", len(tb.buf))
		}
	}
	if string(tb.buf) != "89xy" || !tb.dropped {
		t.Fatalf("got %q dropped=%v", tb.buf, tb.dropped)
	}
}

func TestArenaFailedRemoveFallsBackToPrune(t *testing.T) {
	dir := arenaRepo(t)
	// Deleting the worktree's .git link makes `git worktree remove` fail.
	got := Arena(t.Context(), dir, []string{arenaPatch(t)}, ArenaRunOptions{Command: "rm -f .git"})
	if len(got) != 1 || got[0].Status != "passed" || got[0].CleanupError != "" {
		t.Fatalf("%+v", got)
	}
	assertNoArenaWorktrees(t, dir)
}

// A timed-out `sh -c` must not leave its background children running: the
// whole process group is killed, so Wait returns well before the sleeps end.
func TestArenaTimeoutKillsProcessGroup(t *testing.T) {
	repo := arenaRepo(t)
	start := time.Now()
	got := Arena(t.Context(), repo, []string{arenaPatch(t)}, ArenaRunOptions{Command: "sleep 30 & sleep 30; wait", Timeout: 200 * time.Millisecond})
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("killed command held its pipes for %s", elapsed)
	}
	if len(got) != 1 || got[0].Status != "timeout" {
		t.Fatalf("%+v", got)
	}
	assertNoArenaWorktrees(t, repo)
}
