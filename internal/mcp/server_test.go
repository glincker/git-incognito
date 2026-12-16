package mcp

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/testutil"
)

type msg = map[string]any

func newTestServer(t *testing.T, mode Mode, lim Limits) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	n, err := OpenNotes(dir, lim)
	if err != nil {
		t.Fatal(err)
	}
	be := Backend{
		Status: func() Status { return Status{Project: "demo", Linked: true, Ahead: 2} },
		Sync:   func() SyncOutcome { return SyncOutcome{Committed: true, Pushed: true} },
	}
	return NewServer(Config{Notes: n, Mode: mode, Backend: be, Version: "test", Limits: lim}), n.root
}

func smallLimits() Limits { return LimitsFromEnv(func(string) string { return "" }) }

// exchange feeds raw lines to the server and returns each response in order.
func exchange(t *testing.T, s *Server, lines ...string) []msg {
	t.Helper()
	var out bytes.Buffer
	if err := s.Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	var res []msg
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if l == "" {
			continue
		}
		var m msg
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not json: %q", l)
		}
		res = append(res, m)
	}
	return res
}

func initLine(version string) string {
	return `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"` + version + `","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
}

func callLine(id int, name string, args any) string {
	a, _ := json.Marshal(args)
	return `{"jsonrpc":"2.0","id":` + strconv.Itoa(id) + `,"method":"tools/call","params":{"name":"` + name + `","arguments":` + string(a) + `}}`
}

// call runs one tool after the handshake and returns the result object.
func call(t *testing.T, s *Server, name string, args any) msg {
	t.Helper()
	r := exchange(t, s, initLine("2025-11-25"), callLine(1, name, args))
	if len(r) != 2 {
		t.Fatalf("want 2 responses, got %d", len(r))
	}
	if r[1]["error"] != nil {
		t.Fatalf("protocol error: %v", r[1]["error"])
	}
	return r[1]["result"].(msg)
}

func text(res msg) string { return res["content"].([]any)[0].(msg)["text"].(string) }

func mustWrite(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInitializeNegotiation(t *testing.T) {
	s, _ := newTestServer(t, ModeReadOnly, smallLimits())
	r := exchange(t, s, initLine("2025-06-18"))
	res := r[0]["result"].(msg)
	if res["protocolVersion"] != "2025-06-18" {
		t.Fatalf("want echo of a supported version, got %v", res["protocolVersion"])
	}
	if res["serverInfo"].(msg)["name"] != "git-incognito" || res["capabilities"].(msg)["tools"] == nil {
		t.Fatalf("bad initialize result: %v", res)
	}
	s2, _ := newTestServer(t, ModeReadOnly, smallLimits())
	r = exchange(t, s2, initLine("1999-01-01"))
	if got := r[0]["result"].(msg)["protocolVersion"]; got != "2025-11-25" {
		t.Fatalf("unknown version must fall back to newest legacy, got %v", got)
	}
}

func TestProtocolErrors(t *testing.T) {
	s, _ := newTestServer(t, ModeReadOnly, smallLimits())
	r := exchange(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
		`{not json`,
		`[{"jsonrpc":"2.0","id":2,"method":"ping"}]`,
		`{"jsonrpc":"2.0","id":3}`,
		`{"jsonrpc":"2.0","id":null,"method":"ping"}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		initLine("2025-11-25"),
		`{"jsonrpc":"2.0","id":4,"method":"nope/nothing"}`,
		`{"jsonrpc":"2.0","id":5,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{}}`,
		callLine(7, "no_such_tool", map[string]any{}),
	)
	codes := []float64{-32600, -32700, -32600, -32600, -32600, 0, -32601, 0, -32602, -32602}
	if len(r) != len(codes) {
		t.Fatalf("want %d responses, got %d: %v", len(codes), len(r), r)
	}
	for i, want := range codes {
		if want == 0 {
			if r[i]["error"] != nil {
				t.Fatalf("response %d should succeed: %v", i, r[i])
			}
			continue
		}
		e, _ := r[i]["error"].(msg)
		if e == nil || e["code"] != want {
			t.Fatalf("response %d: want code %v, got %v", i, want, r[i])
		}
	}
}

