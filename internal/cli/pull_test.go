package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/testutil"
)

type machine struct{ home, proj string }

func (m machine) run(t *testing.T, args ...string) (int, string) {
	t.Helper()
	t.Setenv("GITINCOGNITO_HOME", m.home)
	return run(t, m.proj, args...)
}

func (m machine) notes() string { return filepath.Join(m.proj, ".incognito") }

func (m machine) write(t *testing.T, name, body string) {
	t.Helper()
	writeNote(t, m.proj, name, body)
}

func (m machine) read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(m.notes(), name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (m machine) git(t *testing.T, args ...string) string {
	t.Helper()
	return testutil.Git(t, m.notes(), args...)
}

// twoMachines links one project on machine a, then restores the same notes
// branch on machine b from the shared bare remote.
func twoMachines(t *testing.T) (a, b machine, remote string) {
	t.Helper()
	homeA, remote, projA := linked(t)
	a = machine{homeA, projA}
	a.write(t, "seed.md", "seed\n")
	if code, out := a.run(t, "sync"); code != 0 {
		t.Fatal(out)
	}
	homeB := filepath.Join(t.TempDir(), "homeB")
	b = machine{homeB, testutil.Project(t, "demo")}
	t.Setenv("GITINCOGNITO_HOME", homeB)
	// restore clones the store first, then fails to find this path in the
	// registry, so point the cloned entry at machine b's checkout.
	run(t, b.proj, "restore", "--remote", remote)
	reg := filepath.Join(homeB, "store", "registry.yml")
	raw, err := os.ReadFile(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(reg, []byte(strings.ReplaceAll(string(raw), projA, b.proj)), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := b.run(t, "restore"); code != 0 {
		t.Fatal(out)
	}
	if code, out := b.run(t, "sync"); code != 0 {
		t.Fatal(out)
	}
	return
}

const threeParas = "# Title\n\nalpha one\n\nbeta one\n\ngamma one\n"

func seedThree(t *testing.T, a, b machine) {
	t.Helper()
	a.write(t, "n.md", threeParas)
	if code, out := a.run(t, "sync"); code != 0 {
		t.Fatal(out)
	}
	if code, out := b.run(t, "pull"); code != 0 {
		t.Fatal(out)
	}
}

func reachable(t *testing.T, m machine, sha string) bool {
	t.Helper()
	_, err := git.Run(m.notes(), "merge-base", "--is-ancestor", sha, "HEAD")
	return err == nil
}

func TestPullFastForward(t *testing.T) {
	a, b, _ := twoMachines(t)
	a.write(t, "new.md", "hello\n")
	a.run(t, "sync")
	code, out := b.run(t, "pull", "--json")
	if code != 0 || !strings.Contains(out, `"pulled":"fast-forward"`) {
		t.Fatal(code, out)
	}
	if b.read(t, "new.md") != "hello\n" {
		t.Fatal("file not pulled")
	}
}

func TestDisjointEditsMergeCleanly(t *testing.T) {
	a, b, _ := twoMachines(t)
	seedThree(t, a, b)
	a.write(t, "n.md", strings.Replace(threeParas, "alpha one", "alpha from A", 1))
	b.write(t, "n.md", strings.Replace(threeParas, "gamma one", "gamma from B", 1))
	if code, out := a.run(t, "sync"); code != 0 {
		t.Fatal(out)
	}
	if code, out := b.run(t, "sync"); code != 0 {
		t.Fatal(out)
	}
	got := b.read(t, "n.md")
	if !strings.Contains(got, "alpha from A") || !strings.Contains(got, "gamma from B") || strings.Contains(got, "<<<<<<<") {
		t.Fatalf("bad merge:\n%s", got)
	}
	if code, out := a.run(t, "pull"); code != 0 {
		t.Fatal(out)
	}
	if a.read(t, "n.md") != got {
		t.Fatal("machines differ after sync")
	}
}

func TestSameParagraphConflictKeepsBoth(t *testing.T) {
	a, b, _ := twoMachines(t)
	seedThree(t, a, b)
	a.write(t, "n.md", strings.Replace(threeParas, "beta one", "beta from A", 1))
	b.write(t, "n.md", strings.Replace(threeParas, "beta one", "beta from B", 1))
	a.run(t, "sync")
	code, out := b.run(t, "sync")
	if code != 2 {
		t.Fatalf("want exit 2, got %d: %s", code, out)
	}
	got := b.read(t, "n.md")
	for _, want := range []string{"<<<<<<< local", "beta from B", "=======", "beta from A", ">>>>>>> remote", "alpha one", "gamma one"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in\n%s", want, got)
		}
	}
	_, st := b.run(t, "status")
	if !strings.Contains(st, "conflicts: 1") || !strings.Contains(st, "n.md") {
		t.Fatal(st)
	}
	if code, _ := b.run(t, "sync"); code != 2 {
		t.Fatalf("re-run without edits must still exit 2, got %d", code)
	}
	b.write(t, "n.md", strings.Replace(threeParas, "beta one", "beta from A and B", 1))
	if code, out := b.run(t, "sync", "--resolve"); code != 0 {
		t.Fatal(code, out)
	}
	if code, out := a.run(t, "pull"); code != 0 || !strings.Contains(a.read(t, "n.md"), "A and B") {
		t.Fatal(code, out)
	}
	if _, st := b.run(t, "status"); strings.Contains(st, "conflicts") {
		t.Fatal(st)
	}
}

func TestPlainRerunFinishesAfterEdit(t *testing.T) {
	a, b, _ := twoMachines(t)
	seedThree(t, a, b)
	a.write(t, "n.md", strings.Replace(threeParas, "beta one", "beta A", 1))
	b.write(t, "n.md", strings.Replace(threeParas, "beta one", "beta B", 1))
	a.run(t, "sync")
	b.run(t, "sync")
	b.write(t, "n.md", threeParas)
	if code, out := b.run(t, "sync"); code != 0 {
		t.Fatal(code, out)
	}
	if b.git(t, "status", "--porcelain") != "" {
		t.Fatal("tree not clean")
	}
}

func TestNoHistoryLoss(t *testing.T) {
	a, b, _ := twoMachines(t)
	seedThree(t, a, b)
	a.write(t, "n.md", strings.Replace(threeParas, "alpha one", "alpha A", 1))
	b.write(t, "n.md", strings.Replace(threeParas, "gamma one", "gamma B", 1))
	a.run(t, "sync")
	shaA := a.git(t, "rev-parse", "HEAD")
	b.run(t, "sync")
	shaB := b.git(t, "rev-parse", "HEAD^2")
	if !reachable(t, b, shaA) {
		t.Fatal("remote commit lost")
	}
	if b.git(t, "rev-list", "--parents", "-n1", "HEAD") == "" || !reachable(t, b, shaB) {
		t.Fatal("local commit lost")
	}
	if got := b.git(t, "rev-list", "--count", "HEAD^1.."+shaA); got == "" {
		t.Fatal("no merge")
	}
}

func TestDeleteVersusEditKeepsEdit(t *testing.T) {
	a, b, _ := twoMachines(t)
	a.write(t, "d.md", "one\n\ntwo\n")
	a.run(t, "sync")
	b.run(t, "pull")
	if err := os.Remove(filepath.Join(a.notes(), "d.md")); err != nil {
		t.Fatal(err)
	}
	a.run(t, "sync")
	b.write(t, "d.md", "one\n\ntwo edited\n")
	code, out := b.run(t, "sync")
	if code != 0 || !strings.Contains(out, "kept-edit-over-delete") {
		t.Fatal(code, out)
	}
	if b.read(t, "d.md") != "one\n\ntwo edited\n" {
		t.Fatal("edit lost")
	}
}

func TestRenameMergesWithOtherEdit(t *testing.T) {
	a, b, _ := twoMachines(t)
	seedThree(t, a, b)
	testutil.Git(t, a.notes(), "mv", "n.md", "renamed.md")
	a.run(t, "sync")
	b.write(t, "other.md", "side note\n")
	if code, out := b.run(t, "sync"); code != 0 {
		t.Fatal(code, out)
	}
	if b.read(t, "renamed.md") != threeParas || b.read(t, "other.md") != "side note\n" {
		t.Fatal("rename or edit lost")
	}
	if _, err := os.Stat(filepath.Join(b.notes(), "n.md")); err == nil {
		t.Fatal("old name still present")
	}
}

func TestBinaryKeepsBothCopies(t *testing.T) {
	a, b, _ := twoMachines(t)
	a.write(t, "pic.bin", "\x00a1")
	a.run(t, "sync")
	b.run(t, "pull")
	a.write(t, "pic.bin", "\x00a2")
	b.write(t, "pic.bin", "\x00b2")
	a.run(t, "sync")
	code, out := b.run(t, "sync")
	if code != 0 || !strings.Contains(out, "copies:") {
		t.Fatal(code, out)
	}
	if b.read(t, "pic.bin") != "\x00b2" {
		t.Fatal("local copy changed")
	}
	matches, _ := filepath.Glob(filepath.Join(b.notes(), "pic.remote-*.bin"))
	if len(matches) != 1 {
		t.Fatalf("want one remote copy, got %v", matches)
	}
	if got, _ := os.ReadFile(matches[0]); string(got) != "\x00a2" {
		t.Fatal("remote copy wrong")
	}
}

func TestOversizeFileKeepsBothCopies(t *testing.T) {
	t.Setenv("GITINCOGNITO_SYNC_MERGE_MAX_BYTES", "64")
	a, b, _ := twoMachines(t)
	big := strings.Repeat("x\n\n", 40)
	a.write(t, "big.md", big)
	a.run(t, "sync")
	b.run(t, "pull")
	a.write(t, "big.md", big+"from a\n")
	b.write(t, "big.md", big+"from b\n")
	a.run(t, "sync")
	if code, out := b.run(t, "sync"); code != 0 || !strings.Contains(out, "copies:") {
		t.Fatal(code, out)
	}
}

func TestSyncIsIdempotent(t *testing.T) {
	a, b, _ := twoMachines(t)
	seedThree(t, a, b)
	a.write(t, "n.md", strings.Replace(threeParas, "alpha one", "alpha A", 1))
	b.write(t, "n.md", strings.Replace(threeParas, "gamma one", "gamma B", 1))
	a.run(t, "sync")
	b.run(t, "sync")
	head := b.git(t, "rev-parse", "HEAD")
	for i := 0; i < 2; i++ {
		if code, out := b.run(t, "sync", "--force"); code != 0 {
			t.Fatal(out)
		}
	}
	if b.git(t, "rev-parse", "HEAD") != head {
		t.Fatal("re-run created commits")
	}
}

func TestPullDryRunWritesNothing(t *testing.T) {
	a, b, _ := twoMachines(t)
	seedThree(t, a, b)
	a.write(t, "n.md", strings.Replace(threeParas, "beta one", "beta A", 1))
	a.run(t, "sync")
	b.write(t, "n.md", strings.Replace(threeParas, "beta one", "beta B", 1))
	head := b.git(t, "rev-parse", "HEAD")
	before := b.read(t, "n.md")
	code, out := b.run(t, "pull", "--dry-run", "--json")
	if code != 0 || !strings.Contains(out, `"dry_run":true`) {
		t.Fatal(code, out)
	}
	if b.git(t, "rev-parse", "HEAD") != head || b.read(t, "n.md") != before {
		t.Fatal("dry run changed notes")
	}
	if _, err := os.Stat(filepath.Join(b.notes(), ".git")); err != nil {
		t.Fatal(err)
	}
	if got := b.git(t, "status", "--porcelain"); got != "M n.md" && got != " M n.md" {
		t.Fatalf("dirty state changed: %q", got)
	}
}

func TestStatusShowsBehindAndDiverged(t *testing.T) {
	a, b, _ := twoMachines(t)
	a.write(t, "x.md", "x\n")
	a.run(t, "sync")
	testutil.Git(t, b.notes(), "fetch", "-q", "origin")
	_, out := b.run(t, "status", "--json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatal(err, out)
	}
	if rows[0]["behind"].(float64) != 1 || rows[0]["diverged"].(bool) {
		t.Fatal(out)
	}
	b.write(t, "y.md", "y\n")
	testutil.Git(t, b.notes(), "add", "-A")
	testutil.Git(t, b.notes(), "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "local")
	_, out = b.run(t, "status")
	if !strings.Contains(out, "diverged=true") {
		t.Fatal(out)
	}
}

func TestSyncLockContention(t *testing.T) {
	home, _, proj := linked(t)
	t.Setenv("GITINCOGNITO_SYNC_LOCK_WAIT_SECS", "0")
	lock := filepath.Join(home, "state", "demo.lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, proj, "sync"); code != 1 || !strings.Contains(out, "another sync") {
		t.Fatal(code, out)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if code, out := run(t, proj, "sync"); code != 0 {
		t.Fatalf("stale lock must be taken over: %d %s", code, out)
	}
	if _, err := os.Stat(lock); err == nil {
		t.Fatal("lock not released")
	}
}

func TestSyncPullCanBeDisabled(t *testing.T) {
	a, b, _ := twoMachines(t)
	a.write(t, "n.md", "from a\n")
	a.run(t, "sync")
	t.Setenv("GITINCOGNITO_SYNC_PULL", "0")
	b.write(t, "m.md", "from b\n")
	if code, out := b.run(t, "sync"); code != 1 {
		t.Fatalf("push of a diverged branch must fail without pull, got %d %s", code, out)
	}
	t.Setenv("GITINCOGNITO_SYNC_PULL", "1")
	if code, out := b.run(t, "sync"); code != 0 {
		t.Fatal(code, out)
	}
}

func TestPullFromLinkedWorktree(t *testing.T) {
	a, b, _ := twoMachines(t)
	wt := secondTree(t, b.proj)
	t.Setenv("GITINCOGNITO_HOME", b.home)
	if code, out := run(t, wt, "worktree", "link"); code != 0 {
		t.Fatal(out)
	}
	a.write(t, "w.md", "w\n")
	a.run(t, "sync")
	t.Setenv("GITINCOGNITO_HOME", b.home)
	if code, out := run(t, wt, "pull"); code != 0 {
		t.Fatal(code, out)
	}
	if b.read(t, "w.md") != "w\n" {
		t.Fatal("not pulled through the worktree")
	}
}

func TestPullDedicatedStore(t *testing.T) {
	home := testutil.Setup(t)
	remote := testutil.BareRemote(t)
	dedicated := testutil.BareRemote(t)
	proj := testutil.Project(t, "demo")
	if code, out := run(t, proj, "init", "--remote", remote); code != 0 {
		t.Fatal(out)
	}
	if code, out := run(t, proj, "link", "--store", "dedicated", "--remote", dedicated); code != 0 {
		t.Fatal(out)
	}
	writeNote(t, proj, "a.md", "a\n")
	if code, out := run(t, proj, "sync"); code != 0 {
		t.Fatal(out)
	}
	clone := filepath.Join(t.TempDir(), "c")
	testutil.Git(t, "", "clone", "-q", dedicated, clone)
	testutil.Git(t, clone, "checkout", "-q", "proj/demo")
	if err := os.WriteFile(filepath.Join(clone, "b.md"), []byte("b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testutil.Git(t, clone, "add", "-A")
	testutil.Git(t, clone, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "b")
	testutil.Git(t, clone, "push", "-q", "origin", "proj/demo")
	t.Setenv("GITINCOGNITO_HOME", home)
	if code, out := run(t, proj, "pull"); code != 0 {
		t.Fatal(code, out)
	}
	if _, err := os.Stat(filepath.Join(proj, ".incognito", "b.md")); err != nil {
		t.Fatal("dedicated pull failed")
	}
}
