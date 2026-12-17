package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/glincker/git-incognito/internal/fsx"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/attest"
	"github.com/glincker/git-incognito/internal/envvar"
	"github.com/glincker/git-incognito/internal/git"
	"github.com/glincker/git-incognito/internal/guard"
	"github.com/glincker/git-incognito/internal/project"
)

func init() { commands["attest"] = cmdAttest }

// Environment variables of the attest command and their defaults.
const (
	EnvAttestKey            = "GITINCOGNITO_ATTEST_KEY"
	EnvAttestAllowedSigners = "GITINCOGNITO_ATTEST_ALLOWED_SIGNERS"
	EnvAttestMaxAgeDays     = "GITINCOGNITO_ATTEST_MAX_AGE_DAYS"
	EnvAttestMinIndexVer    = "GITINCOGNITO_ATTEST_MIN_INDEX_VERSION"
	EnvAttestNoteDepth      = "GITINCOGNITO_ATTEST_NOTE_SEARCH_DEPTH"

	defAttestMaxAgeDays  = 0
	defAttestMinIndexVer = 1
	defAttestNoteDepth   = 50

	attestResultSchema = 1
)

const attestUsage = "usage: git incognito attest <create|verify|publish> ..."

func cmdAttest(c *Ctx, args []string) error {
	if len(args) == 0 {
		return errors.New(attestUsage)
	}
	switch args[0] {
	case "create":
		return attestCreate(c, args[1:])
	case "verify":
		return attestVerify(c, args[1:])
	case "publish":
		return attestPublish(c, args[1:])
	}
	return fmt.Errorf("unknown attest command %q. %s", args[0], attestUsage)
}

func attestEnvInt(name string, def int) int {
	if v := envvar.Get(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return def
}

// defaultRange is what has not been pushed yet: the upstream when there is
// one, otherwise every commit no remote-tracking ref has.
func defaultRange(root string) string {
	if up, err := gitq(root, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}"); err == nil && up != "" {
		return up + "..HEAD"
	}
	return "..HEAD"
}

func splitRange(rng string) (base, head string, err error) {
	base, head, ok := strings.Cut(rng, "..")
	if !ok || head == "" || strings.HasPrefix(base, "-") || strings.HasPrefix(head, "-") {
		return "", "", errors.New("--range wants <base>..<head>")
	}
	return base, head, nil
}

// rangeList lists commits oldest first, the way scanRange walks them, plus the
// boundary commits just outside the range.
func rangeList(root, rng string) (commits, boundary []string, err error) {
	base, head, err := splitRange(rng)
	if err != nil {
		return nil, nil, err
	}
	args := []string{"rev-list", "--boundary", head}
	if base == "" || base == zeroSHA {
		args = append(args, "--not", "--remotes", "--")
	} else {
		args = []string{"rev-list", "--boundary", base + ".." + head, "--"}
	}
	out, err := gitq(root, args...)
	if err != nil {
		return nil, nil, err
	}
	for _, l := range strings.Fields(out) {
		if id, ok := strings.CutPrefix(l, "-"); ok {
			boundary = append(boundary, id)
		} else {
			commits = append(commits, l)
		}
	}
	slices.Reverse(commits)
	slices.Sort(boundary)
	return commits, boundary, nil
}

// listSince rebuilds the range from a receipt's boundary at the current head.
func listSince(root, head string, boundary []string) ([]string, error) {
	args := []string{"rev-list", "--reverse", head}
	if len(boundary) > 0 {
		args = append(args, "--not")
		args = append(args, boundary...)
	}
	out, err := gitq(root, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	return strings.Fields(out), nil
}

func resolveCommit(root, rev string) (string, error) {
	return gitq(root, "rev-parse", "--verify", "--end-of-options", rev+"^{commit}")
}

func projectKey(c *Ctx, info project.Info) string {
	if _, p, err := linkedProject(c, info); err == nil && p != nil {
		return p.Name
	}
	return info.Name
}

// scanCounts reports how many changed files and fingerprint chunks the guard
// looked at in these commits. Chunks stay 0 without an index.
func scanCounts(root string, ix *guard.Index, commits []string) (files, chunks int, err error) {
	for _, sha := range commits {
		names, err := gitq(root, "show", "-m", "--first-parent", "--format=", "--name-only", "-z", "--no-renames", "--diff-filter=ACMRT", sha, "--")
		if err != nil {
			return 0, 0, err
		}
		files += len(splitZ(names))
		if ix == nil {
			continue
		}
		files, err := guard.DiffFiles(context.Background(), root, "show", "-m", "--first-parent", "--format=", "-U0", "--no-color", "--no-ext-diff", "--no-renames", "--diff-filter=ACMRT", sha, "--")
		if err != nil {
			return 0, 0, err
		}
		for _, f := range files {
			chunks += len(ix.Tags([]byte(f.Added)))
		}
	}
	return files, chunks, nil
}

func paramsDigest(ix *guard.Index) string {
	b, _ := json.Marshal(struct {
		Params guard.Params
		Th     guard.Thresholds
	}{ix.Params, guard.ThresholdsFromEnv()})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func expandHome(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, rest)
		}
	}
	return p
}