func TestMessageTooLarge(t *testing.T) {
	lim := smallLimits()
	lim.MaxMessageBytes = 300
	s, _ := newTestServer(t, ModeReadOnly, lim)
	r := exchange(t, s, `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"pad":"`+strings.Repeat("x", 500)+`"}}`, initLine("2025-11-25"))
	if len(r) != 2 || r[0]["error"].(msg)["code"] != -32600.0 || r[1]["result"] == nil {
		t.Fatalf("oversize line must be rejected and the next one served: %v", r)
	}
}

func TestModernEra(t *testing.T) {
	s, _ := newTestServer(t, ModeReadOnly, smallLimits())
	meta := `"_meta":{"io.modelcontextprotocol/protocolVersion":"` + ModernVersion + `","io.modelcontextprotocol/clientCapabilities":{}}`
	r := exchange(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+meta+`}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{`+meta+`}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"1900-01-01"}}}`,
	)
	d := r[0]["result"].(msg)
	if d["resultType"] != "complete" || d["supportedVersions"].([]any)[0] != ModernVersion {
		t.Fatalf("bad discover: %v", d)
	}
	if r[1]["result"].(msg)["resultType"] != "complete" {
		t.Fatalf("stateless tools/list must work without initialize: %v", r[1])
	}
	e := r[2]["error"].(msg)
	if e["code"] != -32022.0 || e["data"].(msg)["requested"] != "1900-01-01" {
		t.Fatalf("want unsupported version error, got %v", e)
	}
}

