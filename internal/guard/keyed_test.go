package guard_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/guard"
)

func TestKeyedTagsStableAndKeyDependent(t *testing.T) {
	p := guard.ParamsFromEnv()
	data := []byte(prose("keyed", 40))
	k1, k2 := []byte(strings.Repeat("a", 32)), []byte(strings.Repeat("b", 32))
	a, b := guard.KeyedChunks(p, k1, data), guard.KeyedChunks(p, k1, data)
	other := guard.KeyedChunks(p, k2, data)
	plain := guard.Chunks(p, data)
	if len(a) == 0 || len(a) != len(other) || len(a) != len(plain) {
		t.Fatalf("chunk counts differ: %d %d %d", len(a), len(other), len(plain))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatal("same key and chunk must give the same tag")
		}
		if a[i] == other[i] || a[i] == plain[i] {
			t.Fatal("a different key, or no key, must give a different tag")
		}
	}
}

func notesDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "plan.md"), []byte(prose("gamma", 60)), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestKeyedIndexRekeyInvalidatesOldTags(t *testing.T) {
	notes, idxPath := notesDir(t), filepath.Join(t.TempDir(), "guard", "demo.json")
	first, _, err := guard.Rebuild(idxPath, notes, true, false)
	if err != nil || !first.Keyed {
		t.Fatalf("keyed rebuild: %v keyed=%v", err, first.Keyed)
	}
	again, _, _ := guard.Rebuild(idxPath, notes, true, false)
	if strings.Join(first.Hashes, ",") != strings.Join(again.Hashes, ",") {
		t.Fatal("rebuilding with the same key must keep the tags")
	}
	if st, err := os.Stat(guard.KeyPath(idxPath)); err != nil || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
		t.Fatalf("key file must exist with mode 0600: %v", err)
	}
	rotated, _, _ := guard.Rebuild(idxPath, notes, true, true)
	if strings.Join(first.Hashes, ",") == strings.Join(rotated.Hashes, ",") {
		t.Fatal("rotating the key must change every tag")
	}
	text := prose("gamma", 60)
	sc := &guard.Scanner{Idx: rotated, Th: guard.ThresholdsFromEnv()}
	if len(sc.Text(text, "text", notes)) == 0 {
		t.Fatal("the rotated index must still match the notes")
	}
	loaded, _ := guard.LoadIndex(idxPath)
	if loaded == nil || !loaded.Keyed {
		t.Fatal("saved keyed index must load with its key")
	}
	if err := os.Remove(guard.KeyPath(idxPath)); err != nil {
		t.Fatal(err)
	}
	if ix, _ := guard.LoadIndex(idxPath); ix != nil {
		t.Fatal("a keyed index without its key must not load")
	}
}

func TestUnkeyedIndexStaysReadableAndMigrates(t *testing.T) {
	notes, idxPath := notesDir(t), filepath.Join(t.TempDir(), "guard", "demo.json")
	if _, _, err := guard.Rebuild(idxPath, notes, false, false); err != nil {
		t.Fatal(err)
	}
	old, _ := guard.LoadIndex(idxPath)
	if old == nil || old.Keyed {
		t.Fatal("unkeyed index must load as unkeyed")
	}
	t.Setenv(guard.EnvKeyed, "0")
	if ix, rebuilt, _ := guard.Refresh(idxPath, notes); rebuilt || ix.Keyed {
		t.Fatal("with keyed off an unkeyed index is left alone")
	}
	t.Setenv(guard.EnvKeyed, "")
	ix, rebuilt, err := guard.Refresh(idxPath, notes)
	if err != nil || !rebuilt || !ix.Keyed {
		t.Fatalf("refresh must migrate to keyed: err=%v rebuilt=%v keyed=%v", err, rebuilt, ix.Keyed)
	}
	if _, rebuilt, _ := guard.Refresh(idxPath, notes); rebuilt {
		t.Fatal("migration must be idempotent")
	}
}

func TestTextFindingNamesNoteNotText(t *testing.T) {
	notes, idxPath := notesDir(t), filepath.Join(t.TempDir(), "guard", "demo.json")
	ix, _, _ := guard.Rebuild(idxPath, notes, true, false)
	sc := &guard.Scanner{Idx: ix, Th: guard.ThresholdsFromEnv(), Words: []string{"codename-x"}}
	fs := sc.Text(prose("gamma", 30)+" codename-x", "pr-body", notes)
	var sawNote, sawWord bool
	for _, f := range fs {
		sawNote = sawNote || (f.Kind == guard.KindFingerprint && f.Path == "plan.md")
		sawWord = sawWord || f.Kind == guard.KindWord
		if strings.Contains(f.Detail, "codename-x") || strings.Contains(f.Detail, "rotate the credentials") {
			t.Fatalf("finding leaks text: %q", f.Detail)
		}
	}
	if !sawNote || !sawWord {
		t.Fatalf("want note and word findings, got %+v", fs)
	}
}
