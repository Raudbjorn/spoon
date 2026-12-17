package atlas

import (
	"strings"
	"testing"
)

func TestHandleSearch(t *testing.T) {
	req := `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"search_features","arguments":{"query":"turbo"}}}`
	ledger := `{"type":"unit","unit_id":"u1","source_fork":"o/a","patch_preview":"turboquant"}` + "\n"
	out, err := HandleSearch(strings.NewReader(req), strings.NewReader(ledger))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"unit_id":"u1"`) || !strings.Contains(string(out), `"id":7`) {
		t.Fatal(string(out))
	}
}
