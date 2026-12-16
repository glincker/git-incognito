package syncer

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/registry"
)

// PullFromEnv reports whether sync pulls before it pushes. On by default,
// GITINCOGNITO_SYNC_PULL=0 (or false, off, no) turns it off.
func PullFromEnv() bool {
	switch strings.ToLower(envvar.Get("GITINCOGNITO_SYNC_PULL")) {
	case "0", "false", "off", "no":
		return false
	}
	return true
}

func envInt(name string, def int) int {
	if v := envvar.Get(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// MergeMaxBytes is the largest file the block merge reads. Default 1 MiB.
func MergeMaxBytes() int { return envInt("GITINCOGNITO_SYNC_MERGE_MAX_BYTES", 1<<20) }

// MergeMaxBlocks caps the blocks per file so the diff table stays small.
func MergeMaxBlocks() int { return envInt("GITINCOGNITO_SYNC_MERGE_MAX_BLOCKS", 2000) }

func notesDir(p registry.Project) (string, bool) {
	wt := filepath.Join(p.Path, ".incognito")
	_, err := os.Stat(filepath.Join(wt, ".git"))
	return wt, err == nil
}

func remoteRef(branch string) string { return "refs/remotes/origin/" + branch }

// Behind counts remote commits not yet merged locally.
func Behind(wt, branch string) int {
	if !git.HasRef(wt, remoteRef(branch)) {
		return 0
	}
	out, err := git.Run(wt, "rev-list", "--count", "HEAD.."+remoteRef(branch))
	if err != nil {
		out, err = git.Run(wt, "rev-list", "--count", remoteRef(branch))
		if err != nil {
			return 0
		}
	}
	n, _ := strconv.Atoi(out)
	return n
}

// Merging reports an unfinished merge in the notes checkout.
func Merging(wt string) bool {
	_, err := git.Run(wt, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	return err == nil
}

type unmergedEntry struct{ mode, sha string }

func unmerged(wt string) (map[string]map[int]unmergedEntry, []string, error) {
	out, err := gitRaw(wt, "ls-files", "-u", "-z")
	if err != nil {
		return nil, nil, err
	}
	m := map[string]map[int]unmergedEntry{}
	var order []string
	for _, rec := range bytes.Split(out, []byte{0}) {
		meta, path, ok := strings.Cut(string(rec), "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 3 {
			continue
		}
		stage, _ := strconv.Atoi(f[2])
		if m[path] == nil {
			m[path] = map[int]unmergedEntry{}
			order = append(order, path)
		}
		m[path][stage] = unmergedEntry{f[0], f[1]}
	}
	return m, order, nil
}

// Conflicts lists unmerged paths that still hold conflict markers.
func Conflicts(wt string) []string {
	if !Merging(wt) {
		return nil
	}
	_, order, err := unmerged(wt)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range order {
		if b, err := os.ReadFile(filepath.Join(wt, p)); err == nil && hasMarkers(string(b)) {
			out = append(out, p)
		}
	}
	return out
}

func gitRaw(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// commitLocal commits any uncommitted notes so a merge can never touch them.
func commitLocal(wt string, now time.Time, r *Result) error {
	st, err := git.Run(wt, "status", "--porcelain")
	if err != nil {
		return err
	}
	if st == "" {
		return nil
	}
	if _, err := git.Run(wt, "add", "-A"); err != nil {
		return err
	}
	if err := git.Commit(wt, "notes: sync "+now.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	r.Committed = true
	return nil
}

// Pull brings remote note changes in. Local edits are committed first, then
// the branch fast-forwards or merges. It never pushes.
func Pull(home string, p registry.Project, dry bool) Result {
	r := Result{Name: p.Name}
	wt, ok := notesDir(p)
	if !ok {
		r.Skipped = "not linked"
		return r
	}
	if dry {
		dryPull(wt, p.Branch, &r)
		return r
	}
	unlock, err := acquire(home, p.Name)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	defer unlock()
	pullLocked(wt, p.Branch, &r, time.Now())
	return r
}

func pullLocked(wt, branch string, r *Result, now time.Time) {
	if err := recoverMerge(wt, r); err != nil {
		r.Error = err.Error()
		return
	}
	if Merging(wt) {
		finishMerge(wt, r)
		if r.Pulled == "merged" {
			clearJournal(wt)
		}
		return
	}
	if err := commitLocal(wt, now, r); err != nil {
		r.Error = err.Error()
		return
	}
	if _, err := git.Run(wt, "fetch", "-q", "origin"); err != nil {
		r.Error = err.Error()
		return
	}
	if !git.HasRef(wt, remoteRef(branch)) {
		r.Pulled = "no-remote"
		return
	}
	r.Behind = Behind(wt, branch)
	ahead := aheadOf(wt, branch)
	switch {
	case r.Behind == 0:
		r.Pulled = "up-to-date"
	case ahead == 0:
		if _, err := git.Run(wt, "merge", "-q", "--ff-only", remoteRef(branch)); err != nil {
			r.Error = err.Error()
			return
		}
		r.Pulled = "fast-forward"
	default:
		mergeDiverged(wt, branch, r)
	}
}

func aheadOf(wt, branch string) int {
	out, err := git.Run(wt, "rev-list", "--count", remoteRef(branch)+"..HEAD")
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(out)
	return n
}

func dryPull(wt, branch string, r *Result) {
	r.DryRun = true
	if _, err := git.Run(wt, "fetch", "-q", "origin"); err != nil {
		r.Error = err.Error()
		return
	}
	if Merging(wt) {
		r.Pulled = "merge-in-progress"
		r.Conflicts = Conflicts(wt)
		return
	}
	if !git.HasRef(wt, remoteRef(branch)) {
		r.Pulled = "no-remote"
		return
	}
	r.Behind = Behind(wt, branch)
	r.Ahead = aheadOf(wt, branch)
	switch {
	case r.Behind == 0:
		r.Pulled = "up-to-date"
	case r.Ahead == 0:
		r.Pulled = "would-fast-forward"
	default:
		r.Pulled = "would-merge"
		base, err := git.Run(wt, "merge-base", "HEAD", remoteRef(branch))
		if err != nil {
			return
		}
		ours := changedSet(wt, base, "HEAD")
		for _, f := range changedList(wt, base, remoteRef(branch)) {
			if ours[f] {
				r.Overlap = append(r.Overlap, f)
			}
		}
	}
}

func changedList(wt, from, to string) []string {
	out, err := git.Run(wt, "diff", "--name-only", "--no-renames", from, to)
	if err != nil || out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func changedSet(wt, from, to string) map[string]bool {
	m := map[string]bool{}
	for _, f := range changedList(wt, from, to) {
		m[f] = true
	}
	return m
}

// mergeDiverged runs git's tree merge with content merging switched off, so
// every file changed on both sides arrives here for the block merge.
func mergeDiverged(wt, branch string, r *Result) {
	dir, err := os.MkdirTemp("", "gi-attr-")
	if err != nil {
		r.Error = err.Error()
		return
	}
	defer os.RemoveAll(dir)
	attrs := filepath.Join(dir, "attributes")
	if err := os.WriteFile(attrs, []byte("* -merge\n"), 0o644); err != nil {
		r.Error = err.Error()
		return
	}
	if err := writeJournal(wt, newJournal(wt, branch)); err != nil {
		r.Error = err.Error()
		return
	}
	failpoint("after-journal")
	// Older git versions want a committer identity even for --no-commit.
	mergeArgs := append(git.Identity(wt), "-c", "core.attributesFile="+attrs, "merge", "-q", "--no-commit", "--no-ff",
		"--allow-unrelated-histories", remoteRef(branch))
	_, mergeErr := git.Run(wt, mergeArgs...)
	failpoint("after-merge-start")
	if !Merging(wt) {
		clearJournal(wt)
		if mergeErr != nil {
			r.Error = mergeErr.Error()
		} else {
			r.Pulled = "up-to-date"
		}
		return
	}
	if err := resolveUnmerged(wt, r); err != nil {
		_, _ = git.Run(wt, "merge", "--abort")
		clearJournal(wt)
		r.Error = err.Error()
		r.Conflicts, r.Copies, r.Kept = nil, nil, nil
		return
	}
	failpoint("after-resolve")
	finishMerge(wt, r)
	switch r.Pulled {
	case "merged":
		clearJournal(wt)
	case "conflict":
		j := newJournal(wt, branch)
		j.Phase = phaseConflict
		_ = writeJournal(wt, j)
	}
}

func isBinary(b []byte) bool {
	if bytes.IndexByte(b, 0) >= 0 {
		return true
	}
	return !utf8.Valid(b)
}

func blob(wt, sha string) ([]byte, error) { return gitRaw(wt, "cat-file", "blob", sha) }

func writeFile(wt, path string, data []byte, mode string) error {
	full := filepath.Join(wt, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if mode == "100755" {
		perm = 0o755
	}
	return os.WriteFile(full, data, perm)
}

func addPath(wt, path string) error {
	_, err := git.Run(wt, "add", "-A", "--", path)
	return err
}

func copyName(path, sha string) string {
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + ".remote-" + sha[:8] + ext
}

func resolveUnmerged(wt string, r *Result) error {
	entries, order, err := unmerged(wt)
	if err != nil {
		return err
	}
	for _, path := range order {
		st := entries[path]
		base, ours, theirs := st[1], st[2], st[3]
		switch {
		case ours.sha == "" && theirs.sha != "":
			b, err := blob(wt, theirs.sha)
			if err != nil {
				return err
			}
			if err := writeFile(wt, path, b, theirs.mode); err != nil {
				return err
			}
			r.Kept = append(r.Kept, path)
		case theirs.sha == "" && ours.sha != "":
			b, err := blob(wt, ours.sha)
			if err != nil {
				return err
			}
			if err := writeFile(wt, path, b, ours.mode); err != nil {
				return err
			}
			r.Kept = append(r.Kept, path)
		default:
			if err := mergeOne(wt, path, base, ours, theirs, r); err != nil {
				return err
			}
			continue
		}
		if err := addPath(wt, path); err != nil {
			return err
		}
	}
	sort.Strings(r.Conflicts)
	return nil
}

func mergeOne(wt, path string, base, ours, theirs unmergedEntry, r *Result) error {
	ob, err := blob(wt, ours.sha)
	if err != nil {
		return err
	}
	tb, err := blob(wt, theirs.sha)
	if err != nil {
		return err
	}
	var bb []byte
	if base.sha != "" {
		if bb, err = blob(wt, base.sha); err != nil {
			return err
		}
	}
	textual := ours.mode != "120000" && theirs.mode != "120000" &&
		!isBinary(ob) && !isBinary(tb) && !isBinary(bb) &&
		len(ob) <= MergeMaxBytes() && len(tb) <= MergeMaxBytes() && len(bb) <= MergeMaxBytes() &&
		len(tokenize(string(ob))) <= MergeMaxBlocks() && len(tokenize(string(tb))) <= MergeMaxBlocks() &&
		len(tokenize(string(bb))) <= MergeMaxBlocks()
	if !textual {
		cp := copyName(path, theirs.sha)
		if err := writeFile(wt, path, ob, ours.mode); err != nil {
			return err
		}
		if err := writeFile(wt, cp, tb, theirs.mode); err != nil {
			return err
		}
		r.Copies = append(r.Copies, cp)
		if err := addPath(wt, path); err != nil {
			return err
		}
		return addPath(wt, cp)
	}
	merged, n := mergeBlocks(string(bb), string(ob), string(tb))
	if err := writeFile(wt, path, []byte(merged), ours.mode); err != nil {
		return err
	}
	if n > 0 {
		r.Conflicts = append(r.Conflicts, path)
		return nil
	}
	return addPath(wt, path)
}

// finishMerge stages every file whose markers are gone and commits the merge
// once nothing is left to fix.
func finishMerge(wt string, r *Result) {
	_, order, err := unmerged(wt)
	if err != nil {
		r.Error = err.Error()
		return
	}
	var left []string
	for _, p := range order {
		if b, err := os.ReadFile(filepath.Join(wt, p)); err == nil && hasMarkers(string(b)) {
			left = append(left, p)
			continue
		}
		if err := addPath(wt, p); err != nil {
			r.Error = err.Error()
			return
		}
	}
	if len(left) > 0 {
		r.Conflicts = left
		r.Pulled = "conflict"
		return
	}
	r.Conflicts = nil
	if err := git.Commit(wt, "notes: merge remote changes"); err != nil {
		r.Error = err.Error()
		return
	}
	r.Pulled = "merged"
}

// Line is the one-line human summary of a result.
func (r Result) Line() string {
	s := r.Name + ":"
	if r.Skipped != "" && r.Pulled == "" {
		return s + " " + r.Skipped
	}
	if r.DryRun {
		s += " " + r.Pulled + fmt.Sprintf(" ahead=%d behind=%d", r.Ahead, r.Behind)
		if len(r.Overlap) > 0 {
			s += " both-changed: " + strings.Join(r.Overlap, ", ")
		}
		return s
	}
	s += fmt.Sprintf(" committed=%v pushed=%v", r.Committed, r.Pushed)
	if r.Pulled != "" {
		s += " pulled=" + r.Pulled
	}
	if r.Recovered != "" {
		s += " recovered=" + r.Recovered
	}
	if len(r.Conflicts) > 0 {
		s += fmt.Sprintf(" conflicts: %d (%s)", len(r.Conflicts), strings.Join(r.Conflicts, ", "))
	}
	if len(r.Copies) > 0 {
		s += " copies: " + strings.Join(r.Copies, ", ")
	}
	if len(r.Kept) > 0 {
		s += " kept-edit-over-delete: " + strings.Join(r.Kept, ", ")
	}
	if r.Skipped != "" {
		s += " " + r.Skipped
	}
	if r.Error != "" {
		s += " " + r.Error
	}
	return s
}
