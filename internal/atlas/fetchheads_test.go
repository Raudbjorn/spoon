package atlas

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFetchHeadsThenDiff(t *testing.T) {
	ctx := context.Background()
	src := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return string(out)
	}
	git(src, "init", "-b", "main")
	if err := os.WriteFile(filepath.Join(src, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(src, "add", "a.txt")
	git(src, "commit", "-m", "base")
	base := strings.TrimSpace(git(src, "rev-parse", "HEAD"))
	cache := filepath.Join(t.TempDir(), "repo.git")
	if err := EnsureBare(ctx, cache, src); err != nil {
		t.Fatal(err)
	}
	fork := t.TempDir()
	git(fork, "clone", src, ".")
	if err := os.WriteFile(filepath.Join(fork, "a.txt"), []byte("fork\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(fork, "add", "a.txt")
	git(fork, "commit", "-m", "fork")
	head := strings.TrimSpace(git(fork, "rev-parse", "HEAD"))
	if err := FetchHeads(ctx, cache, fork, []string{head}); err != nil {
		t.Fatal(err)
	}
	diff, err := LocalDiff(ctx, cache, base, head)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(diff, "+fork") {
		t.Fatalf("%s", diff)
	}
}
