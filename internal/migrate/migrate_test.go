package migrate_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/migrate"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/space"
)

func write(t *testing.T, p, s string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRegistryOldIsMigratedWithBackup(t *testing.T) {
	p := write(t, filepath.Join(t.TempDir(), "registry.yml"), "# mine\nprojects:\n  - name: a\n    path: /x\n")
	orig, _ := os.ReadFile(p)
	r := migrate.Apply(context.Background(), migrate.Registry, p)
	if r.Error != "" || r.Action != "migrated" || r.Found != 1 {
		t.Fatalf("%+v", r)
	}
	if b, _ := os.ReadFile(r.Backup); string(b) != string(orig) {
		t.Fatal("backup differs from the original")
	}
	reg, err := registry.Load(p)
	if err != nil || reg.Find("a") == nil {
		t.Fatalf("migrated file does not load: %v", err)
	}
	if again := migrate.Apply(context.Background(), migrate.Registry, p); again.Action != "" || again.Status != migrate.StatusOK {
		t.Fatalf("second run must do nothing: %+v", again)
	}
}

func TestNewerFileIsRefusedAndUntouched(t *testing.T) {
	p := write(t, filepath.Join(t.TempDir(), "registry.yml"), "version: 99\nprojects: []\n")
	if _, err := registry.Load(p); err == nil || !strings.Contains(err.Error(), "upgrade") {
		t.Fatalf("Load must refuse a newer file, got %v", err)
	}
	r := migrate.Apply(context.Background(), migrate.Registry, p)
	if r.Status != migrate.StatusNewer || !r.Failed() || r.Backup != "" {
		t.Fatalf("%+v", r)
	}
	if b, _ := os.ReadFile(p); string(b) != "version: 99\nprojects: []\n" {
		t.Fatal("file was rewritten")
	}
	if m, _ := filepath.Glob(p + ".*"); len(m) != 0 {
		t.Fatalf("stray files: %v", m)
	}
}

func TestManifestMigrateAndNewer(t *testing.T) {
	old := "# git-incognito space manifest.\nname = \"s\"\nowner = \"o\"\nsalt = \"ab\"\nrecipients = [\n  \"age1x\",\n]\n"
	p := write(t, filepath.Join(t.TempDir(), ".space.toml"), old)
	r := migrate.Apply(context.Background(), migrate.Manifest, p)
	if r.Action != "migrated" {
		t.Fatalf("%+v", r)
	}
	b, _ := os.ReadFile(p)
	m, err := space.ParseManifest(b)
	if err != nil || m.Version != 1 || m.Name != "s" {
		t.Fatalf("%v %+v", err, m)
	}
	if _, err := space.ParseManifest([]byte("version = 7\n" + old)); err == nil {
		t.Fatal("newer manifest must be refused")
	}
}

func TestReadOnlyFormats(t *testing.T) {
	dir := t.TempDir()
	idx := write(t, filepath.Join(dir, "i.json"), `{"schema":1,"version":1}`)
	r := migrate.Apply(context.Background(), migrate.GuardIndex, idx)
	if r.Status != migrate.StatusOld || r.Action != "skipped" || r.Failed() {
		t.Fatalf("%+v", r)
	}
	if b, _ := os.ReadFile(idx); string(b) != `{"schema":1,"version":1}` {
		t.Fatal("index rewritten")
	}
	log := write(t, filepath.Join(dir, "a.audit.jsonl"), `{"format":"git-incognito-audit","version":5}`+"\n")
	if r := migrate.Check(migrate.AuditLog, log); r.Status != migrate.StatusNewer {
		t.Fatalf("%+v", r)
	}
	plain := write(t, filepath.Join(dir, "b.audit.jsonl"), `{"time":"t","prev":"0"}`+"\n")
	if r := migrate.Check(migrate.AuditLog, plain); r.Status != migrate.StatusOK {
		t.Fatalf("%+v", r)
	}
}
