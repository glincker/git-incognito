package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/glincker/git-incognito/internal/canary"
	"github.com/glincker/git-incognito/internal/testutil"
)

func TestCanaryCheckStdin(t *testing.T) {
	home := testutil.Setup(t)
	proj := testutil.Project(t, "demo")
	notes := proj + "/.incognito"
	if err := mkNote(notes+"/a.md", "body\n"); err != nil {
		t.Fatal(err)
	}
	e, _, err := canary.Plant(home, proj, notes, notes+"/a.md", nil)
	if err != nil {
		t.Fatal(err)
	}
	old := canaryStdin
	defer func() { canaryStdin = old }()
	for text, want := range map[string]int{"hello": 0, "see " + e.Token: 2} {
		canaryStdin = strings.NewReader(text)
		var out, errb bytes.Buffer
		if code := RunIn(proj, []string{"canary", "check", "--stdin"}, &out, &errb); code != want {
			t.Fatalf("%q: code %d", text, code)
		}
	}
	hits, err := CanaryFind(home, "x", []byte(e.Token))
	if err != nil || len(hits) != 1 {
		t.Fatal(hits, err)
	}
}

func mkNote(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o644)
}
