package atlas

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/svnbjrn/spoon/internal/forge"
)

func TestFillMissingPatchesFromGit(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("func Dial() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.go")
	run("commit", "-m", "base")
	base := exec.Command("git", "-C", dir, "rev-parse", "HEAD")
	baseOut, err := base.Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("func Dial() { return }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "a.go")
	run("commit", "-m", "head")
	head := exec.Command("git", "-C", dir, "rev-parse", "HEAD")
	headOut, err := head.Output()
	if err != nil {
		t.Fatal(err)
	}
	got, err := FillMissingPatches(t.Context(), dir, string(bytesTrim(baseOut)), string(bytesTrim(headOut)), []forge.FileDiff{{Path: "a.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Patch == "" || got[0].PatchSource != "local_git" {
		t.Fatalf("%+v", got[0])
	}
}

func bytesTrim(b []byte) string {
	return string(b[:len(b)-1])
}