// signingKey picks --key, then the env var, then the git signing key when git
// is set to sign with SSH. A literal public key becomes a temp file for the agent.
func signingKey(root, flagKey string) (path string, cleanup func(), err error) {
	cleanup = func() {}
	k := flagKey
	if k == "" {
		k = envvar.Get(EnvAttestKey)
	}
	if k == "" {
		if f, _ := git.Run(root, "config", "gpg.format"); f == "ssh" {
			k, _ = git.Run(root, "config", "user.signingkey")
		}
	}
	if k == "" {
		return "", cleanup, errors.New("no signing key: pass --key <ssh key path>, set " + EnvAttestKey + ", or set gpg.format=ssh and user.signingkey in git config")
	}
	if rest, ok := strings.CutPrefix(k, "key::"); ok {
		k = rest
	}
	if strings.HasPrefix(k, "ssh-") || strings.HasPrefix(k, "ecdsa-") || strings.HasPrefix(k, "sk-") {
		f, err := os.CreateTemp("", "gi-attest-key-*.pub")
		if err != nil {
			return "", cleanup, err
		}
		_, werr := f.WriteString(k + "\n")
		f.Close()
		cleanup = func() { os.Remove(f.Name()) }
		if werr != nil {
			cleanup()
			return "", func() {}, werr
		}
		return f.Name(), cleanup, nil
	}
	k = expandHome(k)
	if _, err := os.Stat(k); err != nil {
		return "", cleanup, fmt.Errorf("signing key %s: %w", k, err)
	}
	return k, cleanup, nil
}

func attestCreate(c *Ctx, args []string) error {
	fs := c.flags("attest create")
	rng := fs.String("range", "", "commits to cover, <base>..<head> (default: not pushed yet)")
	key := fs.String("key", "", "SSH key to sign with (default: git signing key)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("attest create must run inside a git repository")
	}
	if *rng == "" {
		*rng = defaultRange(info.Root)
	}
	if _, _, err := splitRange(*rng); err != nil {
		return err
	}
	rep, err := buildGuardReportOpt(c, info, *rng, false)
	if err != nil {
		return err
	}
	if !rep.OK {
		fmt.Fprintln(c.Err, "attest: guard found a leak, no receipt created")
		return emitReport(c, rep)
	}
	if rep.Index == "none" {
		return errors.New("no fingerprint index for this project (link it first), a receipt without one would say too little")
	}
	commits, boundary, err := rangeList(info.Root, *rng)
	if err != nil {
		return err
	}
	if len(commits) == 0 {
		return fmt.Errorf("no commits in range %s, nothing to attest", *rng)
	}
	_, headRev, _ := splitRange(*rng)
	head, err := resolveCommit(info.Root, headRev)
	if err != nil {
		return err
	}
	tree, err := gitq(info.Root, "rev-parse", "--verify", head+"^{tree}")
	if err != nil {
		return err
	}
	name := projectKey(c, info)
	ix, _ := guard.LoadIndex(guard.IndexPath(c.Home, name))
	if ix == nil {
		return errors.New("fingerprint index is not readable, run: git incognito guard index")
	}
	files, chunks, err := scanCounts(info.Root, ix, commits)
	if err != nil {
		return err
	}
	pl := attest.Payload{
		Schema: attest.SchemaVersion, Result: "clean", Range: *rng, Head: head, Tree: tree,
		Boundary: boundary, Commits: commits, Tool: currentVersion().Version,
		IndexVersion: ix.Version, IndexState: rep.Index, ParamsDigest: paramsDigest(ix),
		Files: files, Chunks: chunks, Created: time.Now().UTC().Format(time.RFC3339),
	}
	if lp, err := loadPolicy(c); err == nil && len(lp.Layers) > 0 {
		pl.PolicyDigest = lp.Eff.Digest()
	}
	keyPath, cleanup, err := signingKey(info.Root, *key)
	if err != nil {
		return err
	}
	defer cleanup()
	env, err := attest.Sign(keyPath, pl)
	if err != nil {
		return err
	}
	if err := attest.WriteNote(info.Root, head, env); err != nil {
		return err
	}
	file, err := saveReceipt(c, name, head, env)
	if err != nil {
		return err
	}
	c.Emit(map[string]any{"schema": attestResultSchema, "ok": true, "head": head, "commits": len(commits), "files": files, "chunks": chunks, "notes_ref": attest.NotesRef, "file": file},
		fmt.Sprintf("attest: receipt created for %d commit(s) up to %s\nnote: %s on that commit (local only, run: git incognito attest publish --remote <name>)\nfile: %s", len(commits), head[:12], attest.NotesRef, file))
	return nil
}

