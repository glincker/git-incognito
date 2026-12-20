package provider

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAPIURL(t *testing.T) {
	cases := map[string]string{
		"git@gitlab.com:team/sub/notes.git":   "https://gitlab.com/api/v4/projects/team%2Fsub%2Fnotes",
		"https://codeberg.org/me/notes.git":   "https://codeberg.org/api/v1/repos/me/notes",
		"https://user@bitbucket.org/ws/notes": "https://api.bitbucket.org/2.0/repositories/ws/notes",
		"ssh://git@gitlab.com/team/notes.git": "https://gitlab.com/api/v4/projects/team%2Fnotes",
	}
	for in, want := range cases {
		got, ok := apiURL(in)
		if !ok || got != want {
			t.Errorf("%s: got %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"/tmp/r.git", "git@example.com:a/b.git", "https://github.com/a/b"} {
		if _, ok := apiURL(in); ok {
			t.Errorf("%s must not map to an API", in)
		}
	}
}

func TestIsPublicOnlyOn200(t *testing.T) {
	for code, want := range map[int]bool{200: true, 401: false, 403: false, 404: false, 500: false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
		if got := isPublic(srv.URL); got != want {
			t.Errorf("status %d: got %v, want %v", code, got, want)
		}
		srv.Close()
	}
	if isPublic("http://127.0.0.1:1") {
		t.Error("an unreachable host must not count as public")
	}
}

func TestExtraHostsKinds(t *testing.T) {
	t.Setenv("GITINCOGNITO_REMOTE_HOSTS", "git.example.test=gitlab, Forge.Example.Test=gitea ,bb.example.test=bitbucket")
	cases := map[string]string{
		"git@git.example.test:team/sub/notes.git": "https://git.example.test/api/v4/projects/team%2Fsub%2Fnotes",
		"https://forge.example.test/me/notes.git": "https://forge.example.test/api/v1/repos/me/notes",
		"https://u@bb.example.test/ws/notes":      "https://bb.example.test/2.0/repositories/ws/notes",
	}
	for in, want := range cases {
		if got, ok := apiURL(in); !ok || got != want {
			t.Errorf("%s: got %q %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := apiURL("git@other.example.test:a/b.git"); ok {
		t.Error("unlisted host must not map")
	}
}

func TestExtraHostsMalformedAreIgnored(t *testing.T) {
	for _, v := range []string{"", ",,", "nokind", "=gitlab", "h=", "h=unknown", "h:22=gitlab", "a/b=gitea", "=", "h==gitlab"} {
		t.Setenv("GITINCOGNITO_REMOTE_HOSTS", v)
		if got := extraHosts(); len(got) != 0 {
			t.Errorf("%q: want none, got %v", v, got)
		}
	}
	t.Setenv("GITINCOGNITO_REMOTE_HOSTS", "bad,ok.example.test=gitea,h=x")
	if got := extraHosts(); len(got) != 1 || got["ok.example.test"] != "gitea" {
		t.Errorf("got %v", got)
	}
}

func TestCheckPrivateSelfHostedPublicAndPrivate(t *testing.T) {
	for kind, wantPath := range map[string]string{"gitlab": "/api/v4/projects/", "gitea": "/api/v1/repos/", "bitbucket": "/2.0/repositories/"} {
		t.Setenv("GITINCOGNITO_REMOTE_HOSTS", "h.example.test="+kind)
		api, ok := apiURL("https://h.example.test/o/n.git")
		if !ok || !strings.Contains(api, wantPath) {
			t.Fatalf("%s: %q %v", kind, api, ok)
		}
		var got string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.URL.EscapedPath()
			w.WriteHeader(http.StatusOK)
		}))
		if !isPublic(srv.URL + strings.TrimPrefix(api, "https://h.example.test")) {
			t.Errorf("%s: 200 must be public", kind)
		}
		if !strings.HasPrefix(got, wantPath) {
			t.Errorf("%s: path %q", kind, got)
		}
		srv.Close()
	}
}

func TestCheckTimeoutFromEnv(t *testing.T) {
	if checkTimeout() != 4*time.Second {
		t.Error("default must stay 4s")
	}
	t.Setenv("GITINCOGNITO_REMOTE_CHECK_TIMEOUT_MS", "250")
	if checkTimeout() != 250*time.Millisecond {
		t.Error("env not read")
	}
	t.Setenv("GITINCOGNITO_REMOTE_CHECK_TIMEOUT_MS", "-5")
	if checkTimeout() != 4*time.Second {
		t.Error("bad value must fall back")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { time.Sleep(300 * time.Millisecond) }))
	defer srv.Close()
	t.Setenv("GITINCOGNITO_REMOTE_CHECK_TIMEOUT_MS", "50")
	if isPublic(srv.URL) {
		t.Error("a timeout must not count as public")
	}
}
