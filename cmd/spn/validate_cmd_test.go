package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateVerb(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.jsonl")
	body := `{"type":"meta","census":{"forks_discovered":1}}
{"type":"fork_cluster","cluster_id":"cl_1","fork_count":1}
`
	if err := os.WriteFile(good, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := doValidate([]string{good}, &out, &diag); code != 0 {
		t.Fatal(code, out.String(), diag.String())
	}
	bad := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(bad, []byte(`{"type":"gap","source_fork":"","stage":"","reason":"comparison unavailable"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	diag.Reset()
	if code := doValidate([]string{bad}, &out, &diag); code != 1 {
		t.Fatal(code, out.String())
	}
}
