package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplayRejectsRepeatedPaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "001"), 0700); err != nil {
		t.Fatal(err)
	}
	block := "diff --git a/x b/x\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b\n"
	if err := os.WriteFile(filepath.Join(dir, "001", "public.diff"), []byte(block+block), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := replay(dir, strings.NewReader("id\tfork\tbase\thead\tsplit\tfiles\n001\tx\ta\tb\tdev\ta\n"))
	if err == nil || !strings.Contains(err.Error(), "repeated path") {
		t.Fatal(err)
	}
}
