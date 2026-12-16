package cli_test

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/testutil"
)

func TestVersionPlain(t *testing.T) {
	testutil.Setup(t)
	code, out := run(t, t.TempDir(), "version")
	if code != 0 || !strings.HasPrefix(out, "git-incognito ") || !strings.Contains(out, runtime.Version()) {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestVersionJSON(t *testing.T) {
	testutil.Setup(t)
	code, out := run(t, t.TempDir(), "version", "--json")
	if code != 0 {
		t.Fatal(out)
	}
	var got struct {
		Version   string `json:"version"`
		Commit    string `json:"commit"`
		Date      string `json:"date"`
		GoVersion string `json:"go_version"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Version == "" || got.GoVersion != runtime.Version() {
		t.Fatalf("out=%q err=%v", out, err)
	}
}
