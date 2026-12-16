package space

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/glincker/git-incognito/internal/git"
)

func notesRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	d := t.TempDir()
	if _, err := git.Run(d, "init", "-q", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	return d
}

func newKey(t *testing.T) (path, pub string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "age.key")
	pub, err := GenerateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	return path, pub
}

func write(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSealOpenRoundTripAndNoChurn(t *testing.T) {
	notes := notesRepo(t)
	key, pub := newKey(t)
	s, _ := New(notes, "team")
	if _, err := Create(s, CreateOptions{Owner: pub}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(s.ClearDir(), "a.md"), "alpha secret")
	write(t, filepath.Join(s.ClearDir(), "sub", "b.md"), "beta secret")
	res, err := Seal(s)
	if err != nil || res.Sealed != 2 {
		t.Fatalf("seal: %+v %v", res, err)
	}
	before := snapshot(t, s.SealedDir())
	res, err = Seal(s)
	if err != nil || res.Sealed != 0 || res.Unchanged != 2 {
		t.Fatalf("second seal should not churn: %+v %v", res, err)
	}
	if after := snapshot(t, s.SealedDir()); before != after {
		t.Fatal("sealed bytes changed without a note change")
	}
	// A fresh checkout opens what the sealed folder holds.
	other, _ := New(notes, "team")
	if err := os.RemoveAll(other.ClearDir()); err != nil {
		t.Fatal(err)
	}
	ores, err := Open(other, key)
	if err != nil || ores.Opened != 2 {
		t.Fatalf("open: %+v %v", ores, err)
	}
	b, _ := os.ReadFile(filepath.Join(s.ClearDir(), "sub", "b.md"))
	if string(b) != "beta secret" {
		t.Fatalf("got %q", b)
	}
	// Edit one note: exactly one file changes.
	write(t, filepath.Join(s.ClearDir(), "a.md"), "alpha v2")
	res, _ = Seal(s)
	if res.Sealed != 1 || res.Unchanged != 1 {
		t.Fatalf("edit: %+v", res)
	}
	// Remove one note: its ciphertext goes too.
	_ = os.Remove(filepath.Join(s.ClearDir(), "a.md"))
	res, _ = Seal(s)
	if res.Removed != 1 {
		t.Fatalf("remove: %+v", res)
	}
}

func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var sb strings.Builder
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		b, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		sb.WriteString(e.Name() + ":" + string(b) + "\n")
	}
	return sb.String()
}

func TestSealedFilesHoldNoClearText(t *testing.T) {
	notes := notesRepo(t)
	_, pub := newKey(t)
	s, _ := New(notes, "team")
	_, _ = Create(s, CreateOptions{Owner: pub})
	write(t, filepath.Join(s.ClearDir(), "payroll.md"), "TOP-SECRET-MARKER")
	if _, err := Seal(s); err != nil {
		t.Fatal(err)
	}
	snap := snapshot(t, s.SealedDir())
	if strings.Contains(snap, "TOP-SECRET-MARKER") || strings.Contains(snap, "payroll") {
		t.Fatal("clear text or file name leaked into sealed output")
	}
}

func TestRemoveRecipientLocksNewContent(t *testing.T) {
	notes := notesRepo(t)
	ownerKey, ownerPub := newKey(t)
	bobKey, bobPub := newKey(t)
	s, _ := New(notes, "team")
	if _, err := Create(s, CreateOptions{Owner: ownerPub, Recipients: []string{bobPub}}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(s.ClearDir(), "a.md"), "one")
	if _, err := Seal(s); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(s, bobKey); err != nil {
		t.Fatalf("bob should read before removal: %v", err)
	}
	if _, res, err := RemoveRecipient(s, bobPub); err != nil || res.Sealed != 1 {
		t.Fatalf("rm: %+v %v", res, err)
	}
	if _, err := Open(s, bobKey); err == nil {
		t.Fatal("removed recipient can still open new ciphertext")
	}
	if _, err := Open(s, ownerKey); err != nil {
		t.Fatalf("owner lost access: %v", err)
	}
	if _, _, err := RemoveRecipient(s, ownerPub); err == nil {
		t.Fatal("owner must not be removable")
	}
}

func TestAddRecipientThenSeal(t *testing.T) {
	notes := notesRepo(t)
	_, ownerPub := newKey(t)
	carolKey, carolPub := newKey(t)
	s, _ := New(notes, "team")
	_, _ = Create(s, CreateOptions{Owner: ownerPub})
	write(t, filepath.Join(s.ClearDir(), "a.md"), "one")
	_, _ = Seal(s)
	if _, ch, err := AddRecipient(s, carolPub); err != nil || !ch {
		t.Fatalf("add: %v %v", ch, err)
	}
	res, _ := Seal(s)
	if res.Sealed != 1 {
		t.Fatalf("adding a recipient must re-encrypt: %+v", res)
	}
	if _, err := Open(s, carolKey); err != nil {
		t.Fatalf("carol cannot open: %v", err)
	}
}

func TestSSHKeyRecipient(t *testing.T) {
	notes := notesRepo(t)
	_, ownerPub := newKey(t)
	pk, sk, _ := ed25519.GenerateKey(rand.Reader)
	sshPub, _ := ssh.NewPublicKey(pk)
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))) + " me@laptop"
	blk, err := ssh.MarshalPrivateKey(sk, "")
	if err != nil {
		t.Fatal(err)
	}
	idPath := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(idPath, pem.EncodeToMemory(blk), 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := New(notes, "team")
	m, err := Create(s, CreateOptions{Owner: ownerPub, Recipients: []string{line}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(m.Recipients, "|"), "me@laptop") {
		t.Fatal("comment should be stripped")
	}
	write(t, filepath.Join(s.ClearDir(), "a.md"), "via ssh")
	_, _ = Seal(s)
	if err := os.Remove(filepath.Join(s.ClearDir(), "a.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(s, idPath); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(s.ClearDir(), "a.md")); string(b) != "via ssh" {
		t.Fatalf("got %q", b)
	}
}

func TestSafeJoinRejectsEscapes(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"../x", "/abs", "a/../../x", "", ".", ManifestFile, stateFile} {
		if _, err := safeJoin(root, bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("no symlinks")
	}
	if _, err := safeJoin(root, "link/x.md"); err == nil {
		t.Error("symlinked parent should be rejected")
	}
}

func TestSymlinksAreNotSealed(t *testing.T) {
	notes := notesRepo(t)
	_, pub := newKey(t)
	s, _ := New(notes, "team")
	_, _ = Create(s, CreateOptions{Owner: pub})
	target := filepath.Join(t.TempDir(), "outside.txt")
	write(t, target, "outside")
	if err := os.Symlink(target, filepath.Join(s.ClearDir(), "l.md")); err != nil {
		t.Skip("no symlinks")
	}
	res, err := Seal(s)
	if err != nil || res.Sealed != 0 || res.Skipped != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestManifestRoundTrip(t *testing.T) {
	m := Manifest{Name: "x", Owner: "age1a", Salt: "ab", Recipients: []string{"age1a", "ssh-ed25519 AAAA"}}
	got, err := ParseManifest(m.Marshal())
	if err != nil || got.Owner != m.Owner || len(got.Recipients) != 2 || got.Recipients[1] != m.Recipients[1] {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := ParseManifest([]byte("name = \"x\"\n")); err == nil {
		t.Fatal("incomplete manifest accepted")
	}
}
