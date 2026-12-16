package incognito_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/cli"
	"github.com/glincker/git-incognito/internal/testutil"
	"github.com/glincker/git-incognito/pkg/incognito"
)

// secretNote is long and varied enough to produce several fingerprint chunks.
var secretNote = func() string {
	var b strings.Builder
	for i := 1; i <= 24; i++ {
		fmt.Fprintf(&b, "Step %d of the orchid migration: move shard %d behind balancer %d, then drain pool %d before the board meeting on day %d.\n", i, i*7, i*13, i*3, i*5)
	}
	return b.String()
}()

func runCLI(t *testing.T, cwd string, args ...string) {
	t.Helper()
	var o, e bytes.Buffer
	if code := cli.RunIn(cwd, args, &o, &e); code != 0 {
		t.Fatalf("%v: %d %s %s", args, code, o.String(), e.String())
	}
}

// linkedProject returns an SDK project whose private layer holds one note.
func linkedProject(t *testing.T) *incognito.Project {
	t.Helper()
	home := testutil.Setup(t)
	remote := testutil.BareRemote(t)
	dir := testutil.Project(t, "demo")
	runCLI(t, dir, "init", "--remote", remote)
	runCLI(t, dir, "link")
	notes := filepath.Join(dir, ".incognito", "plans")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(notes, "rollout.md"), []byte("# Orchid rollout\n\n"+secretNote), 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := incognito.Open(dir, incognito.WithHome(home))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpenRejectsBadPaths(t *testing.T) {
	if _, err := incognito.Open(""); !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("empty: %v", err)
	}
	if _, err := incognito.Open(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("missing: %v", err)
	}
}

func TestUnlinkedAndNotGit(t *testing.T) {
	home := testutil.Setup(t)
	ctx := context.Background()
	plain, _ := incognito.Open(t.TempDir(), incognito.WithHome(home))
	if _, err := plain.CheckStaged(ctx); !errors.Is(err, incognito.ErrNotGitRepo) {
		t.Fatalf("want ErrNotGitRepo, got %v", err)
	}
	repo, _ := incognito.Open(testutil.Project(t, "bare"), incognito.WithHome(home))
	if _, err := repo.Status(ctx); !errors.Is(err, incognito.ErrNotLinked) {
		t.Fatalf("want ErrNotLinked, got %v", err)
	}
	if _, err := repo.Pack(ctx, "anything", 0); !errors.Is(err, incognito.ErrNotLinked) {
		t.Fatalf("pack: want ErrNotLinked, got %v", err)
	}
}

func TestCancelledContext(t *testing.T) {
	p := linkedProject(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Status(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
}

func TestCheckText(t *testing.T) {
	p := linkedProject(t)
	ctx := context.Background()
	if _, err := p.Index(ctx); err != nil {
		t.Fatal(err)
	}
	clean, err := p.CheckText(ctx, "fix the typo in the readme", incognito.KindCommitMsg)
	if err != nil || !clean.OK || len(clean.Findings) != 0 {
		t.Fatalf("clean text: %+v %v", clean, err)
	}
	leak, err := p.CheckText(ctx, "Notes: "+secretNote, incognito.KindPRBody)
	if err != nil {
		t.Fatal(err)
	}
	if leak.OK || len(leak.Findings) == 0 || leak.Findings[0].Kind != "fingerprint" {
		t.Fatalf("leak not found: %+v", leak)
	}
	for _, f := range leak.Findings {
		if strings.Contains(f.Detail, "orchid") {
			t.Fatalf("finding echoes note text: %q", f.Detail)
		}
	}
	if _, err := p.CheckText(ctx, "x", "nope"); !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("bad kind: %v", err)
	}
}

func TestCheckStagedAndRange(t *testing.T) {
	p := linkedProject(t)
	ctx := context.Background()
	rep, err := p.CheckStaged(ctx)
	if err != nil || !rep.OK || rep.Mode != "staged" {
		t.Fatalf("staged: %+v %v", rep, err)
	}
	if _, err := p.CheckRange(ctx, "-bad", "HEAD"); !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("range: %v", err)
	}
	r, err := p.CheckRange(ctx, "HEAD", "HEAD")
	if err != nil || !r.OK || r.Mode != "range" {
		t.Fatalf("range: %+v %v", r, err)
	}
}

func TestScan(t *testing.T) {
	p := linkedProject(t)
	ctx := context.Background()
	clean, err := p.Scan(ctx, incognito.ScanOptions{})
	if err != nil || !clean.OK {
		t.Fatalf("clean scan: %+v %v", clean, err)
	}
	key := "AKIA" + "IOSFODNN7EXAMPLE"
	if err := os.WriteFile(filepath.Join(p.Root(), "CLAUDE.md"), []byte("aws key "+key+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := p.Scan(ctx, incognito.ScanOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.OK || len(rep.Findings) == 0 || rep.FilesScanned == 0 {
		t.Fatalf("secret not found: %+v", rep)
	}
	for _, f := range rep.Findings {
		if strings.Contains(f.Preview, key) {
			t.Fatalf("preview leaks the secret: %q", f.Preview)
		}
	}
	if _, err := p.Scan(ctx, incognito.ScanOptions{Staged: true, History: true}); !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("exclusive flags: %v", err)
	}
	if _, err := p.Scan(ctx, incognito.ScanOptions{Paths: []string{"--x"}}); !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("bad path: %v", err)
	}
}

func TestStatus(t *testing.T) {
	p := linkedProject(t)
	st, err := p.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Name != "demo" || !st.Linked || !st.Dirty {
		t.Fatalf("status: %+v", st)
	}
}

func TestPack(t *testing.T) {
	p := linkedProject(t)
	pk, err := p.Pack(context.Background(), "orchid migration cutover", 2000)
	if err != nil {
		t.Fatal(err)
	}
	if len(pk.Items) == 0 || pk.UsedTokens > pk.Budget || !strings.Contains(pk.Markdown(), "orchid") {
		t.Fatalf("pack: %+v", pk)
	}
	if _, err := p.Pack(context.Background(), "  ", 0); !errors.Is(err, incognito.ErrInvalidInput) {
		t.Fatalf("empty task: %v", err)
	}
}

func TestIndexAndReindex(t *testing.T) {
	p := linkedProject(t)
	ctx := context.Background()
	a, err := p.Index(ctx)
	if err != nil || a.Project != "demo" || a.Fingerprints == 0 || a.Notes < 1 {
		t.Fatalf("index: %+v %v", a, err)
	}
	b, err := p.Reindex(ctx)
	if err != nil || b.Fingerprints == 0 || !b.Keyed {
		t.Fatalf("reindex: %+v %v", b, err)
	}
}
