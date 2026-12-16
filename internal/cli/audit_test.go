package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/cli"
)

func TestAuditRecordLogVerifyExport(t *testing.T) {
	_, _, proj := linked(t)
	write(t, proj, ".incognito/plan.md", "SECRET-BODY-TEXT\n")
	code, out := run(t, proj, "audit", "record", "--actor", "bot", "--action", "read", "--path", ".incognito/plan.md")
	if code != 0 || out != "" {
		t.Fatalf("record must be silent: %d %q", code, out)
	}
	if code, out := run(t, proj, "audit", "record", "--action", "write", "--path", "/elsewhere/x"); code == 0 {
		t.Fatal("outside path accepted", out)
	}
	code, out = run(t, proj, "audit", "log", "--actor", "bot", "--since", "1h")
	if code != 0 || !strings.Contains(out, ".incognito/plan.md") || !strings.Contains(out, "17 bytes") || strings.Contains(out, "SECRET") {
		t.Fatal(code, out)
	}
	if code, out := run(t, proj, "audit", "verify"); code != 0 || !strings.Contains(out, "ok: 1 records") {
		t.Fatal(code, out)
	}
	code, out = run(t, proj, "audit", "export", "--format", "csv")
	if code != 0 || !strings.HasPrefix(out, "time,actor,action,path,bytes,prev") || strings.Contains(out, "SECRET") {
		t.Fatal(code, out)
	}
	if code, _ := run(t, proj, "audit", "export", "--format", "xml"); code == 0 {
		t.Fatal("bad format accepted")
	}
}

func TestAuditVerifyNamesBrokenLine(t *testing.T) {
	home, _, proj := linked(t)
	for _, p := range []string{"a.md", "b.md", "c.md"} {
		if code, out := run(t, proj, "audit", "record", "--action", "read", "--path", p, "--bytes", "1"); code != 0 {
			t.Fatal(out)
		}
	}
	files, _ := filepath.Glob(filepath.Join(home, "state", "*.audit.jsonl"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	b, _ := os.ReadFile(files[0])
	if err := os.WriteFile(files[0], []byte(strings.Replace(string(b), "a.md", "z.md", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := run(t, proj, "audit", "verify")
	if code != 1 || !strings.Contains(out, "line 2") {
		t.Fatal(code, out)
	}
}

func TestAuditHookRecordsOnlyPrivateReads(t *testing.T) {
	_, _, proj := linked(t)
	write(t, proj, ".incognito/plan.md", "x\n")
	write(t, proj, "public.txt", "y\n")
	feed := func(file string) {
		pb, _ := json.Marshal(map[string]any{"cwd": proj, "tool_name": "Read", "tool_input": map[string]string{"file_path": file}})
		payload := string(pb)
		var out, errb bytes.Buffer
		if code := cli.RunWithStdin(proj, []string{"audit", "record", "--hook", "--actor", "claude"}, strings.NewReader(payload), &out, &errb); code != 0 || out.Len() != 0 {
			t.Fatal(code, out.String(), errb.String())
		}
	}
	feed(filepath.Join(proj, ".incognito", "plan.md"))
	feed(filepath.Join(proj, "public.txt"))
	feed("/nonexistent/file")
	_, out := run(t, proj, "audit", "log")
	if strings.Count(out, "claude") != 1 || strings.Contains(out, "public.txt") {
		t.Fatal(out)
	}
}

func TestAdaptersAuditHookOptIn(t *testing.T) {
	_, _, proj := linked(t)
	settings := filepath.Join(proj, ".claude", "settings.local.json")
	if code, out := run(t, proj, "adapters", "apply"); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat(settings); err == nil {
		t.Fatal("hook installed without the flag")
	}
	if code, out := run(t, proj, "adapters", "apply", "--audit-hook", "--dry-run"); code != 0 {
		t.Fatal(out)
	}
	if _, err := os.Stat(settings); err == nil {
		t.Fatal("dry run wrote settings")
	}
	for i := 0; i < 2; i++ {
		if code, out := run(t, proj, "adapters", "apply", "--audit-hook"); code != 0 {
			t.Fatal(out)
		}
	}
	b, _ := os.ReadFile(settings)
	if strings.Count(string(b), "audit record --hook") != 1 || !strings.Contains(string(b), "PostToolUse") {
		t.Fatal(string(b))
	}
	if code, _ := run(t, proj, "adapters", "status", "--audit-hook"); code == 0 {
		t.Fatal("flag accepted outside apply")
	}
}
