// Package canary plants unique marker lines in private notes and finds them
// again in text that is about to leave the machine or already public.
//
// A canary proves exposure only when the marker is copied verbatim. It does
// not stop a leak, and a paraphrase carries no marker.
package canary

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// SchemaVersion is the version field of every JSON report.
const SchemaVersion = 1

const (
	markerPrefix = "<!-- build: "
	markerSuffix = " -->"
	tokenBytes   = 12
)

var tokenRe = regexp.MustCompile(`^[0-9a-f]{24}$`)

// Entry is one planted canary. File is relative to the notes folder.
type Entry struct {
	Token   string    `json:"token"`
	File    string    `json:"file"`
	Project string    `json:"project"`
	Planted time.Time `json:"planted"`
}

// Hit reports a known token found in some text. It never carries that text.
type Hit struct {
	Token  string `json:"token"`
	File   string `json:"file"`
	Source string `json:"source"`
}

type registry struct {
	Version  int     `json:"version"`
	Canaries []Entry `json:"canaries"`
}

func registryPath(home string) string { return filepath.Join(home, "canary", "registry.json") }

func load(home string) (registry, error) {
	r := registry{Version: SchemaVersion}
	b, err := os.ReadFile(registryPath(home))
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("canary registry is not valid json: %w", err)
	}
	return r, nil
}

// save writes through a 0600 temp file so the registry is never readable by others.
func save(home string, r registry) error {
	dir := filepath.Dir(registryPath(home))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "registry-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), registryPath(home))
}

// List returns every planted canary.
func List(home string) ([]Entry, error) {
	r, err := load(home)
	if err != nil {
		return nil, err
	}
	if r.Canaries == nil {
		return []Entry{}, nil
	}
	return r.Canaries, nil
}

// Remove drops a token from the registry. The marker line stays in the note.
func Remove(home, token string) error {
	r, err := load(home)
	if err != nil {
		return err
	}
	n := len(r.Canaries)
	r.Canaries = slices.DeleteFunc(r.Canaries, func(e Entry) bool { return e.Token == token })
	if len(r.Canaries) == n {
		return errors.New("no such canary")
	}
	return save(home, r)
}

func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// resolveNote returns the note path inside notesDir, refusing anything that
// resolves outside it (including through symlinks).
func resolveNote(notesDir, file string) (abs, rel string, err error) {
	root, err := filepath.EvalSymlinks(notesDir)
	if err != nil {
		return "", "", fmt.Errorf("notes folder not found: %w", err)
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	real, err := filepath.EvalSymlinks(file)
	if err != nil {
		return "", "", err
	}
	rel, err = filepath.Rel(root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", "", errors.New("refusing a path outside the notes folder")
	}
	if rel == ".git" || strings.HasPrefix(rel, ".git"+string(filepath.Separator)) {
		return "", "", errors.New("refusing a path inside the notes git data")
	}
	fi, err := os.Stat(real)
	if err != nil {
		return "", "", err
	}
	if !fi.Mode().IsRegular() {
		return "", "", errors.New("not a regular file")
	}
	return real, filepath.ToSlash(rel), nil
}

// Plant adds a marker line to the note and records it. A note that already
// carries a registered marker is left as it is and its entry returned.
// isTracked lets the caller refuse files that a project repo tracks.
func Plant(home, project, notesDir, file string, isTracked func(abs string) bool) (Entry, bool, error) {
	abs, rel, err := resolveNote(notesDir, file)
	if err != nil {
		return Entry{}, false, err
	}
	if isTracked != nil && isTracked(abs) {
		return Entry{}, false, errors.New("refusing a file tracked by the project repo")
	}
	reg, err := load(home)
	if err != nil {
		return Entry{}, false, err
	}
	body, err := os.ReadFile(abs)
	if err != nil {
		return Entry{}, false, err
	}
	for _, e := range reg.Canaries {
		if e.Project == project && e.File == rel && strings.Contains(string(body), e.Token) {
			return e, false, nil
		}
	}
	tok, err := newToken()
	if err != nil {
		return Entry{}, false, err
	}
	line := markerPrefix + tok + markerSuffix + "\n"
	if len(body) > 0 && body[len(body)-1] != '\n' {
		line = "\n" + line
	}
	f, err := os.OpenFile(abs, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return Entry{}, false, err
	}
	if _, err := f.WriteString(line); err != nil {
		f.Close()
		return Entry{}, false, err
	}
	if err := f.Close(); err != nil {
		return Entry{}, false, err
	}
	e := Entry{Token: tok, File: rel, Project: project, Planted: time.Now().UTC().Truncate(time.Second)}
	reg.Canaries = append(reg.Canaries, e)
	return e, true, save(home, reg)
}

// Find reports every registered token present in text. It is the entry point
// other code (such as the leak guard) can call; source only labels the hit.
func Find(home, source string, text []byte) ([]Hit, error) {
	r, err := load(home)
	if err != nil {
		return nil, err
	}
	return findIn(r.Canaries, source, text), nil
}

func findIn(entries []Entry, source string, text []byte) []Hit {
	s := string(text)
	var hits []Hit
	for _, e := range entries {
		if tokenRe.MatchString(e.Token) && strings.Contains(s, e.Token) {
			hits = append(hits, Hit{Token: e.Token, File: e.File, Source: source})
		}
	}
	return hits
}
