package canary

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/glincker/git-incognito/internal/testutil"
)

func setup(t *testing.T) (home, notes string) {
	t.Helper()
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	home = filepath.Join(root, "home")
	notes = filepath.Join(root, "proj", ".incognito")
	if err := os.MkdirAll(notes, 0o755); err != nil {
		t.Fatal(err)
	}
	return
}

func note(t *testing.T, notes, name, body string) string {
	t.Helper()
	p := filepath.Join(notes, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlantIsIdempotentAndPrivate(t *testing.T) {
	home, notes := setup(t)
	p := note(t, notes, "plan.md", "secret roadmap")
	e1, fresh, err := Plant(home, "proj", notes, p, nil)
	if err != nil || !fresh {
		t.Fatal(fresh, err)
	}
	e2, fresh, err := Plant(home, "proj", notes, p, nil)
	if err != nil || fresh || e2.Token != e1.Token {
		t.Fatal("second plant must keep the first token", fresh, err)
	}
	b, _ := os.ReadFile(p)
	if strings.Count(string(b), e1.Token) != 1 || !strings.HasPrefix(string(b), "secret roadmap\n") {
		t.Fatalf("note body: %q", b)
	}
	fi, err := os.Stat(registryPath(home))
	if err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatal("registry must be 0600", fi.Mode())
	}
	if len(e1.Token) != 24 {
		t.Fatal("token length")
	}
}

func TestPlantRefusals(t *testing.T) {
	testutil.NeedsSymlinks(t)
	home, notes := setup(t)
	outside := filepath.Join(filepath.Dir(notes), "README.md")
	_ = os.WriteFile(outside, []byte("x"), 0o644)
	if _, _, err := Plant(home, "proj", notes, outside, nil); err == nil {
		t.Fatal("outside path accepted")
	}
	link := filepath.Join(notes, "link.md")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("no symlinks")
	}
	if _, _, err := Plant(home, "proj", notes, link, nil); err == nil {
		t.Fatal("symlink escape accepted")
	}
	p := note(t, notes, "a.md", "x")
	if _, _, err := Plant(home, "proj", notes, p, func(string) bool { return true }); err == nil {
		t.Fatal("tracked file accepted")
	}
	if b, _ := os.ReadFile(outside); string(b) != "x" {
		t.Fatal("outside file was modified")
	}
}

func TestFindAndRemove(t *testing.T) {
	home, notes := setup(t)
	e, _, err := Plant(home, "proj", notes, note(t, notes, "a.md", "private words"), nil)
	if err != nil {
		t.Fatal(err)
	}
	hits, _ := Find(home, "stdin", []byte("pasted "+e.Token+" here"))
	if len(hits) != 1 || hits[0].File != "a.md" {
		t.Fatalf("hits %v", hits)
	}
	if hits, _ := Find(home, "stdin", []byte("nothing")); len(hits) != 0 {
		t.Fatal("false hit")
	}
	if err := Remove(home, e.Token); err != nil {
		t.Fatal(err)
	}
	if hits, _ := Find(home, "stdin", []byte(e.Token)); len(hits) != 0 {
		t.Fatal("removed token still found")
	}
	if Remove(home, e.Token) == nil {
		t.Fatal("second remove should fail")
	}
}

func TestWatchHitMissAndNoLeakInLogs(t *testing.T) {
	home, notes := setup(t)
	e, _, _ := Plant(home, "proj", notes, note(t, notes, "a.md", "PRIVATE-BODY-TEXT"), nil)
	mux := http.NewServeMux()
	mux.HandleFunc("/hit", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<p>" + e.Token + "</p>")) })
	mux.HandleFunc("/miss", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("clean")) })
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", 100) + e.Token))
	})
	srv := httptest.NewTLSServer(mux)
	defer srv.Close()
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	l := WatchLimits{Timeout: 5 * time.Second, MaxBytes: 1 << 20}
	res, err := Watch(home, srv.Client(), l, []string{srv.URL + "/hit", srv.URL + "/miss", "http://example.invalid/x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res[0].Hits) != 1 || len(res[1].Hits) != 0 || res[2].Err == "" {
		t.Fatalf("%+v", res)
	}
	capped, _ := Watch(home, srv.Client(), WatchLimits{Timeout: time.Second, MaxBytes: 50}, []string{srv.URL + "/big"})
	if len(capped[0].Hits) != 0 {
		t.Fatal("size cap not applied")
	}
	if strings.Contains(logs.String(), "PRIVATE-BODY-TEXT") || strings.Contains(logs.String(), e.Token) {
		t.Fatal("logs carry private data")
	}
}

func TestLimitsFromEnv(t *testing.T) {
	t.Setenv("GITINCOGNITO_CANARY_TIMEOUT_SECS", "3")
	t.Setenv("GITINCOGNITO_CANARY_MAX_BYTES", "99")
	l := LimitsFromEnv()
	if l.Timeout != 3*time.Second || l.MaxBytes != 99 {
		t.Fatalf("%+v", l)
	}
}
