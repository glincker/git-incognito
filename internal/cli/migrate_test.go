package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GITINCOGNITO_HOME", home)
	reg := filepath.Join(home, "store", "registry.yml")
	if err := os.MkdirAll(filepath.Dir(reg), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, []byte("projects: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(a ...string) (int, map[string]any) {
		var out, errb bytes.Buffer
		code := RunIn(t.TempDir(), append(a, "--json"), &out, &errb)
		var m map[string]any
		_ = json.Unmarshal(out.Bytes(), &m)
		return code, m
	}
	if code, m := run("migrate", "--check"); code != 0 || m["pending"].(float64) != 1 {
		t.Fatalf("check: %d %v", code, m)
	}
	if b, _ := os.ReadFile(reg); string(b) != "projects: []\n" {
		t.Fatal("--check wrote")
	}
	if code, m := run("migrate", "--apply"); code != 0 || m["ok"] != true {
		t.Fatalf("apply: %d %v", code, m)
	}
	if code, _ := run("migrate"); code == 0 {
		t.Fatal("needs a mode flag")
	}
	if err := os.WriteFile(reg, []byte("version: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := run("migrate", "--check"); code != 2 {
		t.Fatalf("newer must exit 2, got %d", code)
	}
}
