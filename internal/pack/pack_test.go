package pack

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSplitSections(t *testing.T) {
	src := "---\npriority: 1\n---\nintro line\n# Top\nbody\n## Sub\nsub body\n```\n# not a heading\n```\n## Other\nx\n"
	secs, meta := DefaultConfig().Split("a.md", src)
	if meta.Priority != 1 || len(secs) != 4 {
		t.Fatalf("meta %+v secs %d", meta, len(secs))
	}
	want := []string{"", "Top", "Top > Sub", "Top > Other"}
	for i, s := range secs {
		if s.Heading != want[i] || !s.Pinned {
			t.Fatalf("section %d: %+v", i, s)
		}
	}
	if !strings.Contains(secs[2].Text, "# not a heading") {
		t.Fatal("fenced heading must stay in its section")
	}
	if secs[1].Line != 5 {
		t.Fatalf("line %d", secs[1].Line)
	}
}

func TestPrivateAndCanaryNeverPacked(t *testing.T) {
	root := t.TempDir()
	write(t, root, "keep.md", "# Keep\nalpha beta\n<!-- 3f2a9c1e-1111-4222-8333-444455556666 -->\n<!-- build: 0123456789abcdef01234567 -->\ncanary: deadbeef1234 secret\n")
	write(t, root, "hidden.md", "---\nprivate: never\n---\n# Hidden\nalpha beta\n")
	res, st, err := DefaultConfig().Build(root, "alpha beta", 500, true)
	if err != nil {
		t.Fatal(err)
	}
	out := res.Markdown()
	if strings.Contains(out, "deadbeef") || strings.Contains(out, "3f2a9c1e") || strings.Contains(out, "Hidden") {
		t.Fatalf("leaked into pack: %q", out)
	}
	if st.Canary != 3 || !strings.Contains(out, "alpha beta") {
		t.Fatalf("canary %d out %q", st.Canary, out)
	}
}

func TestBM25Sanity(t *testing.T) {
	cfg := DefaultConfig()
	secs := []Section{
		{Path: "a.md", Heading: "Cats", Text: "cats purr and sleep all day"},
		{Path: "b.md", Heading: "Deploy", Text: "deploy the release and check the health endpoint"},
		{Path: "c.md", Heading: "Misc", Text: "unrelated words about gardens"},
	}
	r := NewIndex(cfg, secs).Rank("how to deploy a release")
	if len(r) != 1 || r[0].ID != 1 {
		t.Fatalf("ranking %+v", r)
	}
}

func TestRRFCombinesSignals(t *testing.T) {
	cfg := DefaultConfig()
	secs := []Section{
		{Path: "x.md", Heading: "", Text: "backup restore drill"},
		{Path: "backup.md", Heading: "Backup", Text: "snapshots hourly backup restore"},
	}
	r := NewIndex(cfg, secs).Rank("backup restore")
	if r[0].ID != 1 {
		t.Fatalf("path and heading signal should lift backup.md: %+v", r)
	}
	want := cfg.WeightBM25/(cfg.RRFK+float64(r[0].BM25Rank)) + cfg.WeightPath/(cfg.RRFK+float64(r[0].PathRank))
	if d := r[0].Score - want; d > 1e-12 || d < -1e-12 {
		t.Fatalf("score %v want %v", r[0].Score, want)
	}
}

func TestFreshnessBreaksTies(t *testing.T) {
	secs := []Section{
		{Path: "old.md", Text: "release checklist items", Mtime: 100},
		{Path: "new.md", Text: "release checklist items", Mtime: 200},
	}
	r := NewIndex(DefaultConfig(), secs).Rank("release checklist")
	if r[0].ID != 1 {
		t.Fatalf("fresher note should win a tie: %+v", r)
	}
}

