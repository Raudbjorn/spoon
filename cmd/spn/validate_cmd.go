package main

import (
	"encoding/json"
	"io"
	"os"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doValidate(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks validate <ledger>", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	f, err := os.Open(args[0])
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	defer f.Close()
	problems, err := atlas.ValidateLedger(f)
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	for _, p := range problems {
		if err := enc.Encode(map[string]any{"violation": p}); err != nil {
			return 1
		}
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}
