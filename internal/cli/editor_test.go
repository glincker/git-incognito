package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestVscodeUserSettingsPaths(t *testing.T) {
	h := filepath.Join("h", "me")
	cases := map[string]string{
		"darwin":  filepath.Join(h, "Library", "Application Support", "Code", "User", "settings.json"),
		"linux":   filepath.Join(h, ".config", "Code", "User", "settings.json"),
		"windows": filepath.Join("ap", "Code", "User", "settings.json"),
	}
	for goos, want := range cases {
		if got := vscodeUserSettings(goos, h, "ap"); got != want {
			t.Errorf("%s: got %s want %s", goos, got, want)
		}
	}
	if got := vscodeUserSettings("windows", h, ""); !strings.Contains(got, "AppData") {
		t.Errorf("windows fallback: %s", got)
	}
}

func TestMergeVSCodeSettings(t *testing.T) {
	out, ch, err := mergeVSCodeSettings([]byte("{\n  \"b\": 1,\n  \"git.repositoryScanIgnoredFolders\": [\"x\"],\n  \"a\": {\"k\": [1]}\n}\n"))
	if err != nil || !ch {
		t.Fatal(err, ch)
	}
	want := "{\n  \"b\": 1,\n  \"git.repositoryScanIgnoredFolders\": [\n    \"x\",\n    \".incognito\"\n  ],\n  \"a\": {\n    \"k\": [\n      1\n    ]\n  }\n}\n"
	if string(out) != want {
		t.Errorf("got:\n%s", out)
	}
	if _, _, err := mergeVSCodeSettings([]byte(`{"a": 1,}`)); err == nil {
		t.Error("trailing comma accepted")
	}
	if _, _, err := mergeVSCodeSettings([]byte(`{"git.repositoryScanIgnoredFolders": "x"}`)); err == nil {
		t.Error("non-array accepted")
	}
}