func TestDedupDropsNearDuplicates(t *testing.T) {
	body := "restore the latest snapshot into a scratch instance and compare the row counts each quarter"
	secs := []Section{
		{Path: "a.md", Text: body},
		{Path: "b.md", Text: body + " today"},
		{Path: "c.md", Text: "completely different restore procedure for caches"},
	}
	res := NewIndex(DefaultConfig(), secs).Pack("restore snapshot", 500, true)
	paths := map[string]bool{}
	for _, it := range res.Items {
		paths[it.Path] = true
	}
	if paths["a.md"] == paths["b.md"] {
		t.Fatalf("exactly one of the duplicates should remain: %v", paths)
	}
	found := false
	for _, d := range res.Dropped {
		found = found || strings.Contains(d.Reason, "duplicate of")
	}
	if !found {
		t.Fatalf("drop reason missing: %+v", res.Dropped)
	}
}

func TestPinnedFirstAndCapped(t *testing.T) {
	cfg := DefaultConfig()
	big := strings.Repeat("rule text for everyone ", 100)
	secs := []Section{
		{Path: "rules/a.md", Text: big, Pinned: true},
		{Path: "n.md", Heading: "Topic", Text: "topic words here"},
	}
	res := NewIndex(cfg, secs).Pack("topic", 100, true)
	if res.Items[0].Path != "rules/a.md" || res.Items[0].Tier == TierFull {
		t.Fatalf("pinned must come first and shrink: %+v", res.Items[0])
	}
	if res.Used > 100 {
		t.Fatalf("used %d", res.Used)
	}
}

func TestBudgetNeverExceeded(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	vocab := strings.Fields("alpha beta gamma delta deploy release backup restore index query cache token budget rule plan note draft")
	words := func(n int) string {
		w := make([]string, n)
		for i := range w {
			w[i] = vocab[rng.Intn(len(vocab))]
		}
		return strings.Join(w, " ")
	}
	for iter := 0; iter < 300; iter++ {
		cfg := DefaultConfig()
		cfg.BytesPerToken = 1 + rng.Float64()*6
		var secs []Section
		for i := 0; i < 1+rng.Intn(30); i++ {
			secs = append(secs, Section{Path: fmt.Sprintf("n%d.md", i), Heading: words(2), Text: "# " + words(2) + "\n" + words(1+rng.Intn(120)), Pinned: rng.Intn(6) == 0, Mtime: int64(rng.Intn(5))})
		}
		budget := 1 + rng.Intn(400)
		res := NewIndex(cfg, secs).Pack(words(1+rng.Intn(6)), budget, rng.Intn(2) == 0)
		if got := cfg.TokensFor(len(res.Markdown())); got > budget || res.Used != got {
			t.Fatalf("iter %d: tokens %d used %d budget %d", iter, got, res.Used, budget)
		}
	}
}

func TestExplainOutput(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.md", "# A\nrelease notes for the deploy\n")
	write(t, root, "b.md", "# B\nrelease notes for the deploy\n")
	write(t, root, "big.md", "# Big\ndeploy "+strings.Repeat("filler words ", 200)+"\n")
	res, _, err := DefaultConfig().Build(root, "deploy release notes", 60, true)
	if err != nil {
		t.Fatal(err)
	}
	ex := res.Explain(10)
	for _, want := range []string{"included:", "bm25=", "rrf=", "dropped:", "duplicate of"} {
		if !strings.Contains(ex, want) {
			t.Fatalf("explain missing %q:\n%s", want, ex)
		}
	}
	if strings.Contains(res.Markdown(), "dropped") {
		t.Fatal("explain must not leak into the pack body")
	}
}

