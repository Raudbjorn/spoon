package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doPort(args []string, stdout, stderr io.Writer) int {
	if len(args) < 5 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks port <ledger> --from <backend,...> --to <backend>", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	from, to := "", ""
	for i := 1; i < len(args); i++ {
		switch args[i] {
		case "--from":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--from requires a backend list", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			i++
			from = args[i]
		case "--to":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--to requires a backend", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			i++
			to = args[i]
		}
	}
	if from == "" || to == "" {
		return agentio.NewError(agentio.CodeBadInput, "port requires --from and --to", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	f, err := os.Open(args[0])
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	defer f.Close()
	units, err := atlas.ReadUnits(f)
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	dossier := atlas.PortingDossier(units, strings.Split(from, ","), to)
	if err := json.NewEncoder(stdout).Encode(dossier); err != nil {
		return 1
	}
	return 0
}
