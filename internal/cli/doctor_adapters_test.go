package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

type docCheck struct {
	Name   string `json:"name"`
	Level  string `json:"level"`
	Detail string `json:"detail"`
}

func adapterDoctor(t *testing.T, proj string) (int, map[string]docCheck) {
	t.Helper()
	code, out := run(t, proj, "doctor", "--json")
	var cs []docCheck
	if i := strings.Index(out, "["); i >= 0 {
		_ = json.NewDecoder(strings.NewReader(out[i:])).Decode(&cs)
	}
	m := map[string]docCheck{}
	for _, c := range cs {
		if strings.HasPrefix(c.Name, "adapter-") {
			m[c.Name] = c
		}
	}
	if len(m) != 3 {
		t.Fatalf("want three adapter checks: %s", out)
	}
	return code, m
}

func TestDoctorAdapterChecksOkWhenHealthy(t *testing.T) {
	testutil.NeedsSymlinks(t)
	_, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude", "--tool", "codex"); code != 0 {
		t.Fatal(out)
	}
	code, m := adapterDoctor(t, proj)
	for id, c := range m {
		if c.Level != "ok" {
			t.Fatalf("%s: %+v", id, c)
		}
	}
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
}

func TestDoctorAdapterBrokenLinkWarnsAndFixRepairsWithBackup(t *testing.T) {
	testutil.NeedsSymlinks(t)
	home, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude"); code != 0 {
		t.Fatal(out)
	}
	if err := os.RemoveAll(filepath.Join(proj, ".incognito", "skills", "deploy")); err != nil {
		t.Fatal(err)
	}
	code, m := adapterDoctor(t, proj)
	if code != 0 || m["adapter-links"].Level != "warn" || !strings.Contains(m["adapter-links"].Detail, "deploy") {
		t.Fatalf("%d %+v", code, m["adapter-links"])
	}
	if code, out := run(t, proj, "doctor", "--fix", "--dry-run"); code != 0 || !strings.Contains(out, "[planned]") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(proj, ".claude", "skills", "deploy")); err != nil {
		t.Fatal("dry run must keep the link")
	}
	code, out := run(t, proj, "doctor", "--fix")
	if code != 0 || !strings.Contains(out, "[applied]") || !strings.Contains(out, "backup:") {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Lstat(filepath.Join(proj, ".claude", "skills", "deploy")); err == nil {
		t.Fatal("dangling link should be removed")
	}
	if b := adRead(t, filepath.Join(home, "state", "demo.adapters.json")); strings.Contains(b, "skills/deploy") {
		t.Fatalf("entry should be forgotten: %s", b)
	}
	if _, m := adapterDoctor(t, proj); m["adapter-links"].Level != "ok" {
		t.Fatalf("%+v", m["adapter-links"])
	}
	if _, out := run(t, proj, "doctor", "--fix", "--json"); strings.Contains(out, `"status":"applied"`) {
		t.Fatalf("second run must change nothing: %s", out)
	}
}

func TestDoctorAdapterMissingLinkIsRecreated(t *testing.T) {
	testutil.NeedsSymlinks(t)
	_, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude"); code != 0 {
		t.Fatal(out)
	}
	link := filepath.Join(proj, ".claude", "skills", "deploy")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, proj, "doctor", "--fix"); code != 0 {
		t.Fatalf("%d %s", code, out)
	}
	if _, err := os.Stat(filepath.Join(link, "SKILL.md")); err != nil {
		t.Fatalf("link not recreated: %v", err)
	}
}

func TestDoctorAdapterLinkOutsideProjectFailsAndIsNotFixed(t *testing.T) {
	testutil.NeedsSymlinks(t)
	home, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "claude"); code != 0 {
		t.Fatal(out)
	}
	outside := t.TempDir()
	link := filepath.Join(proj, ".claude", "skills", "deploy")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	mp := filepath.Join(home, "state", "demo.adapters.json")
	b := adRead(t, mp)
	var doc map[string]any
	if err := json.Unmarshal([]byte(b), &doc); err != nil {
		t.Fatal(err)
	}
	for _, e := range doc["entries"].([]any) {
		if en := e.(map[string]any); en["path"] == ".claude/skills/deploy" {
			en["link"] = outside
		}
	}
	nb, _ := json.Marshal(doc)
	if err := os.WriteFile(mp, nb, 0o644); err != nil {
		t.Fatal(err)
	}
	code, m := adapterDoctor(t, proj)
	if code != 2 || m["adapter-links"].Level != "fail" {
		t.Fatalf("%d %+v", code, m["adapter-links"])
	}
	run(t, proj, "doctor", "--fix")
	if cur, err := os.Readlink(link); err != nil || cur != outside {
		t.Fatalf("must not touch it: %v %q", err, cur)
	}
}

func TestDoctorAdapterHandEditedGeneratedFileWarnsAndIsKept(t *testing.T) {
	_, proj := adNotesProj(t)
	if code, out := run(t, proj, "adapters", "apply", "--tool", "codex"); code != 0 {
		t.Fatal(out)
	}
	f := filepath.Join(proj, "AGENTS.override.md")
	adPut(t, f, adRead(t, f)+"my own line\n")
	code, m := adapterDoctor(t, proj)
	if code != 0 || m["adapter-generated"].Level != "warn" || !strings.Contains(m["adapter-generated"].Detail, "AGENTS.override.md") {
		t.Fatalf("%d %+v", code, m["adapter-generated"])
	}
	code, out := run(t, proj, "doctor", "--fix")
	if code != 0 || strings.Contains(out, "[applied] demo adapter-") {
		t.Fatalf("%d %s", code, out)
	}
	if !strings.Contains(adRead(t, f), "my own line") {
		t.Fatal("hand edit was overwritten")
	}
}

func TestDoctorAdapterTrackedTargetIsACollision(t *testing.T) {
	_, proj := adNotesProj(t)
	adPut(t, filepath.Join(proj, "AGENTS.override.md"), "team file\n")
	testutil.Git(t, proj, "add", "AGENTS.override.md")
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "chore: add file")
	code, m := adapterDoctor(t, proj)
	c := m["adapter-collision"]
	if code != 0 || c.Level != "warn" || !strings.Contains(c.Detail, "AGENTS.override.md") {
		t.Fatalf("%d %+v", code, c)
	}
	if got := adRead(t, filepath.Join(proj, "AGENTS.override.md")); got != "team file\n" {
		t.Fatalf("tracked file changed: %q", got)
	}
}
