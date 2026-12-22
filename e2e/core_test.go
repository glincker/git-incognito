package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type doctorCheck struct {
	Project string `json:"project"`
	Name    string `json:"name"`
	Level   string `json:"level"`
	Detail  string `json:"detail"`
}

type statusRow struct {
	Name   string `json:"name"`
	Linked bool   `json:"linked"`
	Dirty  bool   `json:"dirty"`
	Ahead  int    `json:"ahead"`
	Behind int    `json:"behind"`
}

func hasLine(body, want string) bool {
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) == want {
			return true
		}
	}
	return false
}

func mcpServe(t *testing.T, env []string, dir string, lines ...string) []map[string]any {
	t.Helper()
	input := strings.Join(lines, "\n") + "\n"
	code, stdout, stderr := runProcess(t, env, dir, cliBin, input, "mcp", "serve")
	if code != 0 {
		t.Fatalf("mcp serve exited %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(stdout), "\n") {
		if line == "" {
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("mcp stdout is not protocol JSON: %q: %v", line, err)
		}
		out = append(out, msg)
	}
	return out
}

func TestCorePrivateLifecycle(t *testing.T) {
	env := newEnv(t)
	proj := newProject(t, env.env)
	remote := initLinked(t, env.env, proj, true)

	if !exists(filepath.Join(proj, ".incognito", ".git")) {
		t.Fatal("link did not create the .incognito worktree")
	}
	if got := readFile(t, filepath.Join(proj, ".git", "info", "exclude")); !hasLine(got, ".incognito/") {
		t.Fatalf(".incognito/ missing from info/exclude:\n%s", got)
	}
	if got := readFile(t, filepath.Join(proj, "CLAUDE.local.md")); !strings.Contains(got, "gitincognitor:start") {
		t.Fatalf("link did not write the pointer block:\n%s", got)
	}
	if out := mustGit(t, env.env, proj, "status", "--porcelain"); out != "" {
		t.Fatalf("project not clean after link:\n%s", out)
	}

	writeFile(t, filepath.Join(proj, ".incognito", "rules", "private.md"), privateRuleBody)
	mustCLI(t, env.env, proj, "sync")

	branches := mustGit(t, env.env, remote, "branch", "--list", "proj/hello-project")
	if !strings.Contains(branches, "proj/hello-project") {
		t.Fatalf("notes branch missing on remote: %q", branches)
	}
	tree := mustGit(t, env.env, remote, "ls-tree", "-r", "--name-only", "proj/hello-project")
	if !strings.Contains(tree, "rules/private.md") {
		t.Fatalf("private note missing from pushed tree:\n%s", tree)
	}
	rows := parseJSON[[]statusRow](t, mustCLI(t, env.env, proj, "status", "--json"))
	if len(rows) != 1 || rows[0].Name != "hello-project" || !rows[0].Linked || rows[0].Dirty || rows[0].Ahead != 0 {
		t.Fatalf("unexpected status after sync: %+v", rows)
	}

	// MCP exposes the same note to agents without involving the project repo.
	res := mcpServe(t, env.env, proj,
		`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"notes_read","arguments":{"path":"rules/private.md"}}}`,
	)
	if len(res) < 2 {
		t.Fatalf("unexpected MCP responses: %+v", res)
	}
	read := res[1]["result"].(map[string]any)["structuredContent"].(map[string]any)
	if got := read["content"]; got != privateRuleBody {
		t.Fatalf("notes_read content = %q, want %q", got, privateRuleBody)
	}

	// Copy the private paragraph into a tracked public file. The guard must
	// block both the explicit check and the installed pre-commit hook.
	readme := filepath.Join(proj, "README.md")
	original := readFile(t, readme)
	writeFile(t, readme, original+"\n"+privateRuleBody)
	mustGit(t, env.env, proj, "add", "README.md")

	code, out := cli(t, env.env, proj, "", "guard", "check", "--staged", "--json")
	if code != 2 {
		t.Fatalf("guard check exit = %d, want 2:\n%s", code, out)
	}
	report := parseJSON[struct {
		OK       bool `json:"ok"`
		Findings []struct {
			Kind string `json:"kind"`
			Path string `json:"path"`
		} `json:"findings"`
	}](t, out)
	if report.OK || len(report.Findings) == 0 {
		t.Fatalf("guard did not report the leak: %s", out)
	}
	if report.Findings[0].Kind != "fingerprint" || report.Findings[0].Path != "README.md" {
		t.Fatalf("unexpected finding: %+v", report.Findings[0])
	}
	if strings.Contains(out, "private release checksum") {
		t.Fatalf("guard output repeated note text: %s", out)
	}

	head := mustGit(t, env.env, proj, "rev-parse", "HEAD")
	code, out = runGit(t, env.env, proj, "-c", "user.name=e2e", "-c", "user.email=e2e@example.invalid", "commit", "-q", "-m", "docs: leak")
	if code == 0 || !strings.Contains(out, "guard:") {
		t.Fatalf("pre-commit hook did not block the leak (exit %d):\n%s", code, out)
	}
	if now := mustGit(t, env.env, proj, "rev-parse", "HEAD"); now != head {
		t.Fatalf("blocked commit moved HEAD from %s to %s", head, now)
	}

	writeFile(t, readme, original)
	mustGit(t, env.env, proj, "add", "README.md")
	if out := mustGit(t, env.env, proj, "status", "--porcelain"); out != "" {
		t.Fatalf("project not clean after removing the leak:\n%s", out)
	}

	out = mustCLI(t, env.env, proj, "doctor", "--json")
	checks := parseJSON[[]doctorCheck](t, out)
	levels := map[string]string{}
	for _, c := range checks {
		if c.Level == "fail" {
			t.Errorf("doctor failed %s: %s", c.Name, c.Detail)
		}
		levels[c.Name] = c.Level
	}
	for _, name := range []string{"guard-hooks", "guard-index", "excluded", "untracked", "adapter-links", "adapter-generated", "adapter-collision"} {
		if levels[name] != "ok" {
			t.Errorf("doctor check %s = %q, want ok (all: %+v)", name, levels[name], checks)
		}
	}
}

func TestCoreRestoreFromPrivateRemote(t *testing.T) {
	env := newEnv(t)
	proj := newProject(t, env.env)
	remote := initLinked(t, env.env, proj, false)

	note := "restore-private-note: keep this paragraph after total local loss and restore it from the private notes remote.\n"
	writeFile(t, filepath.Join(proj, ".incognito", "restore-note.md"), note)
	mustCLI(t, env.env, proj, "sync")

	// Lose both the local home and the project checkout, then rebuild from the
	// private remote on the same project path.
	if err := os.RemoveAll(env.home); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(proj); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(env.home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, env.env, proj, "init", "-q", "-b", "main")

	mustCLI(t, env.env, proj, "restore", "--all", "--remote", remote)
	if got := readFile(t, filepath.Join(proj, ".incognito", "restore-note.md")); got != note {
		t.Fatalf("restore lost the note: %q", got)
	}
	rows := parseJSON[[]statusRow](t, mustCLI(t, env.env, proj, "status", "--json"))
	if len(rows) != 1 || !rows[0].Linked || rows[0].Dirty {
		t.Fatalf("unexpected status after restore: %+v", rows)
	}
	if out := mustGit(t, env.env, proj, "status", "--porcelain"); out != "" {
		t.Fatalf("restored project is not clean:\n%s", out)
	}
}
