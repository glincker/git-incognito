package policy

import (
	"fmt"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"
	"time"
)

// LintContext carries facts the policy cannot know by itself.
type LintContext struct {
	// SharesProjectRemote reports whether a notes remote equals a remote of
	// the project, which would publish the private tree.
	SharesProjectRemote func(remote string) bool
	// KnownAdapters, when set, validates adapters.enable.
	KnownAdapters []string
}

// Lint checks the effective policy and each layer for risky or invalid
// settings. File and line come from the layer that set the value.
func Lint(e *Effective, layers []*Layer, lc LintContext) []Issue {
	var out []Issue
	add := func(sev Severity, key, format string, a ...any) {
		is := Issue{Severity: sev, Key: key, Msg: fmt.Sprintf(format, a...)}
		if en := e.Entries[key]; en != nil {
			o := en.Origins[len(en.Origins)-1]
			is.File, is.Line = o.File, o.Line
		}
		out = append(out, is)
	}
	mode := e.Str("store.mode")
	remote := e.Str("store.remote")
	if mode == "dedicated" && remote == "" {
		add(Error, "store.mode", "dedicated mode needs store.remote")
	}
	if remote != "" {
		if strings.HasPrefix(remote, "-") {
			add(Error, "store.remote", "remote must not start with a dash")
		}
		if u, err := url.Parse(remote); err == nil && u.Scheme != "" {
			if _, hasPw := u.User.Password(); hasPw {
				add(Error, "store.remote", "remote embeds a password, use a credential helper or an ssh key")
			}
			if u.Scheme == "http" {
				add(Warning, "store.remote", "remote uses plain http")
			}
		}
		if lc.SharesProjectRemote != nil && lc.SharesProjectRemote(remote) {
			add(Error, "store.remote", "notes remote equals a project remote, the private tree would be published")
		}
	}
	for _, key := range []string{"private.adopt", "private.globs", "guard.block"} {
		for _, p := range e.List(key) {
			lintPath(add, key, p)
		}
	}
	for _, g := range e.List("private.globs") {
		if g == "*" || g == "**" || g == "**/*" {
			add(Warning, "private.globs", "%q matches the whole project, the guard would block every path", g)
		}
	}
	for _, w := range e.List("guard.words") {
		if len(strings.TrimSpace(w)) < 3 {
			add(Warning, "guard.words", "word %q is shorter than 3 characters and will match almost anything", w)
		}
	}
	lintThresholds(e, add)
	if s := e.Str("sync.cadence"); s != "off" {
		if d, err := time.ParseDuration(s); err != nil || d < time.Minute {
			add(Error, "sync.cadence", "cadence %q must be \"off\" or a duration of at least 1m such as \"10m\"", s)
		}
	}
	if len(lc.KnownAdapters) > 0 {
		for _, id := range e.Tools() {
			if !slices.Contains(lc.KnownAdapters, id) {
				add(Error, "adapters.enable", "unknown adapter %q", id)
			}
		}
		for key := range e.Entries {
			if rest, ok := strings.CutPrefix(key, "adapters."); ok && key != "adapters.enable" {
				tool, _, _ := strings.Cut(rest, ".")
				if !slices.Contains(lc.KnownAdapters, tool) {
					add(Error, key, "options for unknown adapter %q", tool)
				}
			}
		}
	}
	for _, l := range layers {
		if l != nil && l.Name == "user" && l.Values["private.adopt"].Kind == KList && len(l.Values["private.adopt"].List) > 0 {
			add(Warning, "private.adopt", "adopt folders in the user base apply to every project, prefer the project file")
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].File != out[b].File {
			return out[a].File < out[b].File
		}
		if out[a].Line != out[b].Line {
			return out[a].Line < out[b].Line
		}
		return out[a].Key < out[b].Key
	})
	return out
}

func lintPath(add func(Severity, string, string, ...any), key, p string) {
	switch {
	case p == "":
		add(Error, key, "empty path")
	case path.IsAbs(p) || strings.HasPrefix(p, "~"):
		add(Error, key, "%q must be relative to the project", p)
	case slices.Contains(strings.Split(p, "/"), ".."):
		add(Error, key, "%q must stay inside the project", p)
	case key == "private.adopt" && (path.Clean(p) == "." || path.Clean(p) == ".incognito" || strings.HasPrefix(path.Clean(p), ".incognito/") || strings.HasPrefix(path.Clean(p), ".git")):
		add(Error, key, "%q cannot be adopted", p)
	}
}

func lintThresholds(e *Effective, add func(Severity, string, string, ...any)) {
	if v := e.Int("guard.min_matches"); v < 1 {
		add(Error, "guard.min_matches", "must be at least 1")
	} else if v == 1 {
		add(Warning, "guard.min_matches", "a single matching chunk blocks a push, expect false positives")
	}
	if v := e.Int("guard.min_percent"); v < 1 || v > 100 {
		add(Error, "guard.min_percent", "must be between 1 and 100")
	} else if v < 20 {
		add(Warning, "guard.min_percent", "%d is very low and will block ordinary text", v)
	}
	lo, avg, hi := e.Int("guard.chunk_min"), e.Int("guard.chunk_avg"), e.Int("guard.chunk_max")
	if lo < 1 || lo > avg || avg > hi {
		add(Error, "guard.chunk_avg", "chunk sizes must satisfy 1 <= chunk_min <= chunk_avg <= chunk_max (got %d, %d, %d)", lo, avg, hi)
	}
	for _, k := range []string{"guard.skip_below", "guard.max_file_kb"} {
		if e.Int(k) < 1 {
			add(Error, k, "must be at least 1")
		}
	}
	for key, en := range e.Entries {
		if strings.HasPrefix(key, "adapters.") && strings.HasSuffix(key, ".max_bytes") && en.Value.Int < 1 {
			add(Error, key, "must be at least 1")
		}
	}
}
