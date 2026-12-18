package atlas

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// worktreeCleanupTimeout bounds detaching a temporary worktree. Cleanup uses
// its own context so a cancelled or timed-out caller still detaches it.
const worktreeCleanupTimeout = 30 * time.Second

// addDetachedWorktree checks out repo's HEAD into the empty directory work.
func addDetachedWorktree(ctx context.Context, repo, work string) error {
	add := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "add", "--detach", work, "HEAD")
	add.Env = sanitizedGitEnv()
	if out, err := add.CombinedOutput(); err != nil {
		return fmt.Errorf("worktree add: %w: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// removeWorktree detaches work from repo and deletes it. When `git worktree
// remove` fails it deletes the directory and prunes, so no stale entry stays
// under the caller's .git/worktrees. It returns an error only when the entry
// could not be cleaned up.
func removeWorktree(repo, work string) error {
	ctx, cancel := context.WithTimeout(context.Background(), worktreeCleanupTimeout)
	defer cancel()
	rm := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "remove", "--force", work)
	rm.Env = sanitizedGitEnv()
	rmOut, rmErr := rm.CombinedOutput()
	if rmErr == nil {
		return nil
	}
	if err := os.RemoveAll(work); err != nil {
		return fmt.Errorf("worktree remove: %v: %s; delete %s: %w", rmErr, bytes.TrimSpace(rmOut), work, err)
	}
	prune := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "prune")
	prune.Env = sanitizedGitEnv()
	if out, err := prune.CombinedOutput(); err != nil {
		return fmt.Errorf("worktree remove: %v: %s; prune: %w: %s", rmErr, bytes.TrimSpace(rmOut), err, bytes.TrimSpace(out))
	}
	return nil
}
