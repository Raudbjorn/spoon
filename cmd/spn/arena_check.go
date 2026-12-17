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
		return agentio.NewError(agentio.CodeBadInput, "usage: forks arena-check <repo> <patch>...", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	for _, result := range atlas.ArenaPreflight(context.Background(), args[0], args[1:]) {
		if err := enc.Encode(result); err != nil {
			return 1
		}
	}
	return 0
}