func saveReceipt(c *Ctx, name, head string, env attest.Envelope) (string, error) {
	b, err := env.Marshal()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(c.Home, "attest", filepath.Base(name))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(dir, head[:12]+".json")
	return p, fsx.WriteFileAtomic(p, append(b, '\n'), 0o600)
}

type attestResult struct {
	Schema      int    `json:"schema"`
	Status      string `json:"status"`
	OK          bool   `json:"ok"`
	Reason      string `json:"reason"`
	Head        string `json:"head,omitempty"`
	Signer      string `json:"signer,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Commits     int    `json:"commits,omitempty"`
	Added       int    `json:"added,omitempty"`
}

func attestDone(c *Ctx, r attestResult) error {
	r.Schema, r.OK = attestResultSchema, r.Status == "ok"
	line := "attest: " + r.Status + ", " + r.Reason
	if r.Signer != "" {
		line += " (signer " + r.Signer + ")"
	}
	c.Emit(r, line)
	if !r.OK {
		return quietExit{ExitUnsafe}
	}
	return nil
}

func allowedSignersFile(root, flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if v := envvar.Get(EnvAttestAllowedSigners); v != "" {
		return v
	}
	v, _ := git.Run(root, "config", "gpg.ssh.allowedSignersFile")
	return expandHome(v)
}

func attestVerify(c *Ctx, args []string) error {
	fs := c.flags("attest verify")
	rng := fs.String("range", "", "range to compare with the receipt (default: the receipt's own)")
	allowed := fs.String("allowed-signers", "", "allowed signers file (ssh-keygen format)")
	fromNotes := fs.Bool("from-notes", false, "read the receipt from the git note (default)")
	file := fs.String("receipt", "", "read the receipt from a file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *fromNotes && *file != "" {
		return errors.New("use either --from-notes or --receipt, not both")
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("attest verify must run inside a git repository")
	}
	signers := allowedSignersFile(info.Root, *allowed)
	if signers == "" {
		return errors.New("no allowed signers file: pass --allowed-signers, set " + EnvAttestAllowedSigners + ", or set gpg.ssh.allowedSignersFile")
	}
	if _, err := os.Stat(signers); err != nil {
		return fmt.Errorf("allowed signers: %w", err)
	}
	headRev := "HEAD"
	if *rng != "" {
		_, h, err := splitRange(*rng)
		if err != nil {
			return err
		}
		headRev = h
	}
	headNow, err := resolveCommit(info.Root, headRev)
	if err != nil {
		return err
	}
	var env attest.Envelope
	if *file != "" {
		b, err := os.ReadFile(*file)
		if err != nil {
			return err
		}
		if env, err = attest.ParseEnvelope(b); err != nil {
			return attestDone(c, attestResult{Status: "invalid", Reason: err.Error()})
		}
	} else {
		var found bool
		depth := strconv.Itoa(max(1, attestEnvInt(EnvAttestNoteDepth, defAttestNoteDepth)))
		revs, err := gitq(info.Root, "rev-list", "-n", depth, headNow, "--")
		if err != nil {
			return err
		}
		for _, sha := range strings.Fields(revs) {
			e, ok, err := attest.ReadNote(info.Root, sha)
			if err != nil {
				return attestDone(c, attestResult{Status: "invalid", Reason: "note on " + sha[:12] + " is unreadable: " + err.Error()})
			}
			if ok {
				env, found = e, true
				break
			}
		}
		if !found {
			return attestDone(c, attestResult{Status: "unsigned", Reason: "no receipt found in " + attest.NotesRef + " near " + headNow[:12], Head: headNow})
		}
	}
	pl, err := env.Decode()
	if err != nil {
		return attestDone(c, attestResult{Status: "invalid", Reason: err.Error()})
	}
	signer, err := attest.Verify(env, signers)
	switch {
	case errors.Is(err, attest.ErrUnsigned):
		return attestDone(c, attestResult{Status: "unsigned", Reason: err.Error(), Head: pl.Head})
	case errors.Is(err, attest.ErrBadSignature):
		return attestDone(c, attestResult{Status: "invalid", Reason: err.Error(), Head: pl.Head})
	case err != nil:
		return err
	}
	res := attestResult{Head: pl.Head, Signer: signer.Principal, Fingerprint: signer.Fingerprint, Commits: len(pl.Commits)}
	if pl.Result != "clean" {
		res.Status, res.Reason = "invalid", "receipt does not say the guard result was clean"
		return attestDone(c, res)
	}
	if minVer := attestEnvInt(EnvAttestMinIndexVer, defAttestMinIndexVer); pl.IndexVersion < minVer {
		res.Status, res.Reason = "invalid", fmt.Sprintf("receipt used index version %d, policy wants at least %d", pl.IndexVersion, minVer)
		return attestDone(c, res)
	}
	now, err := currentCommits(info.Root, *rng, headNow, pl)
	if err != nil {
		return err
	}
	switch {
	case slices.Equal(now, pl.Commits):
		res.Status, res.Reason = "ok", fmt.Sprintf("guard ran clean over %d commit(s) ending at %s", len(now), pl.Head[:12])
	case len(now) > len(pl.Commits) && slices.Equal(now[:len(pl.Commits)], pl.Commits):
		res.Status, res.Added = "stale", len(now)-len(pl.Commits)
		res.Reason = fmt.Sprintf("%d commit(s) added since the receipt, run: git incognito attest create", res.Added)
	default:
		res.Status, res.Reason = "invalid", "commit list differs from the receipt (history rewritten or another range)"
	}
	if days := attestEnvInt(EnvAttestMaxAgeDays, defAttestMaxAgeDays); res.Status == "ok" && days > 0 {
		if t, err := time.Parse(time.RFC3339, pl.Created); err != nil || time.Since(t) > time.Duration(days)*24*time.Hour {
			res.Status, res.Reason = "stale", fmt.Sprintf("receipt is older than %d day(s)", days)
		}
	}
	return attestDone(c, res)
}

// currentCommits lists the commits the receipt should cover right now: the
// explicit range when given, else the receipt's boundary at the current head.
func currentCommits(root, rng, headNow string, pl attest.Payload) ([]string, error) {
	if rng != "" {
		cs, _, err := rangeList(root, rng)
		return cs, err
	}
	return listSince(root, headNow, pl.Boundary)
}

func normRemote(u string) string {
	return strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(u), "/"), ".git")
}

// notesStoreRemotes lists the remotes of the private notes repo, if linked.
func notesStoreRemotes(c *Ctx, info project.Info) []string {
	_, p, err := linkedProject(c, info)
	if err != nil || p == nil || !notesLinked(*p) {
		return nil
	}
	var out []string
	names, _ := git.Run(notesDirOf(*p), "remote")
	for _, n := range strings.Fields(names) {
		if u, err := git.Run(notesDirOf(*p), "remote", "get-url", n); err == nil {
			out = append(out, normRemote(u))
		}
	}
	return out
}

func attestPublish(c *Ctx, args []string) error {
	fs := c.flags("attest publish")
	remote := fs.String("remote", "", "project remote to push the receipts ref to (required)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *remote == "" {
		return errors.New("attest publish needs --remote <name>, receipts stay local until you name one")
	}
	info := project.Detect(c.Cwd)
	if !info.IsGit {
		return errors.New("attest publish must run inside a git repository")
	}
	target := *remote
	if u, err := git.Run(info.Root, "remote", "get-url", *remote); err == nil {
		target = u
	}
	if slices.Contains(notesStoreRemotes(c, info), normRemote(target)) {
		return Unsafe("%s is the private notes remote, refusing to push receipts there", *remote)
	}
	if err := attest.Publish(info.Root, *remote); err != nil {
		return err
	}
	c.Emit(map[string]any{"schema": attestResultSchema, "ok": true, "remote": *remote, "ref": attest.NotesRef},
		fmt.Sprintf("attest: pushed %s to %s (no other ref)", attest.NotesRef, *remote))
	return nil
}
