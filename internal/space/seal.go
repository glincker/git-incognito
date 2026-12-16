package space

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"filippo.io/age"

	"github.com/glincker/git-incognito/internal/faultinject"
)

// SealResult counts what one Seal did. It never carries note contents.
type SealResult struct {
	Sealed    int `json:"sealed"`
	Unchanged int `json:"unchanged"`
	Removed   int `json:"removed"`
	Skipped   int `json:"skipped"`
}

func sealedName(salt, rel string) string {
	h := sha256.Sum256([]byte(salt + "\x00" + rel))
	return hex.EncodeToString(h[:16]) + ".age"
}

// clearFiles lists regular files in the clear folder by slash path. Symlinks
// and special files are skipped and counted.
func (s Space) clearFiles() (files []string, skipped int, err error) {
	root := s.ClearDir()
	if fi, err := os.Lstat(root); err != nil || !fi.IsDir() {
		return nil, 0, fmt.Errorf("%s is not a folder", root)
	}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if rel == ManifestFile || rel == stateFile || strings.HasPrefix(d.Name(), ".tmp-") {
			return nil
		}
		if !d.Type().IsRegular() || strings.ContainsAny(rel, "\n\r") {
			skipped++
			return nil
		}
		files = append(files, rel)
		return nil
	})
	sort.Strings(files)
	return files, skipped, err
}

// Seal encrypts every file of the clear folder into the synced location.
// Files whose content and recipient set did not change keep their previous
// ciphertext byte for byte, so git sees no change. Local state for that check
// lives in the clear folder and is never synced.
func Seal(s Space) (SealResult, error) {
	var res SealResult
	m, err := s.requireClear()
	if err != nil {
		return res, err
	}
	recips, err := ParseRecipients(m.Recipients)
	if err != nil {
		return res, err
	}
	if err := EnsureExcluded(s.Notes); err != nil {
		return res, err
	}
	files, skipped, err := s.clearFiles()
	if err != nil {
		return res, err
	}
	res.Skipped = skipped
	st := s.loadState()
	rh := m.recipHash()
	if st.Recip != rh {
		st = sealState{Recip: rh, Files: map[string]fileState{}}
	}
	if err := os.MkdirAll(s.SealedDir(), 0o700); err != nil {
		return res, err
	}
	keep := map[string]bool{"space.toml": true}
	next := sealState{Recip: rh, Files: map[string]fileState{}}
	for _, rel := range files {
		body, err := os.ReadFile(filepath.Join(s.ClearDir(), filepath.FromSlash(rel)))
		if err != nil {
			return res, err
		}
		sum := sha256.Sum256(body)
		fst := fileState{Sum: hex.EncodeToString(sum[:]), Out: sealedName(m.Salt, rel)}
		keep[fst.Out] = true
		out := filepath.Join(s.SealedDir(), fst.Out)
		if old, ok := st.Files[rel]; ok && old == fst {
			if _, err := os.Stat(out); err == nil {
				res.Unchanged++
				next.Files[rel] = fst
				continue
			}
		}
		var buf bytes.Buffer
		w, err := age.Encrypt(&buf, recips...)
		if err != nil {
			return res, err
		}
		if _, err := io.WriteString(w, rel+"\n"); err != nil {
			return res, err
		}
		if _, err := w.Write(body); err != nil {
			return res, err
		}
		if err := w.Close(); err != nil {
			return res, err
		}
		if err := writeAtomic(out, buf.Bytes(), 0o600); err != nil {
			return res, err
		}
		faultinject.Point("space.seal.after-file")
		res.Sealed++
		next.Files[rel] = fst
	}
	ents, err := os.ReadDir(s.SealedDir())
	if err != nil {
		return res, err
	}
	for _, e := range ents {
		if !keep[e.Name()] && (strings.HasSuffix(e.Name(), ".age") || strings.HasPrefix(e.Name(), ".tmp-")) {
			if err := os.Remove(filepath.Join(s.SealedDir(), e.Name())); err != nil {
				return res, err
			}
			res.Removed++
		}
	}
	if err := writeIfChanged(filepath.Join(s.SealedDir(), "space.toml"), m.Marshal(), 0o644); err != nil {
		return res, err
	}
	faultinject.Point("space.seal.before-state")
	return res, s.saveState(next)
}

