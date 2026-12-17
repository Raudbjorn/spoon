package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPVerb(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "a.jsonl")
	if err := os.WriteFile(ledger, []byte("{\"type\":\"unit\",\"unit_id\":\"u1\",\"patch_preview\":\"turbo\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_features","arguments":{"query":"turbo"}}}`)
	var out, errOut bytes.Buffer
	if code := doMCP([]string{ledger}, req, &out, &errOut); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if !strings.Contains(out.String(), `"unit_id":"u1"`) {
		t.Fatal(out.String())
	}
}
