package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestArenaCheckVerb(t *testing.T) {
	dir := t.TempDir()
	patch := filepath.Join(dir, "x.patch")
	if err := os.WriteFile(patch, []byte("not a patch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := doArenaCheck("arena", []string{dir, patch}, &out, &errOut); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if !strings.Contains(out.String(), `"status":"conflict"`) {
		t.Fatal(out.String())
	}
}

func TestArenaRunExitCode(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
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
	patch := filepath.Join(t.TempDir(), "x.patch")
	if err := os.WriteFile(patch, []byte("diff --git a/a b/a\n--- a/a\n+++ b/a\n@@ -1 +1 @@\n-one\n+two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		command, status string
		code            int
	}{{"true", "passed", 0}, {"false", "failed", 1}} {
		var out, errOut bytes.Buffer
		if code := doArenaCheck("arena", []string{dir, patch, "--run", tc.command, "--timeout", "1m"}, &out, &errOut); code != tc.code {
			t.Fatalf("%s: exit %d, want %d: %s %s", tc.command, code, tc.code, out.String(), errOut.String())
		}
		if !strings.Contains(out.String(), `"status":"`+tc.status+`"`) {
			t.Fatalf("%s: %s", tc.command, out.String())
		}
	}
}

func TestArenaTimeoutRequiresRun(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := doArenaCheck("arena", []string{t.TempDir(), "x.patch", "--timeout", "1m"}, &out, &errOut); code == 0 {
		t.Fatal("expected bad input")
	}
}
