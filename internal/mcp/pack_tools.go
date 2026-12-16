package mcp

import (
	"encoding/json"

	"github.com/glincker/git-incognito/internal/pack"
)

// packTools are read-only, so they are offered in every mode. Output is bounded
// by the pack budget (itself capped by GITINCOGNITO_PACK_MAX_BUDGET) and the result cap.
func packTools() []tool {
	return []tool{
		{
			name: "context_pack", title: "Context pack",
			description: "Assemble the smallest relevant slice of the private notes for a task under a token budget. Lexical ranking (BM25, path and freshness signals), duplicates removed, never above the budget. Notes marked private: never and canary lines are excluded.",
			input: obj(map[string]any{"task": str("what you are about to do, in plain words"), "budget": intp("token budget, capped by the server"),
				"explain": map[string]any{"type": "boolean", "description": "include dropped sections and reasons"}}, "task"),
			output: obj(map[string]any{"budget": map[string]any{"type": "integer"}, "used_tokens": map[string]any{"type": "integer"},
				"markdown": str("the pack body"),
				"items": map[string]any{"type": "array", "items": obj(map[string]any{"path": str("relative path"), "heading": str("heading path"),
					"tier": str("full, summary or pointer"), "tokens": map[string]any{"type": "integer"}}, "path", "tier", "tokens")},
				"dropped": map[string]any{"type": "array", "items": obj(map[string]any{"section": str("path and heading"), "reason": str("why it was left out")}, "section", "reason")}},
				"budget", "used_tokens", "markdown", "items"),
			annotations: hints(true, false, true, false),
			call: func(s *Server, raw json.RawMessage) (toolResult, error) {
				var a struct {
					Task    string `json:"task"`
					Budget  int    `json:"budget"`
					Explain bool   `json:"explain"`
				}
				if err := decode(raw, &a); err != nil {
					return toolResult{}, err
				}
				cfg := pack.ConfigFromEnv(nil)
				if a.Task == "" {
					return toolResult{}, uerr("task is required")
				}
				if len(a.Task) > cfg.MaxTaskBytes {
					return toolResult{}, uerr("task is too long (limit %d bytes)", cfg.MaxTaskBytes)
				}
				res, _, err := cfg.Build(s.notes.root, a.Task, a.Budget, a.Explain)
				if err != nil {
					return toolResult{}, uerr("could not build a pack")
				}
				items := make([]map[string]any, 0, len(res.Items))
				for _, it := range res.Items {
					items = append(items, map[string]any{"path": it.Path, "heading": it.Heading, "tier": it.Tier, "tokens": it.Tokens})
				}
				out := map[string]any{"budget": res.Budget, "used_tokens": res.Used, "markdown": res.Markdown(), "items": items}
				if a.Explain {
					d := res.Dropped
					if len(d) > cfg.ExplainMax {
						d = d[:cfg.ExplainMax]
					}
					out["dropped"] = d
				}
				return jsonResult(out), nil
			},
		},
		{
			name: "notes_related", title: "Related notes",
			description: "List notes related to one note: similar text, and notes that mention its file name. Results are capped.",
			input:       obj(map[string]any{"path": str("relative path of the note"), "max_results": intp("lower the result cap")}, "path"),
			output: obj(map[string]any{"path": str("the note asked about"), "related": map[string]any{"type": "array", "items": obj(map[string]any{
				"path": str("relative path"), "score": map[string]any{"type": "number"}, "reason": str("why it is related")}, "path", "score", "reason")}},
				"path", "related"),
			annotations: hints(true, false, true, false),
			call: func(s *Server, raw json.RawMessage) (toolResult, error) {
				var a struct {
					Path string `json:"path"`
					Max  int    `json:"max_results"`
				}
				if err := decode(raw, &a); err != nil {
					return toolResult{}, err
				}
				if len(a.Path) > s.cfg.Limits.MaxPathBytes {
					return toolResult{}, uerr("path is too long")
				}
				max := s.cfg.Limits.MaxResults
				if a.Max > 0 && a.Max < max {
					max = a.Max
				}
				rel, err := pack.ConfigFromEnv(nil).RelatedTo(s.notes.root, a.Path, max)
				if err != nil {
					return toolResult{}, uerr("%s", err.Error())
				}
				if rel == nil {
					rel = []pack.Related{}
				}
				return jsonResult(map[string]any{"path": a.Path, "related": rel}), nil
			},
		},
	}
}
