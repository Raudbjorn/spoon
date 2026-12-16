package main

import (
	"os"
	"path/filepath"
)

func gitFallbackPath(d detailOptions, repo string) string {
	if d.gitRepo != "" || !d.gitFallback || repo == "" {
		return d.gitRepo
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "spoon", "repos", repo+".git")
}
