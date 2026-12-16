package syncer

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/registry"
)

type Result struct {
	Name      string `json:"name"`
	Committed bool   `json:"committed"`
	Pushed    bool   `json:"pushed"`
	Skipped   string `json:"skipped,omitempty"`
	// Recovered is set when an interrupted merge was found and rolled back.
	Recovered string `json:"recovered,omitempty"`
	Error     string `json:"error,omitempty"`
	// Pulled is the pull outcome: up-to-date, fast-forward, merged, conflict, no-remote.
	Pulled    string   `json:"pulled,omitempty"`
	Ahead     int      `json:"ahead,omitempty"`
	Behind    int      `json:"behind,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	Copies    []string `json:"copies,omitempty"`
	Kept      []string `json:"kept,omitempty"`
	Overlap   []string `json:"overlap,omitempty"`
	DryRun    bool     `json:"dry_run,omitempty"`
}

// Options tunes one sync run.
type Options struct {
	Pull    bool
	Resolve bool
}

// DebounceFromEnv reads the minimum gap between syncs. Default 60 seconds.
func DebounceFromEnv() time.Duration {
	secs := 60
	if v := envvar.Get("GITINCOGNITO_SYNC_DEBOUNCE_SECS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			secs = n
		}
	}
	return time.Duration(secs) * time.Second
}

func statePath(home, name string) string { return filepath.Join(home, "state", name+".last") }

func LastSync(home, name string) (time.Time, bool) {
	b, err := os.ReadFile(statePath(home, name))
	if err != nil {
		return time.Time{}, false
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return time.Time{}, false
	}
	return time.Unix(ts, 0), true
}

// Ahead counts local commits not on the remote (all commits when no upstream).
func Ahead(wt string) int {
	out, err := git.Run(wt, "rev-list", "--count", "@{u}..HEAD")
	if err != nil {
		out, err = git.Run(wt, "rev-list", "--count", "HEAD")
		if err != nil {
			return 0
		}
	}
	n, _ := strconv.Atoi(out)
	return n
}

// Sync commits notes, pulls remote changes and pushes, with pull taken from
// GITINCOGNITO_SYNC_PULL.
func Sync(home string, p registry.Project, debounce time.Duration, now time.Time, force bool) Result {
	return SyncWith(home, p, debounce, now, force, Options{Pull: PullFromEnv()})
}

// SyncWith commits, optionally pulls, then pushes. A push error leaves the
// commit local so the next run retries. The state file is written only on a
// clean run. An unfinished merge skips the debounce so a resolve always runs.
func SyncWith(home string, p registry.Project, debounce time.Duration, now time.Time, force bool, opt Options) Result {
	r := Result{Name: p.Name}
	wt, ok := notesDir(p)
	if !ok {
		r.Skipped = "not linked"
		return r
	}
	merging := Merging(wt)
	if opt.Resolve && !merging {
		r.Skipped = "no conflicts to resolve"
		return r
	}
	if last, ok := LastSync(home, p.Name); ok && !force && !merging && now.Sub(last) < debounce {
		r.Skipped = "debounced"
		return r
	}
	unlock, err := acquire(home, p.Name)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	defer unlock()
	if opt.Pull || merging {
		pullLocked(wt, p.Branch, &r, now)
		if r.Error != "" || len(r.Conflicts) > 0 {
			return r
		}
	} else if err := commitLocal(wt, now, &r); err != nil {
		r.Error = err.Error()
		return r
	}
	if Ahead(wt) > 0 {
		if _, err := git.Run(wt, "push", "-q", "-u", "origin", p.Branch); err != nil {
			r.Error = err.Error()
			return r
		}
		r.Pushed = true
	}
	_ = os.MkdirAll(filepath.Dir(statePath(home, p.Name)), 0o755)
	_ = os.WriteFile(statePath(home, p.Name), []byte(strconv.FormatInt(now.Unix(), 10)), 0o644)
	return r
}
