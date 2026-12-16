package cli_test

import (
	"encoding/json"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func fakeToken(prefix string, n int, seed int64) string {
	const b62 = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	r := rand.New(rand.NewSource(seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = b62[r.Intn(len(b62))]
	}
	return prefix + string(b)
}

func writeScanFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, root, msg string) {
	t.Helper()
	testutil.Git(t, root, "add", "-A")
	testutil.Git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
}

type scanOut struct {
	Schema   int
	OK       bool
	Mode     string
	Findings []struct {
		Kind, Severity, Path, Commit, Preview, Fix string
		Line                                       int
	}
}

func runScan(t *testing.T, root string, want int, args ...string) (scanOut, string) {
	t.Helper()
	code, out, errs := runIn(t, root, "", append([]string{"guard", "scan", "--json"}, args...)...)
	if code != want {
		t.Fatalf("exit %d, want %d: %s %s", code, want, out, errs)
	}
	var rep scanOut
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("bad json %q: %v", out, err)
	}
	return rep, out + errs
}

func TestGuardScanAgentFiles(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "app")
	secret := fakeToken("gh"+"p_", 36, 1)
	writeScanFile(t, root, ".claude/settings.local.json", `{"permissions":{"allow":["Bash(git status)","Bash(curl -H 'x: `+secret+`' https://h.test)"]}}`)
	rep, all := runScan(t, root, 2)
	if rep.Schema != 1 || rep.OK || len(rep.Findings) != 1 {
		t.Fatalf("unexpected report %+v", rep)
	}
	f := rep.Findings[0]
	if f.Kind != "github-token" || f.Path != ".claude/settings.local.json" || f.Line != 1 || f.Severity != "error" {
		t.Fatalf("bad finding %+v", f)
	}
	if !strings.HasPrefix(f.Preview, secret[:4]) || !strings.Contains(f.Fix, "git incognito adopt") {
		t.Fatalf("bad preview or fix %+v", f)
	}
	if strings.Contains(all, secret) || strings.Contains(all, secret[:10]) {
		t.Fatal("the secret must never be printed")
	}
	before, _ := os.ReadFile(filepath.Join(root, ".claude/settings.local.json"))
	runScan(t, root, 2)
	after, _ := os.ReadFile(filepath.Join(root, ".claude/settings.local.json"))
	if string(before) != string(after) {
		t.Fatal("scan must not write files")
	}
}

func TestGuardScanCleanAndWarnings(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "app")
	writeScanFile(t, root, "AGENTS.md", "Run the tests before you commit. The auth token comes from the environment.\n")
	rep, _ := runScan(t, root, 0)
	if !rep.OK || len(rep.Findings) != 0 {
		t.Fatalf("expected clean, got %+v", rep)
	}
	writeScanFile(t, root, ".claude/settings.json", "{\"permissions\":{\"allow\":[\n\"Bash\",\n\"Bash(curl:*)\"]}}")
	rep, _ = runScan(t, root, 0)
	if !rep.OK || len(rep.Findings) != 2 || rep.Findings[0].Severity != "warn" {
		t.Fatalf("broad rules must warn without failing: %+v", rep)
	}
}

func TestGuardScanHistoryAndStaged(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "app")
	secret := fakeToken("s"+"k-ant-", 40, 2)
	writeScanFile(t, root, "CLAUDE.md", "notes\nkey = "+secret+"\n")
	commitAll(t, root, "add notes")
	sha := testutil.Git(t, root, "rev-parse", "--short=12", "HEAD")
	writeScanFile(t, root, "CLAUDE.md", "notes\n")
	commitAll(t, root, "drop key")

	rep, _ := runScan(t, root, 0)
	if !rep.OK {
		t.Fatalf("HEAD is clean, got %+v", rep)
	}
	rep, all := runScan(t, root, 2, "--history")
	if len(rep.Findings) != 1 || rep.Findings[0].Commit != sha || rep.Findings[0].Path != "CLAUDE.md" || rep.Findings[0].Line != 2 {
		t.Fatalf("history finding wrong: %+v (want commit %s)", rep.Findings, sha)
	}
	if strings.Contains(all, secret) || strings.Contains(all, secret[:10]) {
		t.Fatal("history output leaked the secret")
	}

	staged := fakeToken("AI"+"za", 35, 3)
	writeScanFile(t, root, ".cursorrules", "use "+staged+"\n")
	writeScanFile(t, root, "other.txt", fakeToken("gh"+"p_", 36, 4))
	testutil.Git(t, root, "add", "-A")
	rep, all = runScan(t, root, 2, "--staged")
	if len(rep.Findings) != 1 || rep.Findings[0].Path != ".cursorrules" || rep.Mode != "staged" {
		t.Fatalf("staged scan wrong: %+v", rep)
	}
	if strings.Contains(all, staged) {
		t.Fatal("staged output leaked the secret")
	}
}

func TestGuardScanPathsAndFlags(t *testing.T) {
	testutil.Setup(t)
	root := testutil.Project(t, "app")
	writeScanFile(t, root, "docs/extra.md", "pw: "+"postgres://app:"+fakeToken("", 14, 5)+"@db.test/x\n")
	rep, _ := runScan(t, root, 0)
	if len(rep.Findings) != 0 {
		t.Fatalf("files outside the agent list are not scanned by default: %+v", rep)
	}
	rep, _ = runScan(t, root, 2, "--paths", "docs")
	if len(rep.Findings) != 1 || rep.Findings[0].Kind != "url-password" {
		t.Fatalf("--paths scan wrong: %+v", rep)
	}
	if _, _, errs := runIn(t, root, "", "guard", "scan", "--staged", "--history"); !strings.Contains(errs, "not both") {
		t.Fatalf("expected a flag conflict, got %q", errs)
	}
}
