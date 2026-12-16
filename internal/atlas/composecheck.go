package atlas

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// ComposeCheck applies the first patch in a new worktree and checks the second.
// The caller's worktree is not modified. It does not resolve conflicts.
func ComposeCheck(ctx context.Context, repo, first, second string) bool {
	dir, err := os.MkdirTemp("", "spoon-compose-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	add := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "add", "--detach", dir, "HEAD")
	if out, err := add.CombinedOutput(); err != nil {
		_ = out
		return false
	}
	defer exec.CommandContext(ctx, "git", "-C", repo, "worktree", "remove", "--force", dir).Run()
	apply := exec.CommandContext(ctx, "git", "-C", dir, "apply")
	apply.Stdin = strings.NewReader(first)
	if err := apply.Run(); err != nil {
		return false
	}
	return ApplyCheck(ctx, dir, second)
}
