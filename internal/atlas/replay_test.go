package atlas

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestProbeMergeDisjointCommitIsClean(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = dir
		c.Env = gitEnv()
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.go")
	run("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "base")
	base := stringsTrim(t, dir, "rev-parse", "HEAD")
	run("checkout", "-b", "feature")
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package p\nfunc Other() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "b.go")
	run("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "feature")
	feature := stringsTrim(t, dir, "rev-parse", "HEAD")
	if got := ProbeMerge(t.Context(), dir, base, feature); got.Status != ReplayClean {
		t.Fatalf("%+v", got)
	}
}
