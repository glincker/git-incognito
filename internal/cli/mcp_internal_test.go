package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/store"
	"github.com/glincker/git-incognito/internal/testutil"
)

func mcpLinked(t *testing.T) (remote, proj string) {
	t.Helper()
	testutil.Setup(t)
	remote = testutil.BareRemote(t)
	proj = testutil.Project(t, "demo")
	for _, a := range [][]string{{"init", "--remote", remote}, {"link"}} {
		var o, e bytes.Buffer
		if code := RunIn(proj, a, &o, &e); code != 0 {
			t.Fatal(o.String() + e.String())
		}
	}
	return
}

func serve(t *testing.T, cwd string, args []string, lines ...string) []map[string]any {
	t.Helper()
	mcpIn = strings.NewReader(strings.Join(lines, "\n") + "\n")
	var out, errb bytes.Buffer
	if code := RunIn(cwd, append([]string{"mcp", "serve"}, args...), &out, &errb); code != 0 {
		t.Fatal(errb.String())
	}
	var res []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("stdout must carry only protocol lines: %q", l)
		}
		res = append(res, m)
	}
	return res
}

const hello = `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}`

func call(id, name, args string) string {
	return `{"jsonrpc":"2.0","id":` + id + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

func TestMCPServeReadsAndSyncs(t *testing.T) {
	remote, proj := mcpLinked(t)
	notes := filepath.Join(proj, ".incognito")
	if err := os.WriteFile(filepath.Join(notes, "todo.md"), []byte("buy milk"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := serve(t, proj, nil, hello, call("1", "notes_read", `{"path":"todo.md"}`), call("2", "notes_status", `{}`))
	if got := r[1]["result"].(map[string]any)["structuredContent"].(map[string]any)["content"]; got != "buy milk" {
		t.Fatalf("read via project from cwd failed: %v", r[1])
	}
	st := r[2]["result"].(map[string]any)["structuredContent"].(map[string]any)
	if st["linked"] != true || st["dirty"] != true || st["project"] != "demo" {
		t.Fatalf("bad status: %v", st)
	}

	// Default mode must not write, and --project works from elsewhere.
	r = serve(t, t.TempDir(), []string{"--project", proj}, hello, call("1", "notes_write", `{"path":"x.md","content":"x"}`))
	if r[1]["result"].(map[string]any)["isError"] != true {
		t.Fatalf("read-only default must refuse writes: %v", r[1])
	}

	r = serve(t, proj, []string{"--mode", "standard"}, hello,
		call("1", "notes_write", `{"path":"plans/next.md","content":"plan"}`), call("2", "sync", `{}`))
	if sc := r[2]["result"].(map[string]any)["structuredContent"].(map[string]any); sc["committed"] != true || sc["pushed"] != true {
		t.Fatalf("sync must commit and push: %v", r[2])
	}
	for _, f := range []string{"plans/next.md", "todo.md"} {
		if out := testutil.Git(t, remote, "show", store.Branch("demo")+":"+f); out == "" {
			t.Fatalf("%s missing on the notes remote", f)
		}
	}
	if strings.Contains(testutil.Git(t, proj, "status", "--porcelain"), "plans") {
		t.Fatal("notes must never show up in the project repo")
	}
}

func TestMCPServeErrors(t *testing.T) {
	mcpLinked(t)
	for _, c := range []struct {
		cwd  string
		args []string
	}{
		{t.TempDir(), []string{"mcp", "serve"}},
		{t.TempDir(), []string{"mcp", "serve", "--mode", "root"}},
		{t.TempDir(), []string{"mcp"}},
		{t.TempDir(), []string{"mcp", "bogus"}},
	} {
		mcpIn = strings.NewReader("")
		var o, e bytes.Buffer
		if code := RunIn(c.cwd, c.args, &o, &e); code == 0 || o.Len() != 0 {
			t.Fatalf("%v must fail without writing to stdout, code=%d out=%q", c.args, code, o.String())
		}
	}
}

func TestMCPConfig(t *testing.T) {
	testutil.Setup(t)
	for _, c := range []string{"claude", "cursor", "generic"} {
		var o, e bytes.Buffer
		if code := RunIn(t.TempDir(), []string{"mcp", "config", "--client", c, "--mode", "standard", "--project", "/work/app"}, &o, &e); code != 0 {
			t.Fatal(e.String())
		}
		absProj, _ := filepath.Abs("/work/app")
		quotedProj, _ := json.Marshal(absProj)
		var v map[string]any
		if err := json.Unmarshal(o.Bytes(), &v); err != nil {
			t.Fatalf("%s: snippet is not json: %s", c, o.String())
		}
		for _, want := range []string{`"git-incognito"`, `"serve"`, `"standard"`, string(quotedProj)} {
			if !strings.Contains(o.String(), want) {
				t.Fatalf("%s: snippet lacks %s: %s", c, want, o.String())
			}
		}
	}
	var o, e bytes.Buffer
	if code := RunIn(t.TempDir(), []string{"mcp", "config", "--client", "vim"}, &o, &e); code == 0 {
		t.Fatal("unknown client must fail")
	}
}
