package guard

import (
	"math/rand"
	"strings"
	"testing"
)

const b62 = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// rnd builds a deterministic fake token body at runtime, so no secret-looking literal is committed.
func rnd(n int, seed int64) string {
	r := rand.New(rand.NewSource(seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = b62[r.Intn(len(b62))]
	}
	return string(b)
}

func TestDetectorsFindFakeTokens(t *testing.T) {
	up := func(s string) string { return strings.ToUpper(s) }
	cases := []struct{ name, kind, line string }{
		{"github", "github-token", "token: " + "gh" + "p_" + rnd(36, 1)},
		{"github fine", "github-token", "github" + "_pat_" + rnd(60, 2)},
		{"gitlab", "gitlab-token", "gl" + "pat-" + rnd(24, 3)},
		{"npm", "npm-token", "npm" + "_" + rnd(36, 4)},
		{"aws", "aws-access-key-id", "id " + "AK" + "IA" + up(rnd(16, 5))},
		{"slack", "slack-token", "x" + "oxb-" + "123456789012-" + rnd(24, 6)},
		{"stripe", "stripe-key", "s" + "k_live_" + rnd(24, 7)},
		{"google", "google-api-key", "AI" + "za" + rnd(35, 8)},
		{"sk-ant", "sk-ant-style-key", "s" + "k-ant-" + rnd(40, 9)},
		{"openai", "openai-style-key", "s" + "k-proj-" + rnd(40, 10)},
		{"jwt", "jwt", "ey" + "J" + rnd(12, 11) + ".ey" + "J" + rnd(12, 12) + "." + rnd(20, 13)},
		{"private key", "private-key-block", "-----BEGIN " + "OPENSSH PRIVATE KEY-----"},
		{"bearer", "auth-header", `"Bash(curl -H 'Authorization: Bearer ` + rnd(30, 14) + `' https://h.test)"`},
		{"basic", "auth-header", `curl -H "Authorization: Basic ` + rnd(20, 15) + `=" https://h.test`},
		{"url password", "url-password", "postgres://app:" + rnd(14, 16) + "@db.test/x"},
		{"sshpass", "ssh-password-arg", "sshpass -p '" + rnd(12, 17) + "' ssh host"},
		{"entropy", "high-entropy-string", `"api_key": "` + rnd(40, 18) + `"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hits := detectLine(tc.line, ScanSettingsFromEnv())
			if len(hits) != 1 || hits[0].detector != tc.kind {
				t.Fatalf("want one %s hit, got %+v", tc.kind, hits)
			}
		})
	}
}

func TestNoFalsePositives(t *testing.T) {
	lines := []string{
		"Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor.",
		"The token budget for this task is 4000 and the auth flow is described below.",
		"func GetAuthenticationTokenFromRequestContextHandler(ctx context.Context) string {",
		`const secretName = "a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0"`,
		"commit 0123456789abcdef0123456789abcdef01234567 token refresh",
		"curl -H 'Authorization: Bearer $TOKEN' https://h.test",
		"Authorization: Bearer <your-token>",
		"postgres://user:${DB_PASSWORD}@localhost/db",
		"https://example.com/path/to/some/resource",
		"sshpass -p $PASS ssh host",
		"password: changeme",
	}
	for _, l := range lines {
		if h := detectLine(l, ScanSettingsFromEnv()); len(h) != 0 {
			t.Errorf("false positive on %q: %+v", l, h)
		}
	}
}

func TestRedact(t *testing.T) {
	long := "gh" + "p_" + rnd(36, 21)
	got := redact(long)
	if !strings.HasPrefix(got, long[:4]) || strings.Contains(got, long[:8]) || !strings.Contains(got, "40 chars") {
		t.Fatalf("bad redaction %q", got)
	}
	if short := redact("abcdefgh"); strings.Contains(short, "abc") {
		t.Fatalf("short secret leaks too much: %q", short)
	}
}

func TestSettingsStructure(t *testing.T) {
	secret := "gh" + "p_" + rnd(36, 31)
	doc := `{"permissions":{"allow":["Bash","Bash(curl:*)","Bash(ssh *)","Bash(git status)","Bash(curl -H 'x-token: ` + secret + `' https://h.test)"]}}`
	doc = strings.ReplaceAll(doc, ",", ",\n")
	fs := scanContent(".claude/settings.local.json", []byte(doc), ScanSettingsFromEnv(), false, "")
	var warns, errs int
	for _, f := range fs {
		switch f.Severity {
		case SevWarn:
			warns++
			if f.Kind != KindBroadAllow {
				t.Errorf("unexpected warning %+v", f)
			}
		case SevError:
			errs++
			if f.Context != "allow-rule" || f.Kind != "github-token" {
				t.Errorf("secret in allow rule not flagged: %+v", f)
			}
		}
	}
	if warns != 3 || errs != 1 {
		t.Fatalf("warns=%d errs=%d: %+v", warns, errs, fs)
	}
	if got := scanContent("notes/settings.json", []byte(doc), ScanSettingsFromEnv(), false, ""); len(got) != 1 {
		t.Fatalf("structural checks must be limited to Claude settings, got %+v", got)
	}
}

func TestIsAgentPath(t *testing.T) {
	for p, want := range map[string]bool{
		".claude/settings.local.json": true, "sub/.cursor/rules/a.mdc": true, "CLAUDE.md": true, "pkg/AGENTS.md": true,
		".github/copilot-instructions.md": true, ".mcp.json": true, "README.md": false, "src/main.go": false, ".github/workflows/ci.yml": false,
	} {
		if IsAgentPath(p) != want {
			t.Errorf("IsAgentPath(%q) != %v", p, want)
		}
	}
}
