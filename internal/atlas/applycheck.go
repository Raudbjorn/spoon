package atlas

import (
	"context"
	"os/exec"
	"strings"
)

// ApplyCheck reports whether git apply --check accepts the patch.
// It does not modify the worktree and does not compile or benchmark.
func ApplyCheck(ctx context.Context, repo, patch string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", repo, "apply", "--check")
	cmd.Env = sanitizedGitEnv()
	cmd.Stdin = strings.NewReader(patch)
	return cmd.Run() == nil
}
