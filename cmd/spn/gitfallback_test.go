package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGitFallbackPath(t *testing.T) {
	got := gitFallbackPath(detailOptions{gitFallback: true}, "o/r")
	if !strings.HasSuffix(got, filepath.Join(".cache", "spoon", "repos", "o", "r.git")) && !strings.HasSuffix(got, filepath.Join(".cache", "spoon", "repos", "o/r.git")) {
		t.Fatal(got)
	}
	if gitFallbackPath(detailOptions{gitRepo: "/tmp/x", gitFallback: true}, "o/r") != "/tmp/x" {
		t.Fatal("explicit path must win")
	}
}
