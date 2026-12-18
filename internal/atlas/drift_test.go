package atlas

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBudgetZeroDoesNoScoring(t *testing.T) {
	got := ScoreDrift(DriftInput{Budget: 0, DeclarationEdited: true, AgeDays: 900})
	if got.Outcome != "out_of_budget" || got.Value != nil {
		t.Fatalf("%+v", got)
	}
}

func TestUnresolvedIsNotZero(t *testing.T) {
	got := ScoreDrift(DriftInput{Budget: 1, Missing: true})
	if got.Outcome != "unresolved" || got.Value != nil {
		t.Fatalf("%+v", got)
	}
}

func TestOlderUntouchedOutranksNewerCollision(t *testing.T) {
	old := ScoreDrift(DriftInput{Budget: 1, AgeDays: 400})
	newer := ScoreDrift(DriftInput{Budget: 1, SpanCollision: true, AgeDays: 1})
	if old.Value == nil || newer.Value == nil || *old.Value <= *newer.Value {
		t.Fatalf("old %+v newer %+v", old, newer)
	}
}

func TestNoRepoIsUnavailable(t *testing.T) {
	got := ProbeMerge(t.Context(), "", "a", "b")
	if got.Status != ReplayUnavailable {
		t.Fatal(got.Status)
	}
}

func TestAddAddConflictsDespiteNoSharedBasePath(t *testing.T) {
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
	run("init")
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("old.go", "package p\n")
	run("add", "old.go")
	run("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "base")
	base := stringsTrim(t, dir, "rev-parse", "--abbrev-ref", "HEAD")
	run("checkout", "-b", "ours")
	write("new.go", "package p\nfunc Ours() {}\n")
	run("add", "new.go")
	run("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "ours")
	run("checkout", "-b", "theirs", base)
	write("new.go", "package p\nfunc Theirs() {}\n")
	run("add", "new.go")
	run("-c", "user.email=t@example.com", "-c", "user.name=t", "commit", "-m", "theirs")
	ours := stringsTrim(t, dir, "rev-parse", "ours")
	theirs := stringsTrim(t, dir, "rev-parse", "theirs")
	got := ProbeMerge(t.Context(), dir, ours, theirs)
	if got.Status != ReplayConflicted || len(got.Paths) != 1 || got.Paths[0] != "new.go" {
		t.Fatalf("status %s paths %v", got.Status, got.Paths)
	}
}

func stringsTrim(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	c.Env = gitEnv()
	out, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out[:len(out)-1])
}