func writeIfChanged(path string, data []byte, mode os.FileMode) error {
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
		return nil
	}
	return writeAtomic(path, data, mode)
}

// OpenResult counts what one Open did.
type OpenResult struct {
	Opened  int `json:"opened"`
	Skipped int `json:"skipped"`
}

// Open decrypts the sealed files into the clear folder. Files that no given
// identity can read are counted as skipped. It does not delete local files
// that are gone from the sealed set.
func Open(s Space, identityPath string) (OpenResult, error) {
	var res OpenResult
	m, err := s.LoadSealed()
	if err != nil {
		if os.IsNotExist(err) {
			return res, fmt.Errorf("no sealed space named %s (pull first?)", s.Name)
		}
		return res, err
	}
	ids, err := LoadIdentities(identityPath)
	if err != nil {
		return res, err
	}
	if err := EnsureExcluded(s.Notes); err != nil {
		return res, err
	}
	if fi, err := os.Lstat(s.ClearDir()); err == nil && !fi.IsDir() {
		return res, fmt.Errorf("%s is not a folder", s.ClearDir())
	}
	if err := os.MkdirAll(s.ClearDir(), 0o700); err != nil {
		return res, err
	}
	ents, err := os.ReadDir(s.SealedDir())
	if err != nil {
		return res, err
	}
	st := s.loadState()
	st.Recip = m.recipHash()
	noMatch := 0
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".age") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(s.SealedDir(), e.Name()))
		if err != nil {
			return res, err
		}
		r, err := age.Decrypt(bytes.NewReader(raw), ids...)
		if err != nil {
			var nm *age.NoIdentityMatchError
			if errors.As(err, &nm) {
				noMatch++
				res.Skipped++
				continue
			}
			return res, fmt.Errorf("%s: %w", e.Name(), err)
		}
		plain, err := io.ReadAll(r)
		if err != nil {
			return res, fmt.Errorf("%s: %w", e.Name(), err)
		}
		rel, body, ok := bytes.Cut(plain, []byte("\n"))
		if !ok {
			return res, fmt.Errorf("%s: malformed payload", e.Name())
		}
		dst, err := safeJoin(s.ClearDir(), string(rel))
		if err != nil {
			return res, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if err := writeAtomic(dst, body, 0o600); err != nil {
			return res, err
		}
		sum := sha256.Sum256(body)
		st.Files[string(rel)] = fileState{Sum: hex.EncodeToString(sum[:]), Out: e.Name()}
		faultinject.Point("space.open.after-file")
		res.Opened++
	}
	if res.Opened == 0 && noMatch > 0 {
		return res, errors.New("this identity is not a recipient of any file in the space")
	}
	if err := writeAtomic(filepath.Join(s.ClearDir(), ManifestFile), m.Marshal(), 0o600); err != nil {
		return res, err
	}
	faultinject.Point("space.open.before-state")
	return res, s.saveState(st)
}

// safeJoin resolves a slash path under root and refuses anything that could
// land outside it: absolute paths, "..", reserved names and symlinked parents.
func safeJoin(root, rel string) (string, error) {
	clean := filepath.Clean(filepath.FromSlash(rel))
	if rel == "" || filepath.IsAbs(clean) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, `\`) || clean == "." || clean == ".." ||
		strings.HasPrefix(clean, ".."+string(filepath.Separator)) || clean == ManifestFile || clean == stateFile {
		return "", fmt.Errorf("unsafe path in sealed file")
	}
	cur := root
	parts := strings.Split(clean, string(filepath.Separator))
	for i, p := range parts {
		cur = filepath.Join(cur, p)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("refusing to write through a symlink")
		}
		if i < len(parts)-1 && !fi.IsDir() {
			return "", fmt.Errorf("path component is not a folder")
		}
	}
	return filepath.Join(root, clean), nil
}

func sumHex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
