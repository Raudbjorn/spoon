package main

import (
	"context"
	"encoding/json"
	"io"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doArenaCheck(args []string, stdout, stderr io.Writer) int {
	if len(args) < 2 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks arena <repo> <patch>... [--run <command>]", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	command := ""
	patches := make([]string, 0, len(args)-1)
	for i := 1; i < len(args); i++ {
		if args[i] == "--run" {
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--run requires a command", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			command = args[i+1]
			i++
			continue
		}
		patches = append(patches, args[i])
	}
	if len(patches) == 0 {
		return agentio.NewError(agentio.CodeBadInput, "arena requires at least one patch", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	for _, result := range atlas.Arena(context.Background(), args[0], patches, command) {
		if err := enc.Encode(result); err != nil {
			return 1
		}
	}
	return 0
}
