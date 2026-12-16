package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWatchDiffVerb(t *testing.T) {
	dir := t.TempDir()
	prev := filepath.Join(dir, "prev.json")
	next := filepath.Join(dir, "next.json")
	if err := os.WriteFile(prev, []byte(`{"o/a":"1","o/b":"2"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte(`{"o/a":"9","o/c":"3"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := runForksWith([]string{"watch-diff", prev, next}, &out, &errOut); code != 0 {
		t.Fatal(code, errOut.String())
	}
	if !strings.Contains(out.String(), `"moved":["o/a"]`) || !strings.Contains(out.String(), `"added":["o/c"]`) || !strings.Contains(out.String(), `"gone":["o/b"]`) {
		t.Fatal(out.String())
	}
}
