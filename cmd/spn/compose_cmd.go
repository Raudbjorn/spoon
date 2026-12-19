package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doCompose(args []string, stdout, stderr io.Writer) int {
	if len(args) < 4 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks compose <ledger> --onto <checkout> --out <dir> <unit-id>...", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	ledger, onto, out := args[0], "", ""
	var ids []string
	flagsDone := false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if !flagsDone {
			switch {
			case arg == "--":
				flagsDone = true
				continue
			case arg == "--onto":
				if i+1 >= len(args) {
					return agentio.NewError(agentio.CodeBadInput, "--onto requires a checkout", agentio.RemediationBadInput("forks", "")).Emit(stderr)
				}
				i++
				onto = args[i]
				continue
			case strings.HasPrefix(arg, "--onto="):
				onto = strings.TrimPrefix(arg, "--onto=")
				continue
			case arg == "--out":
				if i+1 >= len(args) {
					return agentio.NewError(agentio.CodeBadInput, "--out requires a directory", agentio.RemediationBadInput("forks", "")).Emit(stderr)
				}
				i++
				out = args[i]
				continue
			case strings.HasPrefix(arg, "--out="):
				out = strings.TrimPrefix(arg, "--out=")
				continue
			case strings.HasPrefix(arg, "-"):
				return agentio.NewError(agentio.CodeBadInput, "unknown flag: "+arg, agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
		}
		ids = append(ids, arg)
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
