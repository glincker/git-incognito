package syncer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/faultinject"
	"github.com/glincker/git-incognito/internal/git"
)

// Journal phases. "merging" means the tool is still resolving files, so a
// crash there is rolled back and redone. "conflict" means the tool finished
// and the user may be editing files, so the merge is resumed, never aborted.
const (
	phaseMerging  = "merging"
	phaseConflict = "conflict"
)

type journal struct {
	Phase   string `json:"phase"`
	Pre     string `json:"pre"`
	Remote  string `json:"remote"`
	Started int64  `json:"started"`
}

// journalPath lives in the checkout's own git dir, never in the notes tree,
// so it is never committed or pushed.
func journalPath(wt string) (string, error) {
	gd, err := git.Run(wt, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", err
	}
	return filepath.Join(gd, "gi-merge-journal.json"), nil
}

func writeJournal(wt string, j journal) error {
	p, err := journalPath(wt)
	if err != nil {
		return err
	}
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func readJournal(wt string) (journal, bool) {
	p, err := journalPath(wt)
	if err != nil {
		return journal{}, false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return journal{}, false
	}
	var j journal
	if json.Unmarshal(b, &j) != nil || (j.Phase != phaseMerging && j.Phase != phaseConflict) {
		// Unreadable journal: treat as a conflict-phase merge, the safe
		// choice because it never discards a file.
		return journal{Phase: phaseConflict}, true
	}
	return j, true
}

func clearJournal(wt string) {
	if p, err := journalPath(wt); err == nil {
		_ = os.Remove(p)
		_ = os.Remove(p + ".tmp")
	}
}

// failpoint ends the process abruptly when GITINCOGNITO_CRASHPOINT names it
// as "syncer.<name>". The old GITINCOGNITO_FAILPOINT form still works.
// Tests use it to kill a merge at an exact step; it is inert otherwise.
func failpoint(name string) {
	faultinject.Point("syncer." + name)
	faultinject.Point(name) // the bare name keeps the old variable working
}

// recoverMerge inspects the journal left by an earlier run and puts the
// checkout in a state where a normal pull can continue. Committed notes are
// never touched: a rollback only resets to the commit recorded before the
// merge began, and local notes were committed before that point.
func recoverMerge(wt string, r *Result) error {
	j, ok := readJournal(wt)
	if !ok {
		return nil
	}
	merging := Merging(wt)
	switch {
	case !merging:
		// Either the merge never started or it committed before the crash.
		clearJournal(wt)
		return nil
	case j.Phase == phaseConflict:
		return nil
	}
	if _, err := git.Run(wt, "merge", "--abort"); err != nil {
		if _, err2 := git.Run(wt, "reset", "-q", "--merge"); err2 != nil {
			return errors.New("interrupted merge could not be rolled back: " + err.Error())
		}
	}
	if Merging(wt) {
		return errors.New("interrupted merge could not be rolled back")
	}
	if j.Pre != "" {
		head, err := git.Run(wt, "rev-parse", "HEAD")
		if err != nil || strings.TrimSpace(head) != j.Pre {
			return errors.New("interrupted merge rolled back to an unexpected commit, leaving it for you to check")
		}
	}
	clearJournal(wt)
	r.Recovered = "rolled-back"
	return nil
}

func newJournal(wt, branch string) journal {
	pre, _ := git.Run(wt, "rev-parse", "HEAD")
	rem, _ := git.Run(wt, "rev-parse", remoteRef(branch))
	return journal{Phase: phaseMerging, Pre: strings.TrimSpace(pre), Remote: strings.TrimSpace(rem), Started: time.Now().Unix()}
}
