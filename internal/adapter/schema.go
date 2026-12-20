package adapter

import (
	"encoding/json"
	"sort"
)

// SchemaID is the $id of the generated adapter schema.
const SchemaID = "https://github.com/glincker/git-incognito/adapter.schema.json"

var topDocs = map[string]string{
	"id":     "Unique adapter id. A user adapter with a built-in id replaces the built-in.",
	"name":   "Human readable tool name.",
	"status": "stable adapters run by default. experimental ones need --tool.",
	"doc":    "URL of the tool documentation this adapter follows.",
	"note":   "Short caveat shown to the user.",
}

var targetDocs = map[string]string{
	"source":      "Notes folder to read: prompts, skills, rules, agents or devcontainer. Optional for mode block.",
	"entry":       "Whether each source entry is a file or a dir. Default file.",
	"mode":        "symlink links the entry, file writes a generated file, block edits a managed block in an existing file. Default symlink.",
	"layout":      "each makes one output per entry, merged joins all entries into one file, single is for block mode. Default each.",
	"path":        "Relative output path. Layout each needs {name} or {file} in it. No .. and no backslash.",
	"frontmatter": "Text placed before each generated file. Only for mode file with layout each.",
	"header":      "Text placed at the top of a merged file.",
	"body":        "Text of the managed block. Required for mode block.",
	"max_bytes":   "Size limit of a merged file. Only for layout merged.",
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func enum(list []string) []any {
	out := make([]any, len(list))
	for i, v := range list {
		out[i] = v
	}
	return out
}

type obj = map[string]any

// Schema returns a JSON Schema (draft 2020-12) for adapter files. Key names
// and enums come from the same tables the validator uses.
func Schema() obj {
	top := obj{}
	for _, k := range sortedKeys(topKeys) {
		top[k] = obj{"type": "string", "description": topDocs[k]}
	}
	top["id"].(obj)["pattern"] = idRe.String()
	top["status"].(obj)["enum"] = enum(statuses)
	top["name"].(obj)["minLength"] = 1

	tg := obj{}
	for _, k := range sortedKeys(targetKeys) {
		tg[k] = obj{"type": "string", "description": targetDocs[k]}
	}
	tg["source"].(obj)["enum"] = enum(sortedKeys(sources))
	tg["entry"].(obj)["enum"] = enum(entryKinds)
	tg["mode"].(obj)["enum"] = enum(modes)
	tg["layout"].(obj)["enum"] = enum(layouts)
	tg["path"].(obj)["pattern"] = `^(?![/\\])(?!.*\.\.)(?!.*\\)(?![A-Za-z]:).+$`
	tg["max_bytes"].(obj)["type"] = "integer"
	tg["max_bytes"].(obj)["minimum"] = 1

	isMode := func(m string) obj {
		return obj{"properties": obj{"mode": obj{"const": m}}, "required": []string{"mode"}}
	}
	tpl := obj{"pattern": `\{(name|file)\}`}
	// Mode and layout default to symlink and each, so an absent key counts as the default.
	rules := []any{
		obj{"if": isMode("block"),
			"then": obj{"required": []string{"layout", "body"}, "properties": obj{"layout": obj{"const": "single"}}},
			"else": obj{"required": []string{"source"}}},
		obj{"if": isMode("file"),
			"then": obj{"properties": obj{"layout": obj{"enum": []string{"each", "merged"}}, "entry": obj{"const": "file"}}}},
		obj{"if": obj{"required": []string{"mode"}, "properties": obj{"mode": obj{"enum": []string{"file", "block"}}}},
			"else": obj{"properties": obj{"layout": obj{"const": "each"}}}},
		obj{"if": obj{"required": []string{"layout"}, "properties": obj{"layout": obj{"enum": []string{"merged", "single"}}}},
			"then": obj{"properties": obj{"path": obj{"not": tpl}}},
			"else": obj{"properties": obj{"path": tpl}}},
		obj{"if": obj{"required": []string{"max_bytes"}}, "then": obj{"required": []string{"layout"}, "properties": obj{"layout": obj{"const": "merged"}}}},
		obj{"if": obj{"required": []string{"frontmatter"}},
			"then": obj{"required": []string{"mode"}, "properties": obj{"mode": obj{"const": "file"}, "layout": obj{"const": "each"}}}},
	}
	return obj{
		"$schema":              "https://json-schema.org/draft/2020-12/schema",
		"$id":                  SchemaID,
		"title":                "git-incognito adapter",
		"type":                 "object",
		"additionalProperties": false,
		"required":             []string{"id", "name", "status", "target"},
		"properties": mergeProps(top, obj{"target": obj{
			"type": "array", "minItems": 1,
			"items": obj{
				"type": "object", "additionalProperties": false,
				"required": []string{"path"}, "properties": tg, "allOf": rules,
			},
		}}),
	}
}

func mergeProps(a, b obj) obj {
	for k, v := range b {
		a[k] = v
	}
	return a
}

// SchemaJSON renders Schema as indented JSON.
func SchemaJSON() ([]byte, error) {
	b, err := json.MarshalIndent(Schema(), "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
