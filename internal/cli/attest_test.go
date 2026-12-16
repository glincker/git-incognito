package cli_test

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/attest"
	"github.com/glincker/git-incognito/internal/testutil"
)

type attestKey struct{ priv, signers string }

// newKey makes an ed25519 key in a temp dir and an allowed signers file for it.
func newKey(t *testing.T) attestKey {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen not installed")
	}
	dir := t.TempDir()
	priv := filepath.Join(dir, "id")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "t", "-f", priv).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	pub, err := os.ReadFile(priv + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	signers := filepath.Join(dir, "allowed")
	line := "signer namespaces=\"" + attest.Namespace + "\" " + string(pub)
	if err := os.WriteFile(signers, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	return attestKey{priv, signers}
}

// attestRepo is a linked project with a private plan and a base commit, so
// base..HEAD holds one clean commit.
func attestRepo(t *testing.T) (proj, note, base string) {
	t.Helper()
	proj, note = guarded(t)
	write(t, proj, "main.txt", "hello world\n")
	testutil.Git(t, proj, "add", "main.txt")
	commit(t, proj, "base")
	base = testutil.Git(t, proj, "rev-parse", "HEAD")
	write(t, proj, "feature.txt", "a clean change\n")
	testutil.Git(t, proj, "add", "feature.txt")
	commit(t, proj, "feature")
	return
}

func decodeStatus(t *testing.T, out string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	return m
}

func TestAttestRoundTrip(t *testing.T) {
	k := newKey(t)
	proj, note, base := attestRepo(t)
	if code, out := run(t, proj, "attest", "create", "--range", base+"..HEAD", "--key", k.priv); code != 0 {
		t.Fatalf("create: %d %s", code, out)
	}
	code, out := run(t, proj, "attest", "verify", "--range", base+"..HEAD", "--allowed-signers", k.signers, "--json")
	if code != 0 || decodeStatus(t, out)["status"] != "ok" {
		t.Fatalf("verify: %d %s", code, out)
	}
	// Without --range the receipt's own boundary is used.
	if code, out := run(t, proj, "attest", "verify", "--allowed-signers", k.signers); code != 0 {
		t.Fatalf("verify default: %d %s", code, out)
	}
	raw := testutil.Git(t, proj, "notes", "--ref="+attest.NotesRef, "show", "HEAD")
	env, err := attest.ParseEnvelope([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := base64.StdEncoding.DecodeString(env.Payload)
	for _, bad := range []string{"plan.md", ".incognito", "rotate the credentials", strings.Split(note, "\n")[0], "feature.txt"} {
		if strings.Contains(string(body), bad) || strings.Contains(raw, bad) {
			t.Fatalf("receipt leaks %q", bad)
		}
	}
	pl, err := env.Decode()
	if err != nil || pl.Result != "clean" || len(pl.Commits) != 1 || pl.Head != testutil.Git(t, proj, "rev-parse", "HEAD") || pl.Files != 1 {
		t.Fatalf("payload %+v err %v", pl, err)
	}
}

func TestAttestTamperAndWrongSigner(t *testing.T) {
	k, other := newKey(t), newKey(t)
	proj, _, base := attestRepo(t)
	if code, out := run(t, proj, "attest", "create", "--range", base+"..HEAD", "--key", k.priv); code != 0 {
		t.Fatal(out)
	}
	env, _, err := attest.ReadNote(proj, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	pl, _ := env.Decode()
	pl.Files = 99
	body, _ := json.Marshal(pl)
	tampered := env
	tampered.Payload = base64.StdEncoding.EncodeToString(body)
	tb, _ := tampered.Marshal()
	tf := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(tf, tb, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, proj, "attest", "verify", "--receipt", tf, "--allowed-signers", k.signers, "--json"); code != 2 || decodeStatus(t, out)["status"] != "invalid" {
		t.Fatalf("tamper: %d %s", code, out)
	}
	if code, out := run(t, proj, "attest", "verify", "--allowed-signers", other.signers, "--json"); code != 2 || decodeStatus(t, out)["status"] != "invalid" {
		t.Fatalf("wrong signer: %d %s", code, out)
	}
}

func TestAttestStaleAfterNewCommit(t *testing.T) {
	k := newKey(t)
	proj, _, base := attestRepo(t)
	if code, out := run(t, proj, "attest", "create", "--range", base+"..HEAD", "--key", k.priv); code != 0 {
		t.Fatal(out)
	}
	write(t, proj, "later.txt", "one more\n")
	testutil.Git(t, proj, "add", "later.txt")
	commit(t, proj, "later")
	code, out := run(t, proj, "attest", "verify", "--allowed-signers", k.signers, "--json")
	m := decodeStatus(t, out)
	if code != 2 || m["status"] != "stale" || m["added"] != float64(1) {
		t.Fatalf("stale: %d %s", code, out)
	}
	env, _, err := attest.ReadNote(proj, "HEAD~1")
	if err != nil {
		t.Fatal(err)
	}
	eb, _ := env.Marshal()
	rf := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(rf, eb, 0o600); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, proj, "reset", "-q", "--hard", base)
	write(t, proj, "other.txt", "different history\n")
	testutil.Git(t, proj, "add", "other.txt")
	commit(t, proj, "rewritten")
	if code, out := run(t, proj, "attest", "verify", "--receipt", rf, "--range", base+"..HEAD", "--allowed-signers", k.signers, "--json"); code != 2 || decodeStatus(t, out)["status"] != "invalid" {
		t.Fatalf("rewritten: %d %s", code, out)
	}
}

func TestAttestUnsignedWithoutReceipt(t *testing.T) {
	k := newKey(t)
	proj, _, _ := attestRepo(t)
	if code, out := run(t, proj, "attest", "verify", "--allowed-signers", k.signers, "--json"); code != 2 || decodeStatus(t, out)["status"] != "unsigned" {
		t.Fatalf("unsigned: %d %s", code, out)
	}
}

func TestAttestLeakBlocksCreate(t *testing.T) {
	k := newKey(t)
	proj, note, base := attestRepo(t)
	write(t, proj, "docs.md", note)
	testutil.Git(t, proj, "add", "docs.md")
	commit(t, proj, "oops")
	if code, out := run(t, proj, "attest", "create", "--range", base+"..HEAD", "--key", k.priv); code != 2 || !strings.Contains(out, "no receipt created") {
		t.Fatalf("leak: %d %s", code, out)
	}
	if out, _ := exec.Command("git", "-C", proj, "for-each-ref", attest.NotesRef).Output(); len(out) != 0 {
		t.Fatalf("notes ref exists after a leak: %s", out)
	}
}

func TestAttestPublishPushesOnlyNotesRef(t *testing.T) {
	k := newKey(t)
	proj, _, base := attestRepo(t)
	remote := testutil.BareRemote(t)
	testutil.Git(t, proj, "remote", "add", "origin", remote)
	if code, out := run(t, proj, "attest", "create", "--range", base+"..HEAD", "--key", k.priv); code != 0 {
		t.Fatal(out)
	}
	if refs := testutil.Git(t, remote, "for-each-ref"); refs != "" {
		t.Fatalf("create pushed something: %s", refs)
	}
	if code, out := run(t, proj, "attest", "publish"); code == 0 {
		t.Fatalf("publish without --remote must fail: %s", out)
	}
	if code, out := run(t, proj, "attest", "publish", "--remote", "origin"); code != 0 {
		t.Fatalf("publish: %d %s", code, out)
	}
	refs := strings.Fields(testutil.Git(t, remote, "for-each-ref", "--format=%(refname)"))
	if len(refs) != 1 || refs[0] != attest.NotesRef {
		t.Fatalf("remote refs: %v", refs)
	}
}
