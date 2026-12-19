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
	if len(args) < 3 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks port <ledger> --from <backend,...> --to <backend>", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	from, to := "", ""
	for i := 1; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--from":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--from requires a backend list", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			i++
			from = args[i]
		case strings.HasPrefix(arg, "--from="):
			from = strings.TrimPrefix(arg, "--from=")
		case arg == "--to":
			if i+1 >= len(args) {
				return agentio.NewError(agentio.CodeBadInput, "--to requires a backend", agentio.RemediationBadInput("forks", "")).Emit(stderr)
			}
			i++
			to = args[i]
		case strings.HasPrefix(arg, "--to="):
			to = strings.TrimPrefix(arg, "--to=")
		default:
			return agentio.NewError(agentio.CodeBadInput, "unknown argument: "+arg, agentio.RemediationBadInput("forks", "")).Emit(stderr)
		}
	}
	backends := parseBackendList(from)
	to = strings.ToLower(strings.TrimSpace(to))
	if len(backends) == 0 || to == "" {
		return agentio.NewError(agentio.CodeBadInput, "port requires --from with at least one backend and --to", agentio.RemediationBadInput("forks", "")).Emit(stderr)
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
	dossier := atlas.PortingDossier(units, backends, to)
	if err := json.NewEncoder(stdout).Encode(dossier); err != nil {
		return 1
	}
	return 0
}

// parseBackendList splits a comma-separated --from value, trimming spaces,
// lowercasing, dropping empty entries, and deduplicating. An empty entry would
// match every unit whose path names no backend.
func parseBackendList(list string) []string {
	var out []string
	seen := map[string]bool{}
	for _, b := range strings.Split(list, ",") {
		b = strings.ToLower(strings.TrimSpace(b))
		if b == "" || seen[b] {
			continue
		}
		seen[b] = true
		out = append(out, b)
	}
	return out
}
