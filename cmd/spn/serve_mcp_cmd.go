package main

import (
	"bufio"
	"io"
	"os"

	"github.com/svnbjrn/spoon/internal/agentio"
	"github.com/svnbjrn/spoon/internal/atlas"
)

func doServeMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		return agentio.NewError(agentio.CodeBadInput, "usage: forks serve-mcp <ledger>", agentio.RemediationBadInput("forks", "")).Emit(stderr)
	}
	sc := bufio.NewScanner(stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 8<<20)
	for sc.Scan() {
		f, err := os.Open(args[0])
		if err != nil {
			return agentio.NewError(agentio.CodeBadInput, err.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
		}
		out, callErr := atlas.HandleSearch(bytesReader(sc.Bytes()), f)
		_ = f.Close()
		if callErr != nil {
			return agentio.NewError(agentio.CodeBadInput, callErr.Error(), agentio.RemediationBadInput("forks", "")).Emit(stderr)
		}
		if _, err := stdout.Write(append(out, '\n')); err != nil {
			return 1
		}
	}
	if err := sc.Err(); err != nil {
		return 1
	}
	return 0
}

// bytesReader avoids exposing a mutable buffer to the request decoder.
func bytesReader(p []byte) io.Reader { return &staticReader{p: append([]byte(nil), p...)} }

type staticReader struct{ p []byte }

func (r *staticReader) Read(p []byte) (int, error) {
	if len(r.p) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.p)
	r.p = r.p[n:]
	return n, nil
}
