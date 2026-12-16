package policy_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/policy"
)

func write(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func load(t *testing.T, name, body string) (*policy.Layer, []policy.Issue) {
	t.Helper()
	l, is, err := policy.LoadFile(name, write(t, name+".toml", body))
	if err != nil {
		t.Fatal(err)
	}
	return l, is
}

func hasMsg(is []policy.Issue, sub string) bool {
	for _, i := range is {
		if strings.Contains(i.Msg, sub) {
			return true
		}
	}
	return false
}

const userBody = `schema = 1
[guard]
words = ["alpha-internal", "beta-secret"]
min_matches = 3
[store]
mode = "central"
`

const projBody = `version = "7"
[guard]
words = ["beta-secret", "gamma-corp"]   # beta repeats on purpose
block = ["plans/**"]
min_matches = 2
[adapters]
enable = ["claude", "codex"]
[adapters.codex]
max_bytes = 4096
`

func TestParseAndLayering(t *testing.T) {
	u, is := load(t, "user", userBody)
	if len(is) != 0 {
		t.Fatal(is)
	}
	p, is := load(t, "project", projBody)
	if len(is) != 0 {
		t.Fatal(is)
	}
	e := policy.Merge(u, p)
	if got := e.Int("guard.min_matches"); got != 2 {
		t.Fatalf("project must win for scalars, got %d", got)
	}
	words := e.List("guard.words")
	if strings.Join(words, ",") != "alpha-internal,beta-secret,gamma-corp" {
		t.Fatalf("lists are a deduplicated union, got %v", words)
	}
	if e.Str("version") != "7" || e.Int("adapters.codex.max_bytes") != 4096 {
		t.Fatal("project values missing")
	}
	if e.Int("guard.min_percent") != 50 || e.Str("store.mode") != "central" {
		t.Fatal("defaults missing")
	}
	if e.Has("guard.min_percent") || !e.Has("guard.min_matches") {
		t.Fatal("Has must ignore defaults")
	}
}

func TestLintCases(t *testing.T) {
	_, is := load(t, "project", "schema = 2\n[guard]\nmin_matches = \"two\"\nbogus = 1\n[nope]\nx = 1\nfoo bar\n")
	for _, want := range []string{"must be of type integer", "unknown key guard.bogus", "unknown key nope.x", "expected key = value", "unsupported schema 2"} {
		if !hasMsg(is, want) {
			t.Errorf("missing %q in %v", want, is)
		}
	}
	for _, i := range is {
		if i.Line == 0 {
			t.Errorf("issue without line: %v", i)
		}
	}
	l, _ := load(t, "project", `[store]
mode = "dedicated"
remote = "https://user:pw@example.com/n.git"
[private]
adopt = ["/abs", "../up", ".incognito"]
globs = ["**"]
[guard]
words = ["ab"]
min_matches = 1
min_percent = 10
chunk_min = 500
[sync]
cadence = "5s"
[adapters]
enable = ["nosuch"]
`)
	e := policy.Merge(l)
	got := policy.Lint(e, []*policy.Layer{l}, policy.LintContext{
		SharesProjectRemote: func(string) bool { return true },
		KnownAdapters:       []string{"claude"},
	})
	for _, want := range []string{"embeds a password", "equals a project remote", "must be relative", "stay inside", "cannot be adopted",
		"matches the whole project", "shorter than 3", "single matching chunk", "very low", "chunk sizes", "cadence", "unknown adapter"} {
		if !hasMsg(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	clean := policy.Merge()
	if is := policy.Lint(clean, nil, policy.LintContext{}); len(is) != 0 {
		t.Fatalf("defaults must lint clean: %v", is)
	}
}

func TestExplainProvenance(t *testing.T) {
	u, _ := load(t, "user", userBody)
	p, _ := load(t, "project", projBody)
	t.Setenv("GITINCOGNITO_GUARD_MIN_PERCENT", "70")
	e := policy.Merge(u, p)
	mm := e.Entries["guard.min_matches"]
	if len(mm.Origins) != 1 || mm.Origins[0].Layer != "project" || mm.Origins[0].Line != 5 {
		t.Fatalf("origin %+v", mm.Origins)
	}
	w := e.Entries["guard.words"]
	if len(w.Origins) != 2 || w.Origins[0].Layer != "user" || w.Origins[1].Layer != "project" {
		t.Fatalf("list origins %+v", w.Origins)
	}
	if e.Entries["guard.chunk_avg"].Origins[0].Layer != "default" {
		t.Fatal("default origin")
	}
	if en := e.Entries["guard.min_percent"]; en.Env != "GITINCOGNITO_GUARD_MIN_PERCENT" || en.EnvValue != "70" {
		t.Fatalf("env override not reported: %+v", en)
	}
}

func TestDigestStable(t *testing.T) {
	u, _ := load(t, "user", userBody)
	p, _ := load(t, "project", projBody)
	base := policy.Merge(u, p).Digest()
	if base != policy.Merge(u, p).Digest() || len(base) != 64 {
		t.Fatal("digest not repeatable")
	}
	reordered, _ := load(t, "project", strings.Replace(projBody, `["claude", "codex"]`, `["codex", "claude"]`, 1)+"# comment\n")
	if policy.Merge(u, reordered).Digest() != base {
		t.Fatal("list order and comments must not change the digest")
	}
	t.Setenv("GITINCOGNITO_GUARD_MIN_PERCENT", "99")
	if policy.Merge(u, p).Digest() != base {
		t.Fatal("env overrides must not change the digest")
	}
	changed, _ := load(t, "project", strings.Replace(projBody, "min_matches = 2", "min_matches = 4", 1))
	if policy.Merge(u, changed).Digest() == base {
		t.Fatal("a value change must change the digest")
	}
}
