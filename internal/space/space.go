// Package space keeps encrypted team folders inside the private notes tree.
//
// Layout under the notes checkout (.incognito/):
//
//	spaces/<name>/           clear working folder, never synced
//	sealed/<name>/space.toml recipients (public keys), synced
//	sealed/<name>/<id>.age   one age file per note, synced
package space

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/glincker/git-incognito/internal/faultinject"
	"github.com/glincker/git-incognito/internal/project"
)

const (
	clearRoot  = "spaces"
	sealedRoot = "sealed"
	stateFile  = ".seal-state.json"
)

func hashHex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// Space is one named space in a notes checkout.
type Space struct {
	Notes string
	Name  string
}

func (s Space) ClearDir() string  { return filepath.Join(s.Notes, clearRoot, s.Name) }
func (s Space) SealedDir() string { return filepath.Join(s.Notes, sealedRoot, s.Name) }

// New validates the name.
func New(notes, name string) (Space, error) {
	if err := project.ValidName(name); err != nil {
		return Space{}, fmt.Errorf("invalid space name %q", name)
	}
	return Space{Notes: notes, Name: name}, nil
}

// EnsureExcluded keeps the clear folders out of the notes repo: a local
// exclude entry (cannot be overwritten by a pull) and a committed .gitignore
// line so teammates' checkouts get the same rule.
func EnsureExcluded(notes string) error {
	if err := project.AddExclude(notes, "/"+clearRoot+"/"); err != nil {
		return err
	}
	p := filepath.Join(notes, ".gitignore")
	b, _ := os.ReadFile(p)
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == "/"+clearRoot+"/" {
			return nil
		}
	}
	if len(b) > 0 && !strings.HasSuffix(string(b), "\n") {
		b = append(b, '\n')
	}
	b = append(b, []byte("/"+clearRoot+"/\n")...)
	return os.WriteFile(p, b, 0o644)
}

// LoadClear reads the manifest from the clear folder.
func (s Space) LoadClear() (Manifest, error) {
	return readManifest(filepath.Join(s.ClearDir(), ManifestFile), s.Name)
}

// LoadSealed reads the synced copy of the manifest.
func (s Space) LoadSealed() (Manifest, error) {
	return readManifest(filepath.Join(s.SealedDir(), "space.toml"), s.Name)
}

func readManifest(p, name string) (Manifest, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return Manifest{}, err
	}
	m, err := ParseManifest(b)
	if err != nil {
		return m, err
	}
	if m.Name != name {
		return m, fmt.Errorf("manifest name %q does not match space %q", m.Name, name)
	}
	return m, nil
}

// CreateOptions are the inputs of Create.
type CreateOptions struct {
	Recipients []string
	// Owner is the creator's own public key, always added as a recipient.
	Owner string
}

// Create makes the clear folder and manifest. Nothing is sealed yet.
func Create(s Space, o CreateOptions) (Manifest, error) {
	for _, d := range []string{s.ClearDir(), s.SealedDir()} {
		if _, err := os.Lstat(d); err == nil {
			return Manifest{}, fmt.Errorf("space %s already exists", s.Name)
		}
	}
	var rs []string
	for _, r := range append([]string{o.Owner}, o.Recipients...) {
		if r == "" {
			continue
		}
		n, err := NormalizeRecipient(r)
		if err != nil {
			return Manifest{}, err
		}
		rs = appendUnique(rs, n)
	}
	if len(rs) == 0 {
		return Manifest{}, errors.New("no recipients: pass --recipient or make a key with: git incognito space keygen")
	}
	owner := o.Owner
	if owner == "" {
		owner = rs[0]
	}
	salt, err := newSalt()
	if err != nil {
		return Manifest{}, err
	}
	m := Manifest{Name: s.Name, Owner: owner, Salt: salt, Recipients: rs}
	if err := EnsureExcluded(s.Notes); err != nil {
		return m, err
	}
	if err := os.MkdirAll(s.ClearDir(), 0o700); err != nil {
		return m, err
	}
	return m, writeAtomic(filepath.Join(s.ClearDir(), ManifestFile), m.Marshal(), 0o600)
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// AddRecipient adds a public key. Existing files stay encrypted to the old
// set until the next Seal, which re-encrypts everything.
func AddRecipient(s Space, recipient string) (Manifest, bool, error) {
	m, err := s.requireClear()
	if err != nil {
		return m, false, err
	}
	n, err := NormalizeRecipient(recipient)
	if err != nil {
		return m, false, err
	}
	if m.has(n) {
		return m, false, nil
	}
	m.Recipients = append(m.Recipients, n)
	return m, true, writeAtomic(filepath.Join(s.ClearDir(), ManifestFile), m.Marshal(), 0o600)
}

// RemoveRecipient drops a public key and re-seals so new ciphertext excludes
// it. Ciphertext the removed key already pulled stays readable to it.
func RemoveRecipient(s Space, recipient string) (Manifest, SealResult, error) {
	m, err := s.requireClear()
	if err != nil {
		return m, SealResult{}, err
	}
	n, err := NormalizeRecipient(recipient)
	if err != nil {
		return m, SealResult{}, err
	}
	if !m.has(n) {
		return m, SealResult{}, errors.New("that key is not a recipient of this space")
	}
	if len(m.Recipients) == 1 {
		return m, SealResult{}, errors.New("cannot remove the last recipient")
	}
	if n == m.Owner {
		return m, SealResult{}, errors.New("cannot remove the owner key")
	}
	var keep []string
	for _, r := range m.Recipients {
		if r != n {
			keep = append(keep, r)
		}
	}
	m.Recipients = keep
	if err := writeAtomic(filepath.Join(s.ClearDir(), ManifestFile), m.Marshal(), 0o600); err != nil {
		return m, SealResult{}, err
	}
	res, err := Seal(s)
	return m, res, err
}

func (s Space) requireClear() (Manifest, error) {
	m, err := s.LoadClear()
	if err != nil {
		if os.IsNotExist(err) {
			if _, serr := os.Stat(s.SealedDir()); serr == nil {
				return m, fmt.Errorf("space %s is sealed only: run git incognito space open %s first", s.Name, s.Name)
			}
			return m, fmt.Errorf("no space named %s", s.Name)
		}
		return m, err
	}
	return m, nil
}

type fileState struct {
	Sum string `json:"sum"`
	Out string `json:"out"`
}

type sealState struct {
	Recip string               `json:"recipients"`
	Files map[string]fileState `json:"files"`
}

func (s Space) loadState() sealState {
	var st sealState
	b, err := os.ReadFile(filepath.Join(s.ClearDir(), stateFile))
	if err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Files == nil {
		st.Files = map[string]fileState{}
	}
	return st
}

func (s Space) saveState(st sealState) error {
	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.ClearDir(), stateFile), b, 0o600)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(data)
	faultinject.Point("space.after-temp-write")
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, mode)
	}
	faultinject.Point("space.before-rename")
	if werr == nil {
		werr = os.Rename(name, path)
	}
	faultinject.Point("space.after-rename")
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}