func toolNames(t *testing.T, s *Server) map[string]msg {
	t.Helper()
	r := exchange(t, s, initLine("2025-11-25"), `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	out := map[string]msg{}
	for _, x := range r[1]["result"].(msg)["tools"].([]any) {
		m := x.(msg)
		out[m["name"].(string)] = m
	}
	return out
}

func TestToolListAndAnnotations(t *testing.T) {
	ro, _ := newTestServer(t, ModeReadOnly, smallLimits())
	names := toolNames(t, ro)
	for _, n := range []string{"notes_status", "notes_list", "notes_read", "notes_search", "guard_check", "context_pack", "notes_related"} {
		a := names[n]["annotations"].(msg)
		if a["readOnlyHint"] != true || a["destructiveHint"] != false {
			t.Fatalf("%s must be read only: %v", n, a)
		}
	}
	if len(names) != 7 || names["notes_write"] != nil || names["sync"] != nil {
		t.Fatalf("read-only mode must not list write tools: %v", names)
	}
	st, _ := newTestServer(t, ModeStandard, smallLimits())
	names = toolNames(t, st)
	w := names["notes_write"]["annotations"].(msg)
	if w["readOnlyHint"] != false || w["destructiveHint"] != true {
		t.Fatalf("bad notes_write hints: %v", w)
	}
	sy := names["sync"]["annotations"].(msg)
	if sy["readOnlyHint"] != false || sy["destructiveHint"] != false || sy["openWorldHint"] != true {
		t.Fatalf("bad sync hints: %v", sy)
	}
	for n, tl := range names {
		if tl["inputSchema"].(msg)["type"] != "object" || tl["outputSchema"] == nil || tl["description"] == "" {
			t.Fatalf("%s: incomplete definition", n)
		}
	}
}

// Every successful result must carry the keys its outputSchema requires.
func assertSchema(t *testing.T, s *Server, name string, res msg) {
	t.Helper()
	if res["isError"] != false {
		t.Fatalf("%s failed: %v", name, res)
	}
	var def msg
	for _, tl := range s.tools() {
		if tl.name == name {
			def = tl.output
		}
	}
	sc := res["structuredContent"].(msg)
	req, _ := def["required"].([]string)
	for _, k := range req {
		if _, ok := sc[k]; !ok {
			t.Fatalf("%s: missing required key %q in %v", name, k, sc)
		}
	}
	if name != "notes_read" {
		var back msg
		if json.Unmarshal([]byte(text(res)), &back) != nil {
			t.Fatalf("%s: text block is not the serialized result", name)
		}
	}
}

func TestToolsEndToEnd(t *testing.T) {
	s, root := newTestServer(t, ModeStandard, smallLimits())
	mustWrite(t, root, "plans/roadmap.md", "# Roadmap\nship the Parser first\nthen docs\n")
	mustWrite(t, root, "notes/parser.md", "parser design\nParser details and more PARSER\n")
	mustWrite(t, root, "misc.txt", "nothing here")

	res := call(t, s, "notes_status", map[string]any{})
	assertSchema(t, s, "notes_status", res)
	if sc := res["structuredContent"].(msg); sc["mode"] != "standard" || sc["ahead"] != 2.0 || sc["linked"] != true {
		t.Fatalf("bad status: %v", sc)
	}

	res = call(t, s, "notes_list", map[string]any{})
	assertSchema(t, s, "notes_list", res)
	if n := len(res["structuredContent"].(msg)["files"].([]any)); n != 3 {
		t.Fatalf("want 3 files, got %d", n)
	}
	res = call(t, s, "notes_list", map[string]any{"dir": "plans", "max_results": 1})
	if files := res["structuredContent"].(msg)["files"].([]any); len(files) != 1 || files[0].(msg)["path"] != "plans/roadmap.md" {
		t.Fatalf("bad dir listing: %v", files)
	}

	res = call(t, s, "notes_read", map[string]any{"path": "plans/roadmap.md"})
	assertSchema(t, s, "notes_read", res)
	if !strings.Contains(text(res), "ship the Parser first") {
		t.Fatalf("read text missing content: %q", text(res))
	}

	res = call(t, s, "notes_search", map[string]any{"query": "parser"})
	assertSchema(t, s, "notes_search", res)
	hits := res["structuredContent"].(msg)["results"].([]any)
	if len(hits) != 2 || hits[0].(msg)["path"] != "notes/parser.md" {
		t.Fatalf("path hit plus most matches should rank first: %v", hits)
	}
	if m := hits[0].(msg)["matches"].([]any); len(m) != 2 || m[0].(msg)["line"] != 1.0 {
		t.Fatalf("bad matches: %v", m)
	}

	res = call(t, s, "notes_write", map[string]any{"path": "new/dir/idea.md", "content": "an idea"})
	assertSchema(t, s, "notes_write", res)
	if b, _ := os.ReadFile(filepath.Join(root, "new/dir/idea.md")); string(b) != "an idea" {
		t.Fatal("write did not land")
	}
	res = call(t, s, "notes_write", map[string]any{"path": "new/dir/idea.md", "content": "x", "overwrite": false})
	if res["isError"] != true {
		t.Fatal("overwrite=false must refuse an existing file")
	}

	res = call(t, s, "sync", map[string]any{})
	assertSchema(t, s, "sync", res)

	res = call(t, s, "guard_check", map[string]any{})
	if res["isError"] != true {
		t.Fatal("guard_check without a guard must fail closed")
	}
}

func TestGuardCheckUsesConfiguredGuard(t *testing.T) {
	s, _ := newTestServer(t, ModeReadOnly, smallLimits())
	var gotRange string
	s.cfg.Guard = func(rng string) (guard.Report, error) {
		gotRange = rng
		return guard.Report{Schema: 1, Mode: "range", Index: "none", Findings: []guard.Finding{{Kind: "notes-path", Detail: "d"}}}, nil
	}
	res := call(t, s, "guard_check", map[string]any{"range": "a..b"})
	assertSchema(t, s, "guard_check", res)
	sc := res["structuredContent"].(msg)
	if gotRange != "a..b" || sc["ok"] != false || len(sc["findings"].([]any)) != 1 {
		t.Fatalf("bad guard result: %v", sc)
	}
}

func TestReadOnlyRefusesWrites(t *testing.T) {
	s, root := newTestServer(t, ModeReadOnly, smallLimits())
	for _, name := range []string{"notes_write", "sync"} {
		res := call(t, s, name, map[string]any{"path": "a.md", "content": "x"})
		if res["isError"] != true || !strings.Contains(text(res), "--mode standard") {
			t.Fatalf("%s must be refused in read-only mode: %v", name, res)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "a.md")); err == nil {
		t.Fatal("read-only mode wrote a file")
	}
}

func TestInvalidArguments(t *testing.T) {
	s, _ := newTestServer(t, ModeStandard, smallLimits())
	for _, c := range []struct {
		tool string
		args any
	}{
		{"notes_read", map[string]any{}},
		{"notes_read", map[string]any{"path": 5}},
		{"notes_read", map[string]any{"path": "a", "extra": 1}},
		{"notes_search", map[string]any{"query": "  "}},
		{"notes_write", map[string]any{"path": "a.md"}},
	} {
		if res := call(t, s, c.tool, c.args); res["isError"] != true {
			t.Fatalf("%s %v must be a tool error: %v", c.tool, c.args, res)
		}
	}
}

func TestPathConfinement(t *testing.T) {
	testutil.NeedsSymlinks(t)
	s, root := newTestServer(t, ModeStandard, smallLimits())
	mustWrite(t, root, "ok.md", "fine")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("top secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if err := os.Symlink(outside, filepath.Join(root, "linkdir")); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, root, ".git/config", "[remote]")

	bad := []string{"../x", "a/../../x", "/etc/passwd", "..", ".git/config", ".GIT/config", "sub/.git/x", ".gitattributes",
		"link.txt", "linkdir/secret.txt", "a\\b", "x\x00y", ""}
	for _, p := range bad {
		if res := call(t, s, "notes_read", map[string]any{"path": p}); res["isError"] != true {
			t.Fatalf("read %q must be refused: %v", p, res)
		}
	}
	for _, p := range []string{"../evil.md", "/tmp/evil.md", ".git/hooks/pre-push", "linkdir/evil.md", "link.txt", ".gitmodules"} {
		if res := call(t, s, "notes_write", map[string]any{"path": p, "content": "x"}); res["isError"] != true {
			t.Fatalf("write %q must be refused: %v", p, res)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "evil.md")); err == nil {
		t.Fatal("write escaped through a symlinked directory")
	}
	if b, _ := os.ReadFile(filepath.Join(outside, "secret.txt")); string(b) != "top secret" {
		t.Fatal("write followed a symlink out of the notes folder")
	}
	for _, d := range []string{"..", "linkdir", "/"} {
		if res := call(t, s, "notes_list", map[string]any{"dir": d}); res["isError"] != true {
			t.Fatalf("list %q must be refused", d)
		}
	}
	files := call(t, s, "notes_list", map[string]any{})["structuredContent"].(msg)["files"].([]any)
	if len(files) != 1 || files[0].(msg)["path"] != "ok.md" {
		t.Fatalf("listing must skip symlinks and git internals: %v", files)
	}
	hits := call(t, s, "notes_search", map[string]any{"query": "secret"})["structuredContent"].(msg)["results"].([]any)
	if len(hits) != 0 {
		t.Fatalf("search must not reach through symlinks: %v", hits)
	}
}

func TestErrorsDoNotLeakPaths(t *testing.T) {
	s, root := newTestServer(t, ModeStandard, smallLimits())
	mustWrite(t, root, "file.md", "x")
	for _, res := range []msg{
		call(t, s, "notes_read", map[string]any{"path": "missing.md"}),
		call(t, s, "notes_read", map[string]any{"path": "file.md/child"}),
		call(t, s, "notes_write", map[string]any{"path": "file.md/child", "content": "x"}),
		call(t, s, "notes_list", map[string]any{"dir": "nodir"}),
	} {
		if res["isError"] != true || strings.Contains(text(res), root) {
			t.Fatalf("error must be set and path free: %v", res)
		}
	}
}

func TestLimits(t *testing.T) {
	lim := smallLimits()
	lim.MaxReadBytes, lim.MaxWriteBytes, lim.MaxListEntries, lim.MaxResults = 32, 16, 2, 1
	s, root := newTestServer(t, ModeStandard, lim)
	mustWrite(t, root, "big.md", strings.Repeat("a", 33))
	mustWrite(t, root, "a.md", "hit one")
	mustWrite(t, root, "b.md", "hit two")
	if res := call(t, s, "notes_read", map[string]any{"path": "big.md"}); res["isError"] != true || !strings.Contains(text(res), "too large") {
		t.Fatalf("oversize read must be refused: %v", res)
	}
	if res := call(t, s, "notes_write", map[string]any{"path": "w.md", "content": strings.Repeat("a", 17)}); res["isError"] != true {
		t.Fatal("oversize write must be refused")
	}
	l := call(t, s, "notes_list", map[string]any{"max_results": 99})["structuredContent"].(msg)
	if len(l["files"].([]any)) != 2 || l["truncated"] != true {
		t.Fatalf("list must honor the env cap over the argument: %v", l)
	}
	sr := call(t, s, "notes_search", map[string]any{"query": "hit"})["structuredContent"].(msg)
	if len(sr["results"].([]any)) != 1 || sr["truncated"] != true {
		t.Fatalf("search must be capped: %v", sr)
	}
}

func TestBinaryRefused(t *testing.T) {
	s, root := newTestServer(t, ModeStandard, smallLimits())
	if err := os.WriteFile(filepath.Join(root, "bin.dat"), []byte{1, 2, 0, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	if res := call(t, s, "notes_read", map[string]any{"path": "bin.dat"}); res["isError"] != true {
		t.Fatal("binary read must be refused")
	}
	if res := call(t, s, "notes_write", map[string]any{"path": "b.md", "content": "a\x00b"}); res["isError"] != true {
		t.Fatal("NUL content must be refused")
	}
	if _, err := s.notes.Write("b.md", "a\xffb", true); err == nil {
		t.Fatal("invalid UTF-8 must be refused")
	}
	if hits := call(t, s, "notes_search", map[string]any{"query": "bin"})["structuredContent"].(msg)["results"].([]any); len(hits) != 1 {
		t.Fatalf("binary files may match by name only: %v", hits)
	}
}

func TestStdoutOnlyProtocol(t *testing.T) {
	var log, out bytes.Buffer
	s, _ := newTestServer(t, ModeReadOnly, smallLimits())
	s.cfg.Log = &log
	if err := s.Serve(strings.NewReader(initLine("2025-11-25")+"\n"+callLine(1, "notes_status", map[string]any{})+"\n"), &out); err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if !json.Valid([]byte(l)) {
			t.Fatalf("stdout carries a non protocol line: %q", l)
		}
	}
	if !strings.Contains(log.String(), "tool notes_status") {
		t.Fatalf("expected a stderr log line, got %q", log.String())
	}
}

func TestServeOverPipe(t *testing.T) {
	s, _ := newTestServer(t, ModeReadOnly, smallLimits())
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- s.Serve(inR, outW); outW.Close() }()
	dec := json.NewDecoder(outR)
	for _, line := range []string{initLine("2025-11-25"), `{"jsonrpc":"2.0","id":9,"method":"ping"}`} {
		if _, err := io.WriteString(inW, line+"\n"); err != nil {
			t.Fatal(err)
		}
		var m msg
		if err := dec.Decode(&m); err != nil || m["error"] != nil {
			t.Fatalf("pipe exchange failed: %v %v", err, m)
		}
	}
	inW.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestClientConfig(t *testing.T) {
	for _, c := range []string{"claude", "cursor", "generic"} {
		cfg, err := ClientConfig(c, []string{"mcp", "serve"})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(cfg)
		if !strings.Contains(string(b), `"command":"git-incognito"`) || !strings.Contains(string(b), `"args":["mcp","serve"]`) {
			t.Fatalf("%s: bad snippet %s", c, b)
		}
	}
	if _, err := ClientConfig("vim", nil); err == nil {
		t.Fatal("unknown client must fail")
	}
}

func TestLimitsFromEnv(t *testing.T) {
	env := map[string]string{EnvMaxReadBytes: "10", EnvMaxResults: "-3", EnvMaxScanFiles: "abc"}
	l := LimitsFromEnv(func(k string) string { return env[k] })
	if l.MaxReadBytes != 10 || l.MaxResults != defaultMaxResults || l.MaxScanFiles != defaultMaxScan {
		t.Fatalf("bad limits: %+v", l)
	}
}
