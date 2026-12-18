package atlas

import (
	"encoding/json"
	"io"
)

type rpcReq struct {
	ID     any    `json:"id"`
	Method string `json:"method"`
	Params struct {
		Name      string `json:"name"`
		Arguments struct {
			Query string `json:"query"`
		} `json:"arguments"`
	} `json:"params"`
}

// HandleSearch answers tools/call search_features. Other methods get an error
// result. It does not listen on a socket.
func HandleSearch(req, ledger io.Reader) ([]byte, error) {
	var in rpcReq
	if err := json.NewDecoder(req).Decode(&in); err != nil {
		return nil, err
	}
	if in.Method != "tools/call" || in.Params.Name != "search_features" {
		return json.Marshal(map[string]any{"jsonrpc": "2.0", "id": in.ID, "error": map[string]any{"code": -32601, "message": "unsupported"}})
	}
	hits, err := Search(ledger, in.Params.Arguments.Query)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"jsonrpc": "2.0", "id": in.ID, "result": map[string]any{"hits": hits}})
}
