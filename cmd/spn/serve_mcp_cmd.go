package main

import (
	"bufio"
	"encoding/json"
	"io"
	"os"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

// mcpMaxMessageBytes bounds one JSON-RPC request line on stdin.
const mcpMaxMessageBytes = 8 << 20

func doServeMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks serve-mcp <ledger>", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	ledger := args[0]
	if _, err := os.Stat(ledger); err != nil {
		return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	srv := atlas.MCPServer{
		Name:       "spn",
		Version:    version,
		OpenLedger: func() (io.ReadCloser, error) { return os.Open(ledger) },
	}
	enc := json.NewEncoder(stdout)
	enc.SetEscapeHTML(false)
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 0, 64*1024), mcpMaxMessageBytes)
	for sc.Scan() {
		reply := srv.Handle(sc.Bytes())
		if reply == nil {
			continue
		}
		if err := enc.Encode(reply); err != nil {
			return 1
		}
	}
	if err := sc.Err(); err != nil {
		return agentio.NewError(agentio.CodeBadInput, "reading MCP stdin: "+err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	return 0
}
