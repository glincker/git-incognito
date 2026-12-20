package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func vscodeProj(t *testing.T) (proj, settings string) {
	t.Helper()
	proj = testutil.Project(t, "app")
	return proj, filepath.Join(proj, ".vscode", "settings.json")
}

func excludeCount(t *testing.T, proj string) int {
	b, _ := os.ReadFile(filepath.Join(proj, ".git", "info", "exclude"))
	return strings.Count(string(b), "/.vscode/settings.json\n")
}

func TestEditorVscodePlanOnlyWritesNothing(t *testing.T) {
	proj, s := vscodeProj(t)
	code, out := run(t, proj, "editor", "vscode")
	if code != 0 || !strings.Contains(out, "would create") || !strings.Contains(out, "--apply") {
		t.Fatal(code, out)
	}
	if _, err := os.Stat(filepath.Dir(s)); err == nil {
		t.Error(".vscode created by a plan")
	}
	if excludeCount(t, proj) != 0 {
		t.Error("exclude written by a plan")
	}
}

func TestEditorVscodeApplyCreatesAndIsIdempotent(t *testing.T) {
	proj, s := vscodeProj(t)
	if code, out := run(t, proj, "editor", "vscode", "--apply"); code != 0 {
		t.Fatal(out)
	}
	b, _ := os.ReadFile(s)
	if !strings.Contains(string(b), `".incognito"`) || !strings.HasSuffix(string(b), "}\n") {
		t.Fatalf("settings: %s", b)
	}
	if excludeCount(t, proj) != 1 {
		t.Errorf("exclude lines: %d", excludeCount(t, proj))
	}
	code, out := run(t, proj, "editor", "vscode", "--apply", "--json")
	var r map[string]any
	if err := json.Unmarshal([]byte(out), &r); err != nil || code != 0 || r["already"] != true || r["schema"] != float64(1) {
		t.Fatal(code, out)
	}
	b2, _ := os.ReadFile(s)
	if string(b) != string(b2) || excludeCount(t, proj) != 1 {
		t.Error("second run changed state")
	}
}

func TestEditorVscodeMergeKeepsKeysAndEntries(t *testing.T) {
	proj, s := vscodeProj(t)
	os.MkdirAll(filepath.Dir(s), 0o755)
	orig := "{\n  \"editor.tabSize\": 2,\n  \"git.repositoryScanIgnoredFolders\": [\n    \"vendor\"\n  ],\n  \"z\": true\n}\n"
	os.WriteFile(s, []byte(orig), 0o644)
	if code, out := run(t, proj, "editor", "vscode", "--apply"); code != 0 {
		t.Fatal(out)
	}
	b, _ := os.ReadFile(s)
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	arr := m["git.repositoryScanIgnoredFolders"].([]any)
	if len(arr) != 2 || arr[0] != "vendor" || arr[1] != ".incognito" || m["editor.tabSize"] != float64(2) || m["z"] != true {
		t.Errorf("merged: %s", b)
	}
	if strings.Index(string(b), "tabSize") > strings.Index(string(b), "\"z\"") {
		t.Error("key order changed")
	}
	bk, err := os.ReadFile(s + ".incognito-backup")
	if err != nil || string(bk) != orig {
		t.Errorf("backup: %v %q", err, bk)
	}
}

func TestEditorVscodeJSONCRefusedUntouched(t *testing.T) {
	proj, s := vscodeProj(t)
	os.MkdirAll(filepath.Dir(s), 0o755)
	orig := "{\n  // my theme\n  \"workbench.colorTheme\": \"x\",\n}\n"
	os.WriteFile(s, []byte(orig), 0o644)
	code, out := run(t, proj, "editor", "vscode", "--apply")
	if code != 2 || !strings.Contains(out, "git.repositoryScanIgnoredFolders") {
		t.Fatal(code, out)
	}
	if b, _ := os.ReadFile(s); string(b) != orig {
		t.Error("file modified")
	}
	if _, err := os.Stat(s + ".incognito-backup"); err == nil {
		t.Error("backup made for a refused file")
	}
}

func TestEditorVscodeTrackedWorkspaceRefused(t *testing.T) {
	proj, s := vscodeProj(t)
	os.MkdirAll(filepath.Dir(s), 0o755)
	os.WriteFile(s, []byte("{}\n"), 0o644)
	testutil.Git(t, proj, "add", ".vscode/settings.json")
	testutil.Git(t, proj, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "vs")
	code, out := run(t, proj, "editor", "vscode", "--apply", "--json")
	if code != 2 || !strings.Contains(out, `"ok":false`) || !strings.Contains(out, "--user") {
		t.Fatal(code, out)
	}
	if b, _ := os.ReadFile(s); string(b) != "{}\n" {
		t.Error("tracked file modified")
	}
}

func TestEditorVscodeUserPathOverride(t *testing.T) {
	proj, _ := vscodeProj(t)
	p := filepath.Join(t.TempDir(), "User", "settings.json")
	t.Setenv("GITINCOGNITO_VSCODE_USER_SETTINGS", p)
	if code, out := run(t, proj, "editor", "vscode", "--user", "--apply"); code != 0 {
		t.Fatal(out)
	}
	if b, _ := os.ReadFile(p); !strings.Contains(string(b), ".incognito") {
		t.Errorf("user settings: %s", b)
	}
	if _, err := os.Stat(filepath.Join(proj, ".vscode")); err == nil {
		t.Error("--user touched the workspace")
	}
	if excludeCount(t, proj) != 0 {
		t.Error("--user edited the exclude file")
	}
}
