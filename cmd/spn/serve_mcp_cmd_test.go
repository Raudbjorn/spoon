package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeMCP(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "atlas.jsonl")
	if err := os.WriteFile(ledger, []byte(`{"type":"unit","unit_id":"u1","source_fork":"o/f","patch_preview":"turbo"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	request := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_features","arguments":{"query":"turbo"}}}` + "\n")
	var out, diag bytes.Buffer
	if code := doServeMCP([]string{ledger}, request, &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
	if !strings.Contains(out.String(), `"unit_id":"u1"`) {
		t.Fatal(out.String())
	}
}
