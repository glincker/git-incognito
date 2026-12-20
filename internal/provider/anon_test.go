package provider

import (
	"net/http"
	"net/http/httptest"
	"testing"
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
