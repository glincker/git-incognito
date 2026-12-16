package mcp

import (
	"bytes"
	"strings"
	"testing"
)

// FuzzServe feeds raw lines to the JSON-RPC loop. It must answer or ignore
// each line, never panic and never hang.
func FuzzServe(f *testing.F) {
	f.Add(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)
	f.Add(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"notes_read","arguments":{"path":"../x"}}}`)
	f.Add(`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`)
	f.Add(`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`)
	f.Add(`{"jsonrpc":"2.0","id":{},"method":"ping"}`)
	f.Add(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	f.Add("{\"id\":1,\"method\":\"\xff\"}")
	f.Fuzz(func(t *testing.T, line string) {
		s, _ := newTestServer(t, ModeReadOnly, smallLimits())
		var out bytes.Buffer
		if err := s.Serve(strings.NewReader(line+"\n"), &out); err != nil {
			t.Fatal(err)
		}
	})
}
