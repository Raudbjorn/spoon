package atlas

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

type ArenaResult struct {
	Patch      string `json:"patch"`
	Status     string `json:"status"`
	Command    string `json:"command,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Output     string `json:"output,omitempty"`
}
func Arena(ctx context.Context, repo string, patches []string, command string) []ArenaResult {
	out := make([]ArenaResult, 0, len(patches))
	for _, patch := range patches {
		result := ArenaResult{Patch: patch, Command: command}
		body, err := os.ReadFile(patch)
		if err != nil {
			result.Status, result.Output = "invalid", err.Error()
			out = append(out, result)
			continue
		}
		work, err := os.MkdirTemp("", "spoon-arena-")
		if err != nil {
			result.Status, result.Output = "invalid", err.Error()
			out = append(out, result)
			continue
		}
		start := time.Now()
		add := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "add", "--detach", work, "HEAD")
		add.Env = sanitizedGitEnv()
		if raw, err := add.CombinedOutput(); err != nil {
			result.Status, result.Output = "invalid", string(raw)
			_ = os.RemoveAll(work)
			out = append(out, result)
			continue
		}
		apply := exec.CommandContext(ctx, "git", "-C", work, "apply", "--index")
		apply.Env = sanitizedGitEnv()
		apply.Stdin = strings.NewReader(string(body))
		if raw, err := apply.CombinedOutput(); err != nil {
			result.Status, result.Output = "conflict", string(raw)
		} else if command == "" {
			result.Status = "clean"
		} else {
			run := exec.CommandContext(ctx, "sh", "-c", command)
			run.Dir, run.Env = work, sanitizedGitEnv()
			if raw, err := run.CombinedOutput(); err != nil {
				result.Status, result.Output = "failed", string(raw)
			} else {
				result.Status, result.Output = "passed", string(raw)
			}
		}
		result.DurationMS = time.Since(start).Milliseconds()
		rm := exec.CommandContext(ctx, "git", "-C", repo, "worktree", "remove", "--force", work)
		rm.Env = sanitizedGitEnv()
		_ = rm.Run()
		_ = os.RemoveAll(work)
		out = append(out, result)
	}
	return out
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
