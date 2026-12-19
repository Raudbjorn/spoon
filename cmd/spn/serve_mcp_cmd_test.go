package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeMCP(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "atlas.jsonl")
	if err := os.WriteFile(ledger, []byte(`{"type":"unit","unit_id":"u1","source_fork":"o/f","patch_preview":"turbo"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	request := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_features","arguments":{"query":"turbo"}}}` + "\n")
	var out, diag bytes.Buffer
	if code := doServeMCP([]string{ledger}, request, &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
	if !strings.Contains(out.String(), `"unit_id":"u1"`) {
		t.Fatal(out.String())
	}
}

// A real MCP client handshakes, lists tools, sends notifications, and may
// send blank or malformed lines; the server must answer each and keep going.
func TestServeMCPSession(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "atlas.jsonl")
	if err := os.WriteFile(ledger, []byte(`{"type":"unit","unit_id":"u1","source_fork":"o/f","patch_preview":"turbo"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	session := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		``,
		`{not json`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_features","arguments":{"query":"turbo"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"nope","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/list"}`,
	}, "\n") + "\n"
	var out, diag bytes.Buffer
	if code := doServeMCP([]string{ledger}, strings.NewReader(session), &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
	var replies []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("reply %q: %v", line, err)
		}
		replies = append(replies, m)
	}
	// One reply per request plus the parse error; none for the notification or blank line.
	if len(replies) != 6 {
		t.Fatalf("got %d replies:\n%s", len(replies), out.String())
	}
	init := replies[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-03-26" || init["capabilities"].(map[string]any)["tools"] == nil {
		t.Fatalf("initialize: %+v", init)
	}
	if code := replies[1]["error"].(map[string]any)["code"]; code != float64(-32700) || replies[1]["id"] != nil {
		t.Fatalf("parse error reply: %+v", replies[1])
	}
	tools := replies[2]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["name"] != "search_features" {
		t.Fatalf("tools/list: %+v", replies[2])
	}
	call := replies[3]["result"].(map[string]any)
	content := call["content"].([]any)[0].(map[string]any)
	if content["type"] != "text" || !strings.Contains(content["text"].(string), `"unit_id":"u1"`) || call["isError"] != false {
		t.Fatalf("tools/call: %+v", call)
	}
	if code := replies[4]["error"].(map[string]any)["code"]; code != float64(-32602) {
		t.Fatalf("unknown tool: %+v", replies[4])
	}
	if code := replies[5]["error"].(map[string]any)["code"]; code != float64(-32601) {
		t.Fatalf("unknown method: %+v", replies[5])
	}
}

func TestServeMCPRejectsInvalidIDNonObjectAndBlankQuery(t *testing.T) {
	ledger := filepath.Join(t.TempDir(), "atlas.jsonl")
	if err := os.WriteFile(ledger, []byte(`{"type":"unit","unit_id":"u1","source_fork":"o/f","touched_symbols":["vec<T>"],"patch_preview":"vec<T>"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	session := strings.Join([]string{
		`[]`,
		`{"jsonrpc":"2.0","id":null,"method":"initialize"}`,
		`{"jsonrpc":"2.0","id":{"bad":1},"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1.5,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":"req-1","method":"tools/call","params":{"name":"search_features","arguments":{"query":"   "}}}`,
		`{"jsonrpc":"2.0","id":"req-2","method":"tools/call","params":{"name":"search_features","arguments":{"query":"vec<T>"}}}`,
	}, "\n") + "\n"
	var out, diag bytes.Buffer
	if code := doServeMCP([]string{ledger}, strings.NewReader(session), &out, &diag); code != 0 {
		t.Fatal(code, diag.String())
	}
	var replies []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("reply %q: %v", line, err)
		}
		replies = append(replies, m)
	}
	if len(replies) != 6 {
		t.Fatalf("got %d replies:\n%s", len(replies), out.String())
	}
	for i := 0; i < 4; i++ {
		if code := replies[i]["error"].(map[string]any)["code"]; code != float64(-32600) || replies[i]["id"] != nil {
			t.Fatalf("reply %d = %+v, want -32600 with nil id", i, replies[i])
		}
	}
	if code := replies[4]["error"].(map[string]any)["code"]; code != float64(-32602) || replies[4]["id"] != "req-1" {
		t.Fatalf("blank query reply = %+v, want -32602", replies[4])
	}
	call := replies[5]["result"].(map[string]any)
	text := call["content"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, `vec<T>`) {
		t.Fatalf("expected unescaped HTML symbol in tool text: %q", text)
	}
}
