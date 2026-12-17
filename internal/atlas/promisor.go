package atlas

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// EnsureBare clones url into dir when dir is missing. It uses a partial
// clone so blobs are fetched on demand. A present dir is left alone.
func EnsureBare(ctx context.Context, dir, url string) error {
	if st, err := os.Stat(dir); err == nil && st.IsDir() {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "git", "clone", "--bare", "--filter=blob:none", url, dir)
	cmd.Env = sanitizedGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("clone: %w: %s", err, out)
	}
	return nil
}

// FetchHeads pulls the named commits into a bare cache. A missing object
// is the caller's error; this does not invent a patch.
func FetchHeads(ctx context.Context, repo, remote string, shas []string) error {
	if len(shas) == 0 {
		return nil
	}
	args := []string{"-C", repo, "fetch", "--no-tags", remote}
	args = append(args, shas...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = sanitizedGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("fetch: %w: %s", err, out)
	}
	return nil
}

// LocalDiff runs git diff in a local repo. It does not call GitHub.
func LocalDiff(ctx context.Context, repo, base, head string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "diff", "--find-renames", "--unified=3", base, head)
	cmd.Env = sanitizedGitEnv()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}
