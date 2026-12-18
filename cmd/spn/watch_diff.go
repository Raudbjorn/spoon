package main

import (
	"encoding/json"
	"io"
	"os"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doWatchDiff(verb string, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks "+verb+" <prev.json> <next.json>", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	prev, err := readTipMap(args[0])
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	next, err := readTipMap(args[1])
	if err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(atlas.DiffWatch(prev, next)); err != nil {
		return 1
	}
	return 0
}

func readTipMap(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var m map[string]string
	err = json.NewDecoder(f).Decode(&m)
	return m, err
}
