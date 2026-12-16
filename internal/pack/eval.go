package pack

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// EvalQuery is one labelled task: the notes a good pack should contain.
type EvalQuery struct {
	Task   string   `json:"task"`
	Expect []string `json:"expect"`
}

type EvalRow struct {
	Task       string  `json:"task"`
	RecallAtK  float64 `json:"recall_at_k"`
	PackRecall float64 `json:"pack_recall"`
	Tokens     int     `json:"tokens"`
}

type EvalReport struct {
	Schema         int       `json:"schema"`
	Queries        int       `json:"queries"`
	K              int       `json:"k"`
	Budget         int       `json:"budget"`
	MeanRecallAtK  float64   `json:"mean_recall_at_k"`
	MeanPackRecall float64   `json:"mean_pack_recall"`
	MeanTokens     float64   `json:"mean_tokens"`
	AllNotesTokens int       `json:"all_notes_tokens"`
	TokenReduction float64   `json:"token_reduction"`
	Rows           []EvalRow `json:"rows"`
}

const maxFixtureBytes = 1 << 20

// Eval runs the labelled queries in dir/queries.json against dir/notes. Recall
// at k counts expected notes among the files of the top k ranked sections;
// pack recall counts them among the packed items at the budget.
func (c Config) Eval(dir string, budget int) (EvalReport, error) {
	raw, err := readCapped(filepath.Join(dir, "queries.json"))
	if err != nil {
		return EvalReport{}, errors.New("fixtures need a queries.json file")
	}
	var qs []EvalQuery
	if err := json.Unmarshal(raw, &qs); err != nil || len(qs) == 0 {
		return EvalReport{}, errors.New("queries.json must be a non-empty list of {task, expect}")
	}
	secs, _, err := c.Load(filepath.Join(dir, "notes"))
	if err != nil {
		return EvalReport{}, err
	}
	ix := NewIndex(c, secs)
	budget = c.ClampBudget(budget)
	rep := EvalReport{Schema: 1, Queries: len(qs), K: c.EvalK, Budget: budget, Rows: []EvalRow{}}
	for _, s := range secs {
		rep.AllNotesTokens += c.TokensFor(len(s.Text))
	}
	for _, q := range qs {
		top := map[string]bool{}
		for i, sc := range ix.Rank(q.Task) {
			if i >= c.EvalK {
				break
			}
			top[secs[sc.ID].Path] = true
		}
		res := ix.Pack(q.Task, budget, false)
		in := map[string]bool{}
		for _, it := range res.Items {
			in[it.Path] = true
		}
		var hitK, hitP int
		for _, e := range q.Expect {
			if top[e] {
				hitK++
			}
			if in[e] {
				hitP++
			}
		}
		n := float64(max(len(q.Expect), 1))
		row := EvalRow{Task: q.Task, RecallAtK: float64(hitK) / n, PackRecall: float64(hitP) / n, Tokens: res.Used}
		rep.Rows = append(rep.Rows, row)
		rep.MeanRecallAtK += row.RecallAtK
		rep.MeanPackRecall += row.PackRecall
		rep.MeanTokens += float64(row.Tokens)
	}
	n := float64(len(qs))
	rep.MeanRecallAtK, rep.MeanPackRecall, rep.MeanTokens = rep.MeanRecallAtK/n, rep.MeanPackRecall/n, rep.MeanTokens/n
	if rep.AllNotesTokens > 0 {
		rep.TokenReduction = 1 - rep.MeanTokens/float64(rep.AllNotesTokens)
	}
	return rep, nil
}

func readCapped(p string) ([]byte, error) {
	b, err := os.ReadFile(p)
	if err != nil || len(b) > maxFixtureBytes {
		return nil, errors.New("unreadable")
	}
	return b, nil
}
