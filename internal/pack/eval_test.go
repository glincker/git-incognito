package pack

import "testing"

func TestEvalFixtures(t *testing.T) {
	rep, err := DefaultConfig().Eval("testdata/eval", 800)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("recall@%d=%.3f pack_recall=%.3f mean_tokens=%.1f all=%d reduction=%.3f", rep.K, rep.MeanRecallAtK, rep.MeanPackRecall, rep.MeanTokens, rep.AllNotesTokens, rep.TokenReduction)
	for _, r := range rep.Rows {
		t.Logf("%.2f %.2f %4d %s", r.RecallAtK, r.PackRecall, r.Tokens, r.Task)
	}
	if rep.Queries != 12 {
		t.Fatalf("queries %d", rep.Queries)
	}
	if rep.MeanPackRecall < 0.85 {
		t.Fatalf("pack recall %.2f below the fixture floor", rep.MeanPackRecall)
	}
	if rep.TokenReduction < 0.6 {
		t.Fatalf("token reduction %.2f below the fixture floor", rep.TokenReduction)
	}
	for _, r := range rep.Rows {
		if r.Tokens > rep.Budget {
			t.Fatalf("row over budget: %d", r.Tokens)
		}
	}
}
