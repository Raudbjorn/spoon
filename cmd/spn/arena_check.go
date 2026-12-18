package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

// doArenaCheck serves both `forks arena` and `forks arena-check`. Without --run
// it is the git apply --check preflight and exits 0 whatever the statuses. With
// --run each candidate runs in its own worktree and the exit code is 1 unless
// every candidate passed.
func doArenaCheck(verb string, args []string, stdout, stderr io.Writer) int {
	usage := "usage: forks " + verb + " <repo> <patch>... [--run <command> [--timeout <duration>]]"
	if len(args) < 2 {
		return agentio.NewError(agentio.CodeBadInput, usage, agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	opts := atlas.ArenaRunOptions{}
	timeoutSet := false
	patches := make([]string, 0, len(args)-1)
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--run", "--timeout":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, args[i]+" requires a value", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			if args[i] == "--run" {
				opts.Command = args[i+1]
			} else {
				d, err := time.ParseDuration(args[i+1])
				if err != nil || d <= 0 {
					return agentio.NewError(agentio.CodeBadInput, "--timeout must be a positive duration such as 10m", agentio.RemediationBadInput("forks", "")).Emit(stderr)
				}
				opts.Timeout, timeoutSet = d, true
			}
			i++
		default:
			patches = append(patches, args[i])
		}
	}
	if len(patches) == 0 {
		return agentio.NewError(agentio.CodeBadInput, verb+" requires at least one patch", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	if timeoutSet && opts.Command == "" {
		return agentio.NewError(agentio.CodeBadInput, "--timeout applies only with --run", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	var results []atlas.ArenaResult
	if opts.Command == "" {
		results = atlas.ArenaPreflight(context.Background(), args[0], patches)
	} else {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		results = atlas.Arena(ctx, args[0], patches, opts)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	allPassed := true
	for _, result := range results {
		if err := enc.Encode(result); err != nil {
			return 1
		}
		allPassed = allPassed && result.Status == "passed"
	}
	if opts.Command != "" && !allPassed {
		return 1
	}
	return 0
}
