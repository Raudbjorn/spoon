package atlas

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
)

// mcpLatestProtocol is answered when a client asks for a version this server
// does not know; the client then decides whether to continue.
const mcpLatestProtocol = "2025-06-18"

var mcpProtocols = map[string]bool{"2024-11-05": true, "2025-03-26": true, "2025-06-18": true}

// JSON-RPC error codes used by MCPServer.
const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
)

// MCPServer answers MCP stdio messages for one ledger, one message per line.
type MCPServer struct {
	Name    string
	Version string
	// OpenLedger opens the ledger for each search, so edits between calls are seen.
	OpenLedger func() (io.ReadCloser, error)
}

var searchFeaturesTool = map[string]any{
	"name":        "search_features",
	"description": "Search the atlas ledger's change units by symbol, path or text. Returns matching units as JSON.",
	"inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{"type": "string", "description": "Text to match against unit symbols, paths and previews."},
		},
		"required": []string{"query"},
	},
}

// Handle answers one message. It returns nil when no reply is due: blank
// input and notifications (messages without an id). Malformed input gets a
// JSON-RPC error reply, so a stdio loop can keep serving.
func (s MCPServer) Handle(msg []byte) any {
	trimmed := bytes.TrimSpace(msg)
	if len(trimmed) == 0 {
		return nil
	}
	if !json.Valid(trimmed) {
		return rpcError(nil, rpcParseError, "parse error: malformed JSON")
	}
	var in struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(trimmed, &in); err != nil {
		return rpcError(nil, rpcInvalidRequest, "invalid request: "+err.Error())
	}
	if len(in.ID) == 0 {
		return nil
	}
	id := bytes.TrimSpace(in.ID)
	if !validRPCID(id) {
		return rpcError(nil, rpcInvalidRequest, "invalid request id")
	}
	if in.JSONRPC != "2.0" || in.Method == "" {
		return rpcError(id, rpcInvalidRequest, "invalid request")
	}
	switch in.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(in.Params, &p)
		version := mcpLatestProtocol
		if mcpProtocols[p.ProtocolVersion] {
			version = p.ProtocolVersion
		}
		return rpcResult(id, map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
		})
	case "ping":
		return rpcResult(id, map[string]any{})
	case "tools/list":
		return rpcResult(id, map[string]any{"tools": []any{searchFeaturesTool}})
	case "tools/call":
		return s.callTool(id, in.Params)
	default:
		return rpcError(id, rpcMethodNotFound, "method not found: "+in.Method)
	}
}

func validRPCID(id []byte) bool {
	if len(id) == 0 || bytes.Equal(id, []byte("null")) {
		return false
	}
	var s string
	if json.Unmarshal(id, &s) == nil {
		return true
	}
	var n json.Number
	dec := json.NewDecoder(bytes.NewReader(id))
	dec.UseNumber()
	if err := dec.Decode(&n); err == nil {
		// Reject JSON booleans/objects/arrays/floats and ensure only an integer token matched.
		if strings.ContainsAny(string(n), ".eE") {
			return false
		}
		return id[0] == '-' || (id[0] >= '0' && id[0] <= '9')
	}
	return false
}

func (s MCPServer) callTool(id json.RawMessage, params json.RawMessage) any {
	var p struct {
		Name      string `json:"name"`
		Arguments struct {
			Query string `json:"query"`
		} `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return rpcError(id, rpcInvalidParams, "invalid params: "+err.Error())
	}
	if p.Name != "search_features" {
		return rpcError(id, rpcInvalidParams, "unknown tool: "+p.Name)
	}
	if strings.TrimSpace(p.Arguments.Query) == "" {
		return rpcError(id, rpcInvalidParams, "search_features requires a query")
	}
	hits, err := s.search(p.Arguments.Query)
	if err != nil {
		// Tool failures are results the model can read, not protocol errors.
		return rpcResult(id, map[string]any{
			"content": []any{map[string]any{"type": "text", "text": err.Error()}},
			"isError": true,
		})
	}
	if hits == nil {
		hits = []Hit{}
	}
	text, err := encodeCanonicalJSON(map[string]any{"hits": hits})
	if err != nil {
		return rpcError(id, rpcInvalidParams, err.Error())
	}
	return rpcResult(id, map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": string(text)}},
		"structuredContent": map[string]any{"hits": hits},
		"isError":           false,
	})
}

func (s MCPServer) search(query string) ([]Hit, error) {
	f, err := s.OpenLedger()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return Search(f, query)
}

func rpcResult(id json.RawMessage, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func rpcError(id json.RawMessage, code int, message string) map[string]any {
	var rawID any = id
	if id == nil {
		rawID = nil
	}
	return map[string]any{"jsonrpc": "2.0", "id": rawID, "error": map[string]any{"code": code, "message": message}}
}
