package atlas

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// DriftInput is one anchor comparison. Age is accepted and ignored.
type DriftInput struct {
	DeclarationEdited bool
	SpanCollision     bool
	Missing           bool
	Budget            int
	AgeDays           int
}

// DriftScore is in [0,1] or a non-numeric outcome. Unresolved and out_of_budget
// are not zero.
type DriftScore struct {
	Value   *float64
	Outcome string
}

func ScoreDrift(in DriftInput) DriftScore {
	if in.Budget <= 0 {
		return DriftScore{Outcome: "out_of_budget"}
	}
	if in.Missing {
		return DriftScore{Outcome: "unresolved"}
	}
	if in.SpanCollision {
		return DriftScore{Value: new(0.0), Outcome: "span_collision"}
	}
	if in.DeclarationEdited {
		return DriftScore{Value: new(0.5), Outcome: "declaration_edited"}
	}
	return DriftScore{Value: new(1.0), Outcome: "untouched"}
}

// MergeProbe is a merge-tree result. Unavailable is not clean.
type MergeProbe struct {
	Status ReplayStatus
	Paths  []string
}

// ProbeMerge runs git merge-tree when dir is a repository. An empty dir does
// no git reads. A custom merge driver is not executed; the status is
// unsupported-custom-driver.
func ProbeMerge(ctx context.Context, dir, ours, theirs string) MergeProbe {
	if dir == "" {
		return MergeProbe{Status: ReplayUnavailable}
	}
	if _, err := os.Stat(dir); err != nil {
		return MergeProbe{Status: ReplayUnavailable}
	}
	if hasCustomDriver(ctx, dir) {
		return MergeProbe{Status: ReplayUnsupportedDriver}
	}
	cmd := exec.CommandContext(ctx, "git", "merge-tree", "--write-tree", "--messages", "-z", ours, theirs)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err == nil {
		return MergeProbe{Status: ReplayClean}
	}
	var paths []string
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "CONFLICT") && strings.Contains(line, "Merge conflict in ") {
			paths = append(paths, strings.TrimSpace(strings.TrimPrefix(line, "CONFLICT (content): Merge conflict in ")))
		}
	}
	return MergeProbe{Status: ReplayConflicted, Paths: paths}
}

func hasCustomDriver(ctx context.Context, dir string) bool {
	cmd := exec.CommandContext(ctx, "git", "config", "--local", "--get-regexp", "^merge\\..*\\.driver$")
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	return err == nil && len(out) > 0
}

func gitEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
}
