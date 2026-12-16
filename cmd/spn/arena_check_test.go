package main

import (
	"bytes"
	"os"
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
	if code := doArenaCheck([]string{dir, patch}, &out, &errOut); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if !strings.Contains(out.String(), `"status":"conflict"`) {
		t.Fatal(out.String())
	}
}
