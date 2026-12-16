package attest

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrNoSSHKeygen is returned when the ssh-keygen binary is missing.
var ErrNoSSHKeygen = errors.New("ssh-keygen not found: receipts are signed with OpenSSH (ssh-keygen -Y), install OpenSSH 8.0 or newer")

// ErrBadSignature means a signature exists but does not verify against the allowed signers.
var ErrBadSignature = errors.New("signature does not verify against the allowed signers")

func keygen() (string, error) {
	p, err := exec.LookPath("ssh-keygen")
	if err != nil {
		return "", ErrNoSSHKeygen
	}
	return p, nil
}

func run(bin string, stdin []byte, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	text := strings.TrimSpace(out.String())
	if err != nil {
		return text, fmt.Errorf("%w: %s", err, strings.TrimSpace(errb.String()))
	}
	return text, nil
}

// Sign wraps p in a DSSE envelope signed with the SSH key at keyPath.
func Sign(keyPath string, p Payload) (Envelope, error) {
	bin, err := keygen()
	if err != nil {
		return Envelope{}, err
	}
	body, err := json.Marshal(p)
	if err != nil {
		return Envelope{}, err
	}
	dir, err := os.MkdirTemp("", "gi-attest-")
	if err != nil {
		return Envelope{}, err
	}
	defer os.RemoveAll(dir)
	data := filepath.Join(dir, "pae")
	if err := os.WriteFile(data, PAE(PayloadType, body), 0o600); err != nil {
		return Envelope{}, err
	}
	if _, err := run(bin, nil, "-Y", "sign", "-f", keyPath, "-n", Namespace, data); err != nil {
		return Envelope{}, fmt.Errorf("ssh-keygen -Y sign failed (needs OpenSSH 8.0 or newer, and a key that needs no prompt or a running agent): %w", err)
	}
	sig, err := os.ReadFile(data + ".sig")
	if err != nil {
		return Envelope{}, err
	}
	s := Signature{Sig: base64.StdEncoding.EncodeToString(sig)}
	s.KeyID = fingerprint(bin, keyPath)
	return Envelope{
		PayloadType: PayloadType,
		Payload:     base64.StdEncoding.EncodeToString(body),
		Signatures:  []Signature{s},
	}, nil
}

// fingerprint is best effort, the key id is informational.
func fingerprint(bin, keyPath string) string {
	for _, f := range []string{keyPath + ".pub", keyPath} {
		out, err := run(bin, nil, "-l", "-f", f)
		if err == nil {
			if fs := strings.Fields(out); len(fs) >= 2 {
				return fs[1]
			}
		}
	}
	return ""
}

var goodRe = regexp.MustCompile(`^Good ".*" signature for (\S+) with \S+ key (\S+)`)

// Signer is who signed a receipt.
type Signer struct {
	Principal   string
	Fingerprint string
}

// Verify checks every signature of e against the allowed signers file and
// returns the first signer that verifies.
func Verify(e Envelope, allowedSigners string) (Signer, error) {
	if len(e.Signatures) == 0 {
		return Signer{}, ErrUnsigned
	}
	bin, err := keygen()
	if err != nil {
		return Signer{}, err
	}
	body, err := e.body()
	if err != nil {
		return Signer{}, fmt.Errorf("payload is not base64: %w", err)
	}
	dir, err := os.MkdirTemp("", "gi-attest-")
	if err != nil {
		return Signer{}, err
	}
	defer os.RemoveAll(dir)
	pae := PAE(e.PayloadType, body)
	for _, s := range e.Signatures {
		raw, err := base64.StdEncoding.DecodeString(s.Sig)
		if err != nil {
			continue
		}
		sigFile := filepath.Join(dir, "sig")
		if err := os.WriteFile(sigFile, raw, 0o600); err != nil {
			return Signer{}, err
		}
		names, err := run(bin, nil, "-Y", "find-principals", "-f", allowedSigners, "-s", sigFile)
		if err != nil {
			continue
		}
		for _, who := range strings.Fields(names) {
			out, err := run(bin, pae, "-Y", "verify", "-f", allowedSigners, "-I", who, "-n", Namespace, "-s", sigFile)
			if err != nil {
				continue
			}
			sg := Signer{Principal: who}
			if m := goodRe.FindStringSubmatch(out); m != nil {
				sg.Fingerprint = m[2]
			}
			return sg, nil
		}
	}
	return Signer{}, ErrBadSignature
}
