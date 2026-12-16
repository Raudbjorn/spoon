package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/svnbjrn/spoon/internal/atlas"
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

func ensureBareIfMissing(ctx context.Context, path, url string) error {
	if path == "" || url == "" {
		return nil
	}
	if st, err := os.Stat(path); err == nil && st.IsDir() {
		return nil
	}
	return atlas.EnsureBare(ctx, path, url)
}
