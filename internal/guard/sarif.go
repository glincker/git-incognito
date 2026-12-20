package guard

import (
	"encoding/json"
	"io"
)

// SARIFVersion is the log format version written.
const SARIFVersion = "2.1.0"

const sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"

// sarifNoPath stands in for findings that have no file, such as a commit
// message, because code scanning wants one location per result.
const sarifNoPath = "commit-message"

type sarifRule struct {
	id, title, help string
}

var sarifRules = []sarifRule{
	{KindNotesPath, "Private notes folder in a commit", "Remove the path from the commit. Notes belong in .incognito/, which is never tracked."},
	{KindBlockedPath, "Path on the guard block list", "Move the file out of the shared repo or remove the entry with guard block rm."},
	{KindManagedPath, "Managed link target in a commit", "This file is managed by git-incognito. Unstage it."},
	{KindLocalSettings, "Per-machine agent file in a commit", "Unstage it with git rm --cached and rotate any secret it held. To accept it on purpose, use guard baseline."},
	{KindFingerprint, "Text copied from private notes", "Remove the copied text, or accept it with an inline gi:allow marker that names a reason."},
	{KindWord, "Block word in a commit", "Remove the word, or change the guard words list."},
	{KindSecret, "Secret in an added line", "Remove the secret and rotate it."},
	{KindCanary, "Canary marker from a private note", "The marker comes from a private note. Remove the text that carried it."},
}

// WriteSARIF writes a SARIF 2.1.0 log of a guard report. Results carry
// positions and the finding id, never note text, and the id doubles as a
// partial fingerprint so code scanning can track an alert across runs.
func WriteSARIF(w io.Writer, rep Report, version string) error {
	idx := map[string]int{}
	rules := make([]map[string]any, len(sarifRules))
	for i, r := range sarifRules {
		idx[r.id] = i
		rules[i] = map[string]any{
			"id": r.id, "name": r.id,
			"shortDescription":     map[string]string{"text": r.title},
			"help":                 map[string]string{"text": r.help},
			"defaultConfiguration": map[string]string{"level": "error"},
		}
	}
	results := []any{}
	for _, f := range rep.Findings {
		uri, region := f.Path, map[string]int{"startLine": 1}
		if uri == "" {
			uri = sarifNoPath
		}
		if len(f.Lines) > 0 {
			region = map[string]int{"startLine": f.Lines[0].Start, "endLine": f.Lines[0].End}
		}
		msg := f.Detail
		if f.Kind == KindWord {
			msg = "a configured block word appears in the added text"
		}
		res := map[string]any{
			"ruleId":    f.Kind,
			"ruleIndex": idx[f.Kind],
			"level":     "error",
			"message":   map[string]string{"text": msg},
			"locations": []any{map[string]any{"physicalLocation": map[string]any{
				"artifactLocation": map[string]string{"uri": uri, "uriBaseId": "%SRCROOT%"},
				"region":           region,
			}}},
		}
		if f.ID != "" {
			res["partialFingerprints"] = map[string]string{"incognitoFindingId/v1": f.ID}
		}
		results = append(results, res)
	}
	doc := map[string]any{
		"$schema": sarifSchema,
		"version": SARIFVersion,
		"runs": []any{map[string]any{
			"tool":    map[string]any{"driver": map[string]any{"name": "git-incognito", "version": version, "rules": rules}},
			"results": results,
		}},
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}
