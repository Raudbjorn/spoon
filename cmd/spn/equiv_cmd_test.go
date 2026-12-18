package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEquivVerb(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.jsonl")
	body := "{\"type\":\"unit\",\"unit_id\":\"a\",\"numeric_outputs\":[1,2]}\n{\"type\":\"unit\",\"unit_id\":\"b\",\"numeric_outputs\":[1.000001,2]}\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	if code := doEquiv([]string{path, "a", "b"}, &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
	if !strings.Contains(out.String(), "fp_epsilon_equivalent") {
		t.Fatal(out.String())
	}
}
