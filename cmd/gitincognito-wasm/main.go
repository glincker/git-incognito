//go:build js && wasm

// Command gitincognito-wasm exposes the guard scanner to the browser
// playground. Nothing leaves the page: both texts stay in memory.
package main

import (
	"syscall/js"

	"github.com/glincker/git-incognito/internal/guard"
)

// maxBytes keeps a pasted note from freezing the tab.
const maxBytes = 512 * 1024

func check(_ js.Value, args []js.Value) any {
	if len(args) < 2 {
		return map[string]any{"error": "need note and text"}
	}
	note, text := args[0].String(), args[1].String()
	if len(note) > maxBytes || len(text) > maxBytes {
		return map[string]any{"error": "input too large for the playground"}
	}
	ix := guard.BuildFromText(note, guard.ParamsFromEnv())
	s := &guard.Scanner{Idx: ix, Th: guard.ThresholdsFromEnv()}
	found := s.Text(text, guard.TextKindText, "")
	lines := []any{}
	if len(found) > 0 {
		for _, n := range s.MatchLines(text, 3) {
			lines = append(lines, n)
		}
	}
	return map[string]any{"match": len(found) > 0, "detail": firstDetail(found), "lines": lines, "chunks": ix.Len()}
}

func firstDetail(f []guard.Finding) string {
	if len(f) == 0 {
		return ""
	}
	return f[0].Detail
}

func main() {
	js.Global().Set("gitIncognitoCheck", js.FuncOf(check))
	select {}
}
