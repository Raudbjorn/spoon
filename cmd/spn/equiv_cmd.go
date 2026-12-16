package main

import (
	"fmt"
	"io"
	"os"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doEquiv(args []string, stdout, stderr io.Writer) int {
	if len(args) != 3 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks equiv <ledger> <unit-a> <unit-b>", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	f, err := os.Open(args[0])
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	defer f.Close()
	status, err := atlas.EquivLedger(f, args[1], args[2], 1e-5, 4)
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	_, err = fmt.Fprintln(stdout, status)
	if err != nil {
		return 1
	}
	return 0
}
