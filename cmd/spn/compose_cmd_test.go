package main

import (
	"bytes"
	"testing"
)

func TestComposeRejectsUnknownFlag(t *testing.T) {
	var out, diag bytes.Buffer
	if code := doCompose([]string{"ledger.jsonl", "--onto=repo", "--out=dir", "--bogus", "u1"}, &out, &diag); code != 2 {
		t.Fatalf("unknown flag accepted: code=%d out=%s diag=%s", code, out.String(), diag.String())
	}
	if !bytes.Contains(diag.Bytes(), []byte("unknown flag: --bogus")) {
		t.Fatalf("unexpected diagnostic: %s", diag.String())
	}
}
