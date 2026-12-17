package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExportPatchesVerb(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(ledger, []byte("{\"type\":\"unit\",\"unit_id\":\"u1\",\"patch_preview\":\"patch-a\\n\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "patches")
	if code := runForksWith([]string{"export-patches", ledger, out, "u1"}, &nopWriter{}, &nopWriter{}); code != 0 {
		t.Fatal(code)
	}
	got, err := os.ReadFile(filepath.Join(out, "01-u1.patch"))
	if err != nil || string(got) != "patch-a\n" {
		t.Fatalf("%v %q", err, got)
	}
}

type nopWriter struct{}

func (nopWriter) Write(p []byte) (int, error) { return len(p), nil }
