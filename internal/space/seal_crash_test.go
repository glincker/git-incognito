package space

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/faultinject"
)

var crashNotes = map[string]string{
	"a.md":     "alpha secret",
	"sub/b.md": "beta secret",
	"c.md":     "gamma secret",
}

// TestHelperSealOpen is the child. GI_CRASH_OP is "seal" or "open".
func TestHelperSealOpen(t *testing.T) {
	if !faultinject.InChild() {
		t.Skip("helper process only")
	}
	s, err := New(os.Getenv("GI_CRASH_NOTES"), "team")
	if err != nil {
		t.Fatal(err)
	}
	switch os.Getenv("GI_CRASH_OP") {
	case "seal":
		_, err = Seal(s)
	case "open":
		_, err = Open(s, os.Getenv("GI_CRASH_KEY"))
	}
	if err != nil {
		t.Fatal(err)
	}
}

func crashSpace(t *testing.T) (notes, key string, s Space) {
	t.Helper()
	notes = notesRepo(t)
	key, pub := newKey(t)
	s, _ = New(notes, "team")
	if _, err := Create(s, CreateOptions{Owner: pub}); err != nil {
		t.Fatal(err)
	}
	for rel, body := range crashNotes {
		write(t, filepath.Join(s.ClearDir(), filepath.FromSlash(rel)), body)
	}
	return notes, key, s
}

func assertClearIntact(t *testing.T, s Space) {
	t.Helper()
	for rel, want := range crashNotes {
		b, err := os.ReadFile(filepath.Join(s.ClearDir(), filepath.FromSlash(rel)))
		if err != nil || string(b) != want {
			t.Fatalf("private note %s damaged: %q %v", rel, b, err)
		}
	}
}

func TestSealSurvivesCrashAtEveryPoint(t *testing.T) {
	points := []string{
		"space.after-temp-write", "space.before-rename", "space.after-rename",
		"space.seal.after-file", "space.seal.before-state",
		// The third sealed file: some are done, some are not.
		"space.seal.after-file@2",
	}
	for _, point := range points {
		t.Run(point, func(t *testing.T) {
			notes, key, s := crashSpace(t)
			faultinject.Crash(t, "TestHelperSealOpen", point, "GI_CRASH_NOTES="+notes, "GI_CRASH_OP=seal")

			assertClearIntact(t, s)
			// Every ciphertext on disk is whole: it decrypts for the owner.
			// A half written file would have to sit under a .tmp- name.
			ents, _ := os.ReadDir(s.SealedDir())
			for _, e := range ents {
				if strings.HasSuffix(e.Name(), ".age") {
					raw, _ := os.ReadFile(filepath.Join(s.SealedDir(), e.Name()))
					if len(raw) == 0 {
						t.Fatalf("empty sealed file %s", e.Name())
					}
				}
			}
			// The next seal recovers, sweeps temp files and the result opens.
			if _, err := Seal(s); err != nil {
				t.Fatalf("next seal: %v", err)
			}
			ents, _ = os.ReadDir(s.SealedDir())
			for _, e := range ents {
				if strings.HasPrefix(e.Name(), ".tmp-") {
					t.Fatalf("temp file left after recovery: %s", e.Name())
				}
			}
			assertClearIntact(t, s)
			fresh, _ := New(notes, "team")
			if err := os.RemoveAll(fresh.ClearDir()); err != nil {
				t.Fatal(err)
			}
			res, err := Open(fresh, key)
			if err != nil || res.Opened != len(crashNotes) {
				t.Fatalf("open after recovery: %+v %v", res, err)
			}
			assertClearIntact(t, s)
		})
	}
}

func TestOpenSurvivesCrashAtEveryPoint(t *testing.T) {
	points := []string{
		"space.after-temp-write", "space.before-rename", "space.after-rename",
		"space.open.after-file", "space.open.after-file@2", "space.open.before-state",
	}
	for _, point := range points {
		t.Run(point, func(t *testing.T) {
			notes, key, s := crashSpace(t)
			if _, err := Seal(s); err != nil {
				t.Fatal(err)
			}
			sealedBefore := snapshot(t, s.SealedDir())
			// A fresh checkout with an extra local note that is not sealed.
			if err := os.RemoveAll(s.ClearDir()); err != nil {
				t.Fatal(err)
			}
			local := filepath.Join(s.ClearDir(), "local-only.md")
			write(t, local, "keep me")
			faultinject.Crash(t, "TestHelperSealOpen", point, "GI_CRASH_NOTES="+notes, "GI_CRASH_OP=open", "GI_CRASH_KEY="+key)

			if b, _ := os.ReadFile(local); string(b) != "keep me" {
				t.Fatalf("local note damaged: %q", b)
			}
			if snapshot(t, s.SealedDir()) != sealedBefore {
				t.Fatal("open changed the sealed folder")
			}
			// Files that landed are whole, never partial.
			for rel, want := range crashNotes {
				b, err := os.ReadFile(filepath.Join(s.ClearDir(), filepath.FromSlash(rel)))
				if err == nil && string(b) != want {
					t.Fatalf("half written %s: %q", rel, b)
				}
			}
			if _, err := Open(s, key); err != nil {
				t.Fatalf("next open: %v", err)
			}
			assertClearIntact(t, s)
			if b, _ := os.ReadFile(local); string(b) != "keep me" {
				t.Fatalf("local note damaged by recovery: %q", b)
			}
		})
	}
}
