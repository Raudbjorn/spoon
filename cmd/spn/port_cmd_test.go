package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortCommand(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "atlas.jsonl")
	body := `{"type":"unit","unit_id":"u1","file_ops":[{"path":"ggml-cuda/a.cu","op":"modify"}],"patch_preview":"x"}` + "\n"
	if err := os.WriteFile(ledger, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := doPort([]string{ledger, "--from", "cuda", "--to", "sycl"}, &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
	if !strings.Contains(out.String(), `"to":"sycl"`) {
		t.Fatal(out.String())
	}
}

func TestParseBackendList(t *testing.T) {
	got := parseBackendList(" cuda, ,metal,,")
	if strings.Join(got, "|") != "cuda|metal" {
		t.Fatalf("%q", got)
	}
}

// A trailing comma used to add an empty backend that matched every unit
// whose path names no backend.
func TestPortIgnoresEmptyBackendEntries(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "atlas.jsonl")
	body := `{"type":"unit","unit_id":"docs","file_ops":[{"path":"docs/readme.md","op":"modify"}],"patch_preview":"x"}` + "\n" +
		`{"type":"unit","unit_id":"metal","file_ops":[{"path":"ggml-metal/a.m","op":"modify"}],"patch_preview":"x"}` + "\n"
	if err := os.WriteFile(ledger, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := doPort([]string{ledger, "--from", "cuda, metal,", "--to", "sycl"}, &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
	if strings.Contains(out.String(), `"unit_id":"docs"`) || !strings.Contains(out.String(), `"unit_id":"metal"`) {
		t.Fatal(out.String())
	}
	out.Reset()
	if code := doPort([]string{ledger, "--from", " , ", "--to", "sycl"}, &out, &diag); code != 2 {
		t.Fatalf("empty backend list: code %d out %s", code, out.String())
	}
	out.Reset()
	diag.Reset()
	if code := doPort([]string{ledger, "--from=METAL, metal", "--to=SYCL"}, &out, &diag); code != 0 {
		t.Fatalf("= form failed: code %d diag %s", code, diag.String())
	}
	if !strings.Contains(out.String(), `"from":["metal"]`) || !strings.Contains(out.String(), `"to":"sycl"`) {
		t.Fatalf("normalized dossier unexpected: %s", out.String())
	}
	out.Reset()
	diag.Reset()
	if code := doPort([]string{ledger, "--from=metal", "--to=sycl", "--bogus"}, &out, &diag); code != 2 {
		t.Fatalf("unknown flag accepted: code %d out %s", code, out.String())
	}
}
