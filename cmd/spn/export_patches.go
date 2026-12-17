package main

import (
	"os"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doExportPatches(args []string, stderr interface{ Write([]byte) (int, error) }) int {
	if len(args) < 3 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks export-patches <ledger> <dir> <unit-id>...", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	f, err := os.Open(args[0])
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	defer f.Close()
	missing, err := atlas.ComposeFromLedger(f, args[1], args[2:])
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	if len(missing) > 0 {
		return agentio.NewError(agentio.CodeBadInput, "missing unit: "+missing[0], agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	return 0
}
