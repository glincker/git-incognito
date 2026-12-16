// Package attest builds and checks leak receipts.
//
// A receipt says: the guard ran over exactly this commit range with these
// settings and found nothing. It attests that a process ran. It is not a proof
// that nothing leaked, and it says nothing about content the guard cannot
// know about. The payload carries commit ids, counts and digests only: no
// note text, no note paths, no fingerprint values.
package attest

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	// PayloadType is the DSSE payload type of a receipt.
	PayloadType = "application/vnd.git-incognito.receipt+json"
	// Namespace separates receipt signatures from any other SSH signature.
	Namespace = "git-incognito-receipt"
	// NotesRef is the only ref `attest publish` ever pushes.
	NotesRef = "refs/notes/git-incognito-receipts"
	// SchemaVersion is the payload schema this build writes and accepts.
	SchemaVersion = 1
)

// Payload is the signed statement. Boundary lists the commits just outside the
// range, so verify can rebuild the same range after the head moved.
type Payload struct {
	Schema       int      `json:"schema"`
	Result       string   `json:"result"`
	Range        string   `json:"range"`
	Head         string   `json:"head"`
	Tree         string   `json:"tree"`
	Boundary     []string `json:"boundary"`
	Commits      []string `json:"commits"`
	Tool         string   `json:"tool"`
	IndexVersion int      `json:"index_version"`
	IndexState   string   `json:"index_state"`
	ParamsDigest string   `json:"params_digest"`
	PolicyDigest string   `json:"policy_digest,omitempty"`
	Files        int      `json:"files"`
	Chunks       int      `json:"chunks"`
	Created      string   `json:"created"`
}

// Signature is one DSSE signature. Sig is the base64 of the armored SSH
// signature, KeyID the signer fingerprint when it could be read.
type Signature struct {
	KeyID string `json:"keyid,omitempty"`
	Sig   string `json:"sig"`
}

// Envelope is a DSSE envelope.
type Envelope struct {
	PayloadType string      `json:"payloadType"`
	Payload     string      `json:"payload"`
	Signatures  []Signature `json:"signatures"`
}

// PAE is the DSSE pre-authentication encoding, the exact bytes that get signed.
func PAE(payloadType string, body []byte) []byte {
	return fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(body), body)
}

// Decode returns the payload and rejects a wrong type or an unknown schema.
func (e Envelope) Decode() (Payload, error) {
	var p Payload
	if e.PayloadType != PayloadType {
		return p, fmt.Errorf("unexpected payload type %q", e.PayloadType)
	}
	body, err := base64.StdEncoding.DecodeString(e.Payload)
	if err != nil {
		return p, fmt.Errorf("payload is not base64: %w", err)
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return p, fmt.Errorf("payload is not valid JSON: %w", err)
	}
	if p.Schema != SchemaVersion {
		return p, fmt.Errorf("unsupported receipt schema %d (this build reads %d)", p.Schema, SchemaVersion)
	}
	return p, nil
}

// ErrUnsigned means the envelope carries no signature at all.
var ErrUnsigned = errors.New("receipt has no signature")

func (e Envelope) body() ([]byte, error) {
	return base64.StdEncoding.DecodeString(e.Payload)
}

// Marshal is the compact one-line form stored in notes and files.
func (e Envelope) Marshal() ([]byte, error) { return json.Marshal(e) }

// ParseEnvelope reads an envelope from JSON.
func ParseEnvelope(b []byte) (Envelope, error) {
	var e Envelope
	if err := json.Unmarshal(b, &e); err != nil {
		return e, fmt.Errorf("receipt is not valid JSON: %w", err)
	}
	return e, nil
}
