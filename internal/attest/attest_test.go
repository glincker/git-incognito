package attest

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestPAEMatchesDSSESpec(t *testing.T) {
	got := string(PAE("a/b", []byte("xyz")))
	if got != "DSSEv1 3 a/b 3 xyz" {
		t.Fatal(got)
	}
}

func TestDecodeRejectsUnknownSchemaAndType(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString([]byte(`{"schema":99}`))
	if _, err := (Envelope{PayloadType: PayloadType, Payload: enc}).Decode(); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("schema: %v", err)
	}
	if _, err := (Envelope{PayloadType: "text/plain", Payload: enc}).Decode(); err == nil {
		t.Fatal("wrong type accepted")
	}
}
