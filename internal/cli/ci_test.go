package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
	"gopkg.in/yaml.v3"
)

const ciWorkflowRel = ".github/workflows/incognito-guard.yml"

// hasDash reports an en or em dash, which the project forbids in output.
func hasDash(s string) bool {
	return strings.ContainsRune(s, 0x2013) || strings.ContainsRune(s, 0x2014)
}

func ciCommit(t *testing.T, repo, rel, body, msg string) {
	t.Helper()
	p := filepath.Join(repo, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, repo, "add", "-f", rel)
	testutil.Git(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
}

func ciHead(t *testing.T, repo string) string {
	t.Helper()
	return strings.TrimSpace(testutil.Git(t, repo, "rev-parse", "HEAD"))
}

func TestCIInitPrintsValidWorkflow(t *testing.T) {
	testutil.Setup(t)
	repo := testutil.Project(t, "p")
	code, out := run(t, repo, "ci", "init", "--tag", "v0.4.0")
	if code != 0 {
		t.Fatal(out)
	}
	var wf struct {
		Name string         `yaml:"name"`
		On   map[string]any `yaml:"on"`
	}
	if err := yaml.Unmarshal([]byte(out), &wf); err != nil {
		t.Fatalf("not valid yaml: %v\n%s", err, out)
	}
	if _, ok := wf.On["pull_request"]; !ok {
		t.Fatal("no pull_request trigger")
	}
	if _, ok := wf.On["push"]; !ok {
		t.Fatal("no push trigger")
	}
	if !strings.Contains(out, "glincker/git-incognito@v0.4.0") || hasDash(out) {
		t.Fatalf("bad pin or dash:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(repo, ciWorkflowRel)); err == nil {
		t.Fatal("print mode wrote a file")
	}
}

func TestCIInitWriteRefusesOverwrite(t *testing.T) {
	testutil.Setup(t)
	repo := testutil.Project(t, "p")
	if code, out := run(t, repo, "ci", "init", "--write", "--tag", "v0.4.0"); code != 0 {
		t.Fatal(out)
	}
	if err := os.WriteFile(filepath.Join(repo, ciWorkflowRel), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, repo, "ci", "init", "--write")
	if code == 0 || !strings.Contains(out, "already exists") {
		t.Fatalf("want refusal, got %d %s", code, out)
	}
	b, _ := os.ReadFile(filepath.Join(repo, ciWorkflowRel))
	if string(b) != "mine\n" {
		t.Fatal("existing file was changed")
	}
	if code, _ := run(t, repo, "ci", "init", "--provider", "gitlab"); code == 0 {
		t.Fatal("unknown provider accepted")
	}
	if code, _ := run(t, repo, "ci", "init", "--tag", "v1; rm -rf"); code == 0 {
		t.Fatal("unsafe tag accepted")
	}
}

func TestCICheckCatchesLeaksWithoutIndex(t *testing.T) {
	testutil.Setup(t)
	repo := testutil.Project(t, "p")
	base := ciHead(t, repo)
	ciCommit(t, repo, "ok.txt", "plain text\n", "add ok")
	if code, out := run(t, repo, "ci", "check", "--range", base+".."+ciHead(t, repo)); code != 0 {
		t.Fatalf("clean range failed: %s", out)
	}

	pol := "schema = 1\n[guard]\nblock = [\"scratch/**\"]\nwords = [\"codename-falcon\"]\n"
	ciCommit(t, repo, ".github/incognito-ci.toml", pol, "add policy")
	mid := ciHead(t, repo)

	token := "ghp_" + strings.Repeat("A1", 18)
	cases := []struct{ name, rel, body, msg, kind string }{
		{"secret", "cfg.txt", "token = " + token + "\n", "add cfg", "secret"},
		{"canary", "notes.md", "hello\n<!-- build: 0123456789abcdef01234567 -->\n", "add notes", "canary-marker"},
		{"notes path", ".incognito/n.md", "x\n", "add n", "notes-path"},
		{"blocked glob", "scratch/a.txt", "x\n", "add a", "blocked-path"},
		{"block word", "doc.txt", "about Codename-Falcon\n", "add doc", "block-word"},
		{"word in message", "m.txt", "fine\n", "mention codename-falcon", "block-word"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.Git(t, repo, "reset", "-q", "--hard", mid)
			ciCommit(t, repo, tc.rel, tc.body, tc.msg)
			code, out := run(t, repo, "--json", "ci", "check", "--range", mid+".."+ciHead(t, repo))
			if code != 2 {
				t.Fatalf("want exit 2, got %d: %s", code, out)
			}
			var rep struct {
				OK       bool `json:"ok"`
				Findings []struct {
					Kind string `json:"kind"`
				} `json:"findings"`
			}
			if err := json.Unmarshal([]byte(out), &rep); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			found := false
			for _, f := range rep.Findings {
				found = found || f.Kind == tc.kind
			}
			if rep.OK || !found {
				t.Fatalf("want a %s finding: %s", tc.kind, out)
			}
			if strings.Contains(out, token) {
				t.Fatal("report leaked the secret value")
			}
		})
	}
}

func TestCICheckWordsFromEnvAndNeedsRange(t *testing.T) {
	testutil.Setup(t)
	t.Setenv("GITINCOGNITO_CI_WORDS", "project-nightjar, other")
	repo := testutil.Project(t, "p")
	base := ciHead(t, repo)
	ciCommit(t, repo, "a.txt", "see Project-Nightjar\n", "add a")
	if code, out := run(t, repo, "ci", "check", "--range", base+".."+ciHead(t, repo)); code != 2 {
		t.Fatalf("want 2, got %d %s", code, out)
	}
	if code, _ := run(t, repo, "ci", "check"); code == 0 {
		t.Fatal("missing --range accepted")
	}
}
