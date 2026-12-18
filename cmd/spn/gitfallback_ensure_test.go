package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEnsureBareIfMissing(t *testing.T) {
	src := t.TempDir()
	cmd := exec.Command("git", "init", "-b", "main")
	cmd.Dir = src
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	cache := filepath.Join(t.TempDir(), "repo.git")
	if err := ensureBareIfMissing(t.Context(), cache, src); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(cache); err != nil || !st.IsDir() {
		t.Fatal(err)
	}
	if err := ensureBareIfMissing(t.Context(), cache, src); err != nil {
		t.Fatal(err)
	}
}