func TestSymlinksRefused(t *testing.T) {
	testutil.NeedsSymlinks(t)
	root, outside := t.TempDir(), t.TempDir()
	write(t, outside, "secret.md", "# Secret\noutside material\n")
	write(t, root, "ok.md", "# Ok\ninside material\n")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "link.md")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if err := os.Symlink(outside, filepath.Join(root, "dir")); err != nil {
		t.Fatal(err)
	}
	res, _, err := DefaultConfig().Build(root, "material", 500, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Markdown(), "outside") {
		t.Fatalf("read through a symlink: %q", res.Markdown())
	}
	refused := 0
	for _, d := range res.Dropped {
		if d.Reason == "symlink refused" {
			refused++
		}
	}
	if refused != 2 {
		t.Fatalf("refused %d: %+v", refused, res.Dropped)
	}
}

func TestRelatedAndPathRefusal(t *testing.T) {
	root := t.TempDir()
	write(t, root, "plans/billing.md", "# Billing\ninvoice worker queue retry\n")
	write(t, root, "plans/other.md", "# Other\ninvoice queue worker backlog\n")
	write(t, root, "notes/ref.md", "# Ref\nsee billing.md for details\n")
	write(t, root, "plans/far.md", "# Far\ngardens and hedges\n")
	cfg := DefaultConfig()
	rel, err := cfg.RelatedTo(root, "plans/billing.md", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(rel) != 2 || rel[0].Path != "notes/ref.md" && rel[0].Path != "plans/other.md" {
		t.Fatalf("related %+v", rel)
	}
	for _, bad := range []string{"../x.md", "/etc/passwd", "a/../../x", ".git/config", "missing.md", ""} {
		if _, err := cfg.RelatedTo(root, bad, 5); err == nil {
			t.Fatalf("%q should be refused", bad)
		}
	}
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
}

func TestTaskFromDiff(t *testing.T) {
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	write(t, repo, "svc/pay.go", "package svc\n")
	gitIn(t, repo, "add", ".")
	gitIn(t, repo, "commit", "-q", "-m", "init")
	write(t, repo, "svc/pay.go", "package svc\n\nfunc ChargeInvoice() {}\n")
	cfg := DefaultConfig()
	task, err := cfg.TaskFromDiff(repo, "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(task, "svc/pay.go") || !strings.Contains(task, "symbol ChargeInvoice") {
		t.Fatalf("task %q", task)
	}
	gitIn(t, repo, "add", ".")
	if task, _ = cfg.TaskFromDiff(repo, "", true); !strings.Contains(task, "ChargeInvoice") {
		t.Fatalf("staged task %q", task)
	}
	gitIn(t, repo, "commit", "-q", "-m", "two")
	if task, _ = cfg.TaskFromDiff(repo, "HEAD~1..HEAD", false); !strings.Contains(task, "ChargeInvoice") {
		t.Fatalf("range task %q", task)
	}
	if _, err := cfg.TaskFromDiff(repo, "--output=x", false); err == nil {
		t.Fatal("option like range must be refused")
	}
}

func TestFreshnessFromGitHistory(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-q", "-b", "main")
	write(t, root, "a.md", "# A\nwords\n")
	gitIn(t, root, "add", ".")
	gitIn(t, root, "commit", "-q", "-m", "one")
	times := DefaultConfig().fileTimes(root)
	if times["a.md"] == 0 {
		t.Fatalf("times %v", times)
	}
}

func TestConfigFromEnv(t *testing.T) {
	env := map[string]string{EnvBytesPerToken: "2.5", EnvBudget: "123", EnvPinDirs: "rules/, plans/", EnvRRFK: "bad", EnvPinShare: "7"}
	c := ConfigFromEnv(func(k string) string { return env[k] })
	if c.BytesPerToken != 2.5 || c.Budget != 123 || c.RRFK != 60 || c.PinShare != 1 || len(c.PinDirs) != 2 || c.PinDirs[1] != "plans/" {
		t.Fatalf("%+v", c)
	}
	if c.TokensFor(5) != 2 || c.TokensFor(6) != 3 || c.ClampBudget(0) != 123 || c.ClampBudget(1<<30) != c.MaxBudget {
		t.Fatal("token math or clamp wrong")
	}
}
