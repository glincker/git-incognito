package syncer

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/registry"
	"github.com/glincker/git-incognito/internal/testutil"
)

func commitAll(t *testing.T, dir, msg string) {
	t.Helper()
	testutil.Git(t, dir, "add", "-A")
	testutil.Git(t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", msg)
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// diverged builds a project whose notes checkout has an uncommitted local edit,
// a new private note, and a remote that changed another part of the same file.
func diverged(t *testing.T) registry.Project {
	t.Helper()
	testutil.Setup(t)
	remote := testutil.BareRemote(t)
	root := t.TempDir()
	proj := filepath.Join(root, "proj")
	other := filepath.Join(root, "other")
	testutil.Git(t, "", "clone", "-q", remote, filepath.Join(proj, ".incognito"))
	testutil.Git(t, "", "clone", "-q", remote, other)
	a := filepath.Join(proj, ".incognito")
	for _, d := range []string{a, other} {
		testutil.Git(t, d, "checkout", "-q", "-B", "main")
	}
	write(t, filepath.Join(a, "note.md"), "one\n\ntwo\n\nthree\n")
	commitAll(t, a, "base")
	testutil.Git(t, a, "push", "-q", "-u", "origin", "main")
	testutil.Git(t, other, "pull", "-q", "origin", "main")
	write(t, filepath.Join(other, "note.md"), "ONE remote\n\ntwo\n\nthree\n")
	commitAll(t, other, "remote edit")
	testutil.Git(t, other, "push", "-q", "origin", "main")
	write(t, filepath.Join(a, "note.md"), "one\n\ntwo\n\nTHREE local\n")
	write(t, filepath.Join(a, "private.md"), "secret note\n")
	return registry.Project{Name: "p", Path: proj, Branch: "main"}
}

// TestHelperPull is the child process: it runs one pull and may be killed by a failpoint.
func TestHelperPull(t *testing.T) {
	dir := os.Getenv("GI_HELPER_PROJECT")
	if dir == "" {
		t.Skip("helper process only")
	}
	Pull(os.Getenv("GITINCOGNITO_HOME"), registry.Project{Name: "p", Path: dir, Branch: "main"}, false)
}

func crashPull(t *testing.T, p registry.Project, fp string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperPull$")
	cmd.Env = append(os.Environ(), "GI_HELPER_PROJECT="+p.Path, "GITINCOGNITO_FAILPOINT="+fp)
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 137 {
		t.Fatalf("child did not die at %s: %v", fp, err)
	}
}

func TestInterruptedMergeIsRolledBackAndRedone(t *testing.T) {
	for _, tc := range []struct {
		fp         string
		wantRecov  string
		midMerging bool
	}{
		{"after-journal", "", false},
		{"after-merge-start", "rolled-back", true},
		{"after-resolve", "rolled-back", true},
	} {
		t.Run(tc.fp, func(t *testing.T) {
			p := diverged(t)
			wt := filepath.Join(p.Path, ".incognito")
			crashPull(t, p, tc.fp)
			if _, ok := readJournal(wt); !ok {
				t.Fatal("journal missing after crash")
			}
			if Merging(wt) != tc.midMerging {
				t.Fatalf("Merging=%v want %v", Merging(wt), tc.midMerging)
			}
			r := Pull(os.Getenv("GITINCOGNITO_HOME"), p, false)
			if r.Error != "" || r.Pulled != "merged" || r.Recovered != tc.wantRecov {
				t.Fatalf("result %+v", r)
			}
			if _, ok := readJournal(wt); ok {
				t.Fatal("journal not cleared")
			}
			if Merging(wt) {
				t.Fatal("still merging")
			}
			b, _ := os.ReadFile(filepath.Join(wt, "note.md"))
			if string(b) != "ONE remote\n\ntwo\n\nTHREE local\n" {
				t.Fatalf("note.md lost an edit: %q", b)
			}
			if b, _ := os.ReadFile(filepath.Join(wt, "private.md")); string(b) != "secret note\n" {
				t.Fatalf("private note lost: %q", b)
			}
			if out, _ := git.Run(wt, "status", "--porcelain"); out != "" {
				t.Fatalf("dirty tree: %s", out)
			}
		})
	}
}

func TestConflictPhaseMergeIsResumedNotAborted(t *testing.T) {
	p := diverged(t)
	wt := filepath.Join(p.Path, ".incognito")
	crashPull(t, p, "after-resolve")
	j, _ := readJournal(wt)
	j.Phase = phaseConflict
	if err := writeJournal(wt, j); err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := recoverMerge(wt, &r); err != nil {
		t.Fatal(err)
	}
	if !Merging(wt) || r.Recovered != "" {
		t.Fatalf("conflict phase must be left alone: merging=%v recovered=%q", Merging(wt), r.Recovered)
	}
	r = Pull(os.Getenv("GITINCOGNITO_HOME"), p, false)
	if r.Pulled != "merged" || r.Error != "" {
		t.Fatalf("resume failed: %+v", r)
	}
}

func TestJournalLivesOutsideNotesTree(t *testing.T) {
	p := diverged(t)
	wt := filepath.Join(p.Path, ".incognito")
	crashPull(t, p, "after-journal")
	jp, err := journalPath(wt)
	if err != nil || strings.HasPrefix(jp, wt+string(os.PathSeparator)) && !strings.Contains(jp, ".git") {
		t.Fatalf("journal path %q", jp)
	}
	if out, _ := git.Run(wt, "status", "--porcelain"); strings.Contains(out, "journal") {
		t.Fatalf("journal visible to git: %s", out)
	}
}

func TestLockLeftByDeadProcessIsTakenOver(t *testing.T) {
	if os.PathSeparator == '\\' {
		t.Skip("pid check is unix only")
	}
	home := testutil.Setup(t)
	if err := os.MkdirAll(filepath.Join(home, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(os.Args[0], "-test.run=^$")
	if err := c.Run(); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, "state", "p.lock"), strconv.Itoa(c.Process.Pid)+"\n")
	unlock, err := acquire(home, "p")
	if err != nil {
		t.Fatalf("dead owner should not block: %v", err)
	}
	unlock()
}
