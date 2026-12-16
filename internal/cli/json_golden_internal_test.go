package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

// TestJSONGoldenUpgrade pins the upgrade --check fields against a fake
// release server, with no network. It lives in the internal package because
// the release endpoint is a package seam.
func TestJSONGoldenUpgrade(t *testing.T) {
	upgradeSetup(t, fakeRelease(t, "v9.9.9", "new-binary", false))
	var out, errb bytes.Buffer
	if code := RunIn(t.TempDir(), []string{"upgrade", "--check", "--json"}, &out, &errb); code != ExitOK {
		t.Fatalf("exit %d: %s%s", code, out.String(), errb.String())
	}
	var m map[string]any
	if err := json.Unmarshal(out.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"current", "latest", "update_available", "upgraded"} {
		if _, ok := m[k]; !ok {
			t.Errorf("upgrade --check lost key %q: %s", k, out.String())
		}
	}
}
