package main

import (
	"context"
	"encoding/json"
	"io"
	"os"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doCompose(args []string, stdout, stderr io.Writer) int {
	if len(args) < 4 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks compose <ledger> --onto <checkout> --out <dir> <unit-id>...", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	ledger, onto, out := args[0], "", ""
	var ids []string
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--onto":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--onto requires a checkout", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			i++
			onto = args[i]
		case "--out":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--out requires a directory", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			i++
			out = args[i]
		default:
			ids = append(ids, args[i])
		}
	}
	if onto == "" || out == "" || len(ids) == 0 {
		return agentio.NewError(agentio.CodeBadInput, "compose requires --onto, --out, and unit ids", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	f, err := os.Open(ledger)
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	defer f.Close()
	units, err := atlas.ReadUnits(f)
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	result, err := atlas.ComposeLedger(context.Background(), onto, out, units, ids)
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	if err := json.NewEncoder(stdout).Encode(result); err != nil {
		return 1
	}
	if result.Status != "clean" {
		return 1
	}
	return 0
}
