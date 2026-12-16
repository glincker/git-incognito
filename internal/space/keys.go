package space

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
)

// DefaultKeyPath is where the age identity lives unless --identity says
// otherwise: $XDG_CONFIG_HOME or ~/.config, then git-incognito/age.key.
func DefaultKeyPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		u, _ := os.UserHomeDir()
		base = filepath.Join(u, ".config")
	}
	return filepath.Join(base, "git-incognito", "age.key")
}

// NormalizeRecipient trims a public key to the form stored in the manifest.
// SSH keys lose their comment so one key never appears twice.
func NormalizeRecipient(s string) (string, error) {
	f := strings.Fields(s)
	switch {
	case len(f) == 1 && strings.HasPrefix(f[0], "age1"):
		if _, err := parseRecipient(f[0]); err != nil {
			return "", err
		}
		return f[0], nil
	case len(f) >= 2 && strings.HasPrefix(f[0], "ssh-"):
		n := f[0] + " " + f[1]
		if _, err := parseRecipient(n); err != nil {
			return "", err
		}
		return n, nil
	}
	return "", fmt.Errorf("unsupported recipient %q: use an age1... key or an ssh-ed25519 or ssh-rsa public key", short(s))
}

func short(s string) string {
	if len(s) > 24 {
		return s[:24] + "..."
	}
	return s
}

func parseRecipient(s string) (age.Recipient, error) {
	switch {
	case strings.HasPrefix(s, "age1pq1"):
		return age.ParseHybridRecipient(s)
	case strings.HasPrefix(s, "age1"):
		return age.ParseX25519Recipient(s) //nolint:staticcheck // plain age1 keys are what the age CLI prints
	case strings.HasPrefix(s, "ssh-"):
		return agessh.ParseRecipient(s)
	}
	return nil, fmt.Errorf("unsupported recipient %q", short(s))
}

// ParseRecipients turns manifest strings into age recipients.
func ParseRecipients(list []string) ([]age.Recipient, error) {
	out := make([]age.Recipient, 0, len(list))
	for _, s := range list {
		r, err := parseRecipient(s)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, errors.New("space has no recipients")
	}
	return out, nil
}

// LoadIdentities reads an age identity file or an unencrypted SSH private key.
func LoadIdentities(path string) ([]age.Identity, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no identity at %s (make one with: git incognito space keygen)", path)
		}
		return nil, err
	}
	if bytes.Contains(b, []byte("AGE-SECRET-KEY-")) {
		return age.ParseIdentities(bytes.NewReader(b))
	}
	id, err := agessh.ParseIdentity(b)
	if err != nil {
		if strings.Contains(err.Error(), "passphrase") {
			return nil, fmt.Errorf("%s is passphrase protected: use an age key or an unencrypted ssh key", path)
		}
		return nil, fmt.Errorf("%s is not an age identity or ssh private key", path)
	}
	return []age.Identity{id}, nil
}

// OwnerFromKey returns the public key of the age identity at path.
func OwnerFromKey(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	ids, err := age.ParseIdentities(bytes.NewReader(b))
	if err != nil {
		return "", false
	}
	for _, id := range ids {
		switch v := id.(type) {
		case *age.X25519Identity:
			return v.Recipient().String(), true
		case *age.HybridIdentity:
			return v.Recipient().String(), true
		}
	}
	return "", false
}

// GenerateKey writes a new age identity (0600) and returns its public key.
// It refuses to overwrite an existing file.
func GenerateKey(path string) (string, error) {
	id, err := age.GenerateX25519Identity() //nolint:staticcheck // see parseRecipient
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return "", fmt.Errorf("%s already exists, not overwriting", path)
		}
		return "", err
	}
	pub := id.Recipient().String()
	_, werr := fmt.Fprintf(f, "# public key: %s\n%s\n", pub, id.String())
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return pub, werr
}
