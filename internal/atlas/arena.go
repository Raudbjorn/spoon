package atlas

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	// DefaultArenaTimeout bounds one --run candidate when the caller sets none.
	DefaultArenaTimeout = 10 * time.Minute
	// DefaultArenaOutputCap is how many trailing bytes of command output a result keeps.
	DefaultArenaOutputCap = 64 << 10
	// arenaCleanupTimeout bounds worktree removal, which runs even after cancellation.
	arenaCleanupTimeout = 30 * time.Second
	// arenaWaitDelay bounds how long Wait keeps reading pipes after the command is killed.
	arenaWaitDelay = 5 * time.Second
)

type ArenaResult struct {
	Patch        string `json:"patch"`
	Status       string `json:"status"`
	Command      string `json:"command,omitempty"`
	DurationMS   int64  `json:"duration_ms,omitempty"`
	Output       string `json:"output,omitempty"`
	CleanupError string `json:"cleanup_error,omitempty"`
}

// ArenaRunOptions configures Arena. Command runs through sh -c inside the
// candidate worktree; an empty Command only applies the patch there.
type ArenaRunOptions struct {
	Command   string
	Timeout   time.Duration // per candidate; <= 0 uses DefaultArenaTimeout
	OutputCap int           // trailing output bytes kept; <= 0 uses DefaultArenaOutputCap
}

// Arena applies each patch in its own detached worktree of repo's HEAD and,
// when opts.Command is set, runs it there. The patch is untrusted fork content,
// so the command gets only PATH plus a throwaway HOME and TMPDIR: credentials
// in the caller's environment are not inherited. This is not a sandbox; the
// command still runs with the caller's filesystem and network access.
//
// Statuses: invalid (patch unreadable or no worktree), conflict (apply failed),
// clean (applied, no command), passed, failed, timeout, canceled. Cancelling ctx
// stops after the current candidate's cleanup.
func Arena(ctx context.Context, repo string, patches []string, opts ArenaRunOptions) []ArenaResult {
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultArenaTimeout
	}
	if opts.OutputCap <= 0 {
		opts.OutputCap = DefaultArenaOutputCap
	}
	out := make([]ArenaResult, 0, len(patches))
	for _, patch := range patches {
		if ctx.Err() != nil {
			out = append(out, ArenaResult{Patch: patch, Command: opts.Command, Status: "canceled"})
			continue
		}
		out = append(out, arenaCandidate(ctx, repo, patch, opts))
	}
	return out
}

func arenaCandidate(ctx context.Context, repo, patch string, opts ArenaRunOptions) (result ArenaResult) {
	result = ArenaResult{Patch: patch, Command: opts.Command}
	body, err := os.ReadFile(patch)
	if err != nil {
		result.Status, result.Output = "invalid", err.Error()
		return result
	}
	work, err := os.MkdirTemp("", "spoon-arena-")
	if err != nil {
		result.Status, result.Output = "invalid", err.Error()
		return result
	}
	start := time.Now()
	add := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "add", "--detach", work, "HEAD")
	add.Env = sanitizedGitEnv()
	if raw, err := add.CombinedOutput(); err != nil {
		result.Status, result.Output = cancelledOr(ctx, "invalid"), string(raw)
		if cerr := removeArenaWorktree(repo, work); cerr != nil {
			result.CleanupError = cerr.Error()
		}
		return result
	}
	// Named result: the deferred cleanup error and duration must reach the caller.
	defer func() {
		result.DurationMS = time.Since(start).Milliseconds()
		if cerr := removeArenaWorktree(repo, work); cerr != nil {
			result.CleanupError = cerr.Error()
		}
	}()
	apply := exec.CommandContext(ctx, "git", "-C", work, "apply", "--index")
	apply.Env = sanitizedGitEnv()
	apply.Stdin = strings.NewReader(string(body))
	if raw, err := apply.CombinedOutput(); err != nil {
		result.Status, result.Output = cancelledOr(ctx, "conflict"), string(raw)
		return result
	}
	if opts.Command == "" {
		result.Status = "clean"
		return result
	}
	result.Status, result.Output = runArenaCommand(ctx, work, opts)
	return result
}

func runArenaCommand(ctx context.Context, work string, opts ArenaRunOptions) (status, output string) {
	home, err := os.MkdirTemp("", "spoon-arena-home-")
	if err != nil {
		return "invalid", err.Error()
	}
	defer os.RemoveAll(home)
	runCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()
	tail := &tailBuffer{limit: opts.OutputCap}
	run := exec.CommandContext(runCtx, "sh", "-c", opts.Command)
	run.Dir = work
	run.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home}
	run.Stdout, run.Stderr = tail, tail
	run.WaitDelay = arenaWaitDelay
	err = run.Run()
	switch {
	case ctx.Err() != nil:
		return "canceled", tail.String()
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return "timeout", tail.String() + fmt.Sprintf("\n[spoon: command exceeded %s]\n", opts.Timeout)
	case err != nil:
		return "failed", tail.String()
	default:
		return "passed", tail.String()
	}
}

func cancelledOr(ctx context.Context, status string) string {
	if ctx.Err() != nil {
		return "canceled"
	}
	return status
}

// removeArenaWorktree unregisters and deletes a candidate worktree. It uses its
// own bounded context so a cancelled run still cleans up, and falls back to
// prune so a failed remove does not leave a stale .git/worktrees entry.
func removeArenaWorktree(repo, work string) error {
	ctx, cancel := context.WithTimeout(context.Background(), arenaCleanupTimeout)
	defer cancel()
	rm := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "remove", "--force", work)
	rm.Env = sanitizedGitEnv()
	raw, rmErr := rm.CombinedOutput()
	if err := os.RemoveAll(work); err != nil {
		return fmt.Errorf("remove %s: %w", work, err)
	}
	if rmErr == nil {
		return nil
	}
	prune := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "prune")
	prune.Env = sanitizedGitEnv()
	if pruneRaw, err := prune.CombinedOutput(); err != nil {
		return fmt.Errorf("worktree remove: %v: %s; worktree prune: %w: %s", rmErr, strings.TrimSpace(string(raw)), err, strings.TrimSpace(string(pruneRaw)))
	}
	return nil
}

// tailBuffer keeps the last limit bytes written to it.
type tailBuffer struct {
	limit   int
	buf     []byte
	dropped bool
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > t.limit {
		p = p[len(p)-t.limit:]
		t.dropped = true
	}
	// len(p) <= limit here, so over never exceeds len(t.buf).
	if over := len(t.buf) + len(p) - t.limit; over > 0 {
		copy(t.buf, t.buf[over:])
		t.buf = t.buf[:len(t.buf)-over]
		t.dropped = true
	}
	t.buf = append(t.buf, p...)
	return n, nil
}

func (t *tailBuffer) String() string {
	if !t.dropped {
		return string(t.buf)
	}
	return fmt.Sprintf("[spoon: output truncated to last %d bytes]\n", t.limit) + string(t.buf)
}

// ArenaPreflight checks candidate patches independently against a baseline.
// It deliberately stops before build or benchmark execution.
func ArenaPreflight(ctx context.Context, repo string, patches []string) []ArenaResult {
	out := make([]ArenaResult, 0, len(patches))
	for _, path := range patches {
		body, err := os.ReadFile(path)
		status := "invalid"
		if err == nil {
			if ApplyCheck(ctx, repo, string(body)) {
				status = "clean"
			} else {
				status = "conflict"
			}
		}
		out = append(out, ArenaResult{Patch: path, Status: status})
	}
	return out
}
