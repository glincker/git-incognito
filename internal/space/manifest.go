package space

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// ManifestFile is the manifest name inside the clear folder.
const ManifestFile = ".space.toml"

// FormatVersion is the manifest format this build reads and writes.
const FormatVersion = 1

// Manifest lists who can read a space. It holds public keys only, so the
// sealed copy is stored unencrypted next to the .age files.
type Manifest struct {
	// Version is the manifest format, 0 for files written before it existed.
	Version    int
	Name       string
	Owner      string
	Salt       string
	Recipients []string
}

func newSalt() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// Marshal writes the small TOML subset Parse reads back.
func (m Manifest) Marshal() []byte {
	var sb strings.Builder
	sb.WriteString("# git-incognito space manifest. Public keys only, no secrets.\n")
	fmt.Fprintf(&sb, "version = %d\n", FormatVersion)
	fmt.Fprintf(&sb, "name = %s\nowner = %s\nsalt = %s\n", strconv.Quote(m.Name), strconv.Quote(m.Owner), strconv.Quote(m.Salt))
	sb.WriteString("recipients = [\n")
	for _, r := range m.Recipients {
		fmt.Fprintf(&sb, "  %s,\n", strconv.Quote(r))
	}
	sb.WriteString("]\n")
	return []byte(sb.String())
}

// ParseManifest reads the subset written by Marshal.
func ParseManifest(b []byte) (Manifest, error) {
	var m Manifest
	in := false
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if in {
			if line == "]" {
				in = false
				continue
			}
			s, err := strconv.Unquote(strings.TrimSuffix(line, ","))
			if err != nil {
				return m, fmt.Errorf("manifest: bad recipient line %q", line)
			}
			m.Recipients = append(m.Recipients, s)
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return m, fmt.Errorf("manifest: bad line %q", line)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "recipients" {
			if v != "[" {
				return m, errors.New("manifest: recipients must open with [ on its own line")
			}
			in = true
			continue
		}
		if k == "version" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return m, errors.New("manifest: bad version")
			}
			if n > FormatVersion {
				return m, fmt.Errorf("manifest: format version %d is newer than this build reads (%d): upgrade git-incognito", n, FormatVersion)
			}
			m.Version = n
			continue
		}
		s, err := strconv.Unquote(v)
		if err != nil {
			return m, fmt.Errorf("manifest: bad value for %s", k)
		}
		switch k {
		case "name":
			m.Name = s
		case "owner":
			m.Owner = s
		case "salt":
			m.Salt = s
		}
	}
	if in {
		return m, errors.New("manifest: unterminated recipients list")
	}
	if m.Name == "" || m.Salt == "" || len(m.Recipients) == 0 {
		return m, errors.New("manifest: name, salt and recipients are required")
	}
	return m, nil
}

func (m Manifest) has(r string) bool {
	for _, x := range m.Recipients {
		if x == r {
			return true
		}
	}
	return false
}

// recipHash identifies the recipient set, so a change forces re-encryption.
func (m Manifest) recipHash() string {
	rs := append([]string(nil), m.Recipients...)
	sort.Strings(rs)
	return hashHex(strings.Join(rs, "\n"))
}
