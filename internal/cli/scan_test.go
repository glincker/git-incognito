package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

type contactOut struct {
	Schema    int
	OK        bool
	InGit     bool `json:"in_git"`
	Mode      string
	NextSteps []string `json:"next_steps"`
	Findings  []struct {
		Kind, Path, Commit, Preview, Source string
		Line                                int
		Tracked, Pushed                     bool
	}
}

func runContact(t *testing.T, dir string, want int, args ...string) (contactOut, string) {
	t.Helper()
	code, out, errs := runIn(t, dir, "", append([]string{"scan", "--json"}, args...)...)
	if code != want {
		t.Fatalf("exit %d, want %d: %s %s", code, want, out, errs)
	}
	var rep contactOut
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("bad json %q: %v", out, err)
	}
	return rep, out + errs
}

func TestScanCleanRepoNeedsNoSetup(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "app")
	writeScanFile(t, root, "GEMINI.md", "Run the tests.\n")
	rep, _ := runContact(t, root, 0)
	if rep.Schema != 1 || !rep.OK || !rep.InGit || len(rep.Findings) != 0 || len(rep.NextSteps) == 0 {
		t.Fatalf("unexpected %+v", rep)
	}
}

func TestScanFindsRedactedSecretUntracked(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "app")
	secret := fakeToken("gh"+"p_", 36, 7)
	writeScanFile(t, root, ".claude/settings.local.json", `{"permissions":{"allow":["Bash(curl -H 'x: `+secret+`' https://h.test)"]}}`)
	rep, all := runContact(t, root, 2)
	if len(rep.Findings) != 1 {
		t.Fatalf("want one finding: %+v", rep)
	}
	f := rep.Findings[0]
	if f.Kind != "github-token" || f.Line != 1 || f.Source != "working-tree" || f.Tracked || f.Pushed {
		t.Fatalf("bad finding %+v", f)
	}
	if strings.Contains(all, secret) || strings.Contains(all, secret[:10]) {
		t.Fatal("the secret must never be printed")
	}
	_, text, errs := func() (int, string, string) { return runIn(t, root, "", "scan") }()
	if strings.Contains(text+errs, secret) || !strings.Contains(text, "git incognito link") {
		t.Fatalf("human output wrong: %s %s", text, errs)
	}
}

func TestScanTrackedAndHistoryHit(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "app")
	secret := fakeToken("s"+"k-ant-", 40, 8)
	writeScanFile(t, root, ".windsurfrules", "key = "+secret+"\n")
	commitAll(t, root, "add rules")
	writeScanFile(t, root, ".windsurfrules", "clean now\n")
	commitAll(t, root, "clean")
	rep, all := runContact(t, root, 2)
	if len(rep.Findings) != 1 || rep.Findings[0].Source != "history" || rep.Findings[0].Commit == "" || !rep.Findings[0].Tracked {
		t.Fatalf("want one history finding: %+v", rep)
	}
	if rep.Findings[0].Pushed || strings.Contains(all, secret) {
		t.Fatal("not pushed anywhere, and never print the secret")
	}
	t.Setenv("GITINCOGNITO_SCAN_HISTORY_COMMITS", "1")
	runContact(t, root, 0)
}

func TestScanPathArgAndNonRepo(t *testing.T) {
	testutil.Setup(t)
	dir := t.TempDir()
	secret := fakeToken("gh"+"p_", 36, 9)
	writeScanFile(t, dir, ".cursorrules", "token "+secret+"\n")
	rep, _ := runContact(t, t.TempDir(), 2, dir)
	if rep.InGit || len(rep.Findings) != 1 {
		t.Fatalf("plain folder scan failed: %+v", rep)
	}
	if code, _, _ := runIn(t, dir, "", "scan", filepath.Join(dir, "missing")); code != 1 {
		t.Fatalf("missing dir should exit 1, got %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		t.Fatal("scan must not create a repo")
	}
}
