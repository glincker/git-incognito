package lint

import (
	"encoding/json"
	"io"
)

// SARIFVersion is the log format version written.
const SARIFVersion = "2.1.0"

const sarifSchema = "https://json.schemastore.org/sarif-2.1.0.json"

type sMsg struct {
	Text string `json:"text"`
}

type sRule struct {
	ID               string         `json:"id"`
	Name             string         `json:"name"`
	ShortDescription sMsg           `json:"shortDescription"`
	FullDescription  sMsg           `json:"fullDescription"`
	Help             sMsg           `json:"help"`
	DefaultConfig    map[string]any `json:"defaultConfiguration"`
}

type sRegion struct {
	StartLine   int `json:"startLine"`
	StartColumn int `json:"startColumn"`
}

type sPhys struct {
	ArtifactLocation map[string]string `json:"artifactLocation"`
	Region           sRegion           `json:"region"`
}

type sLoc struct {
	ID               *int  `json:"id,omitempty"`
	PhysicalLocation sPhys `json:"physicalLocation"`
}

type sResult struct {
	RuleID    string `json:"ruleId"`
	RuleIndex int    `json:"ruleIndex"`
	Level     string `json:"level"`
	Message   sMsg   `json:"message"`
	Locations []sLoc `json:"locations"`
	Related   []sLoc `json:"relatedLocations,omitempty"`
}

func level(sev string) string {
	if sev == SevError {
		return "error"
	}
	return "warning"
}

func physical(path string, line, col int) sLoc {
	return sLoc{PhysicalLocation: sPhys{
		ArtifactLocation: map[string]string{"uri": path, "uriBaseId": "%SRCROOT%"},
		Region:           sRegion{StartLine: line, StartColumn: col},
	}}
}

// WriteSARIF writes a SARIF 2.1.0 log. The fix text goes into the rule help and
// the result message, because a SARIF fix object needs concrete replacements.
func WriteSARIF(w io.Writer, r Report, version string) error {
	idx := map[string]int{}
	srules := make([]sRule, len(rules))
	for i, ru := range rules {
		idx[ru.ID] = i
		srules[i] = sRule{ID: ru.ID, Name: ru.ID, ShortDescription: sMsg{ru.Title}, FullDescription: sMsg{ru.Why},
			Help: sMsg{ru.Fix}, DefaultConfig: map[string]any{"level": level(ru.Severity)}}
	}
	results := []sResult{}
	for _, f := range r.Findings {
		res := sResult{RuleID: f.ID, RuleIndex: idx[f.ID], Level: level(f.Severity),
			Message: sMsg{f.Message + ". Fix: " + f.Fix}, Locations: []sLoc{physical(f.Path, f.Line, f.Column)}}
		for i, l := range f.Related {
			rl := physical(l.Path, l.Line, 1)
			id := i
			rl.ID = &id
			res.Related = append(res.Related, rl)
		}
		results = append(results, res)
	}
	doc := map[string]any{
		"$schema": sarifSchema,
		"version": SARIFVersion,
		"runs": []any{map[string]any{
			"tool": map[string]any{"driver": map[string]any{
				"name": "git-incognito-lint", "version": version, "rules": srules}},
			"results": results,
		}},
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}
