package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearchLedgerVerb(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "a.jsonl")
	body := "{\"type\":\"unit\",\"unit_id\":\"u1\",\"source_fork\":\"o/a\",\"file_ops\":[{\"head_path\":\"ggml/a.c\"}],\"patch_preview\":\"turboquant\"}\n"
	if err := os.WriteFile(ledger, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := runForksWith([]string{"search", ledger, "turboquant"}, &out, &errOut); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if !strings.Contains(out.String(), "\"unit_id\":\"u1\"") {
		t.Fatal(out.String())
	}
}
