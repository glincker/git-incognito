package provider

import (
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/glincker/git-incognito/internal/envvar"
)

var ghRe = regexp.MustCompile(`github\.com[:/]([^/]+)/([^/]+?)(?:\.git)?/?$`)

func GitHubSlug(remote string) (string, bool) {
	m := ghRe.FindStringSubmatch(remote)
	if m == nil {
		return "", false
	}
	return m[1] + "/" + m[2], true
}

// CheckPrivate fails only when it can prove the remote is public. It cannot
// verify non-GitHub remotes or hosts without `gh`, and then it allows them.
func CheckPrivate(remote string) error {
	if envvar.Get("GITINCOGNITO_SKIP_PRIVATE_CHECK") == "1" {
		return nil
	}
	slug, ok := GitHubSlug(remote)
	if !ok {
		return checkAnonymous(remote)
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return nil
	}
	out, err := exec.Command("gh", "repo", "view", slug, "--json", "isPrivate", "-q", ".isPrivate").Output()
	if err != nil {
		return nil
	}
	if strings.TrimSpace(string(out)) == "false" {
		return fmt.Errorf("remote %s is public", slug)
	}
	return nil
}

var hostRe = regexp.MustCompile(`^(?:[a-z+]+://)?(?:[^@/]+@)?([^/:]+)[:/](.+?)(?:\.git)?/?$`)

// extraHosts parses GITINCOGNITO_REMOTE_HOSTS ("host=kind,host=kind"). Bad
// entries are dropped so a typo can never block a sync.
func extraHosts() map[string]string {
	out := map[string]string{}
	for _, e := range strings.Split(envvar.Get("GITINCOGNITO_REMOTE_HOSTS"), ",") {
		h, kind, ok := strings.Cut(strings.TrimSpace(e), "=")
		h, kind = strings.ToLower(strings.TrimSpace(h)), strings.ToLower(strings.TrimSpace(kind))
		if !ok || h == "" || strings.ContainsAny(h, ":/@ ") {
			continue
		}
		switch kind {
		case "gitlab", "gitea", "bitbucket":
			out[h] = kind
		}
	}
	return out
}

// apiURL maps a remote on a known or configured host to the anonymous API
// endpoint that answers 200 only for a public repository.
func apiURL(remote string) (string, bool) {
	m := hostRe.FindStringSubmatch(remote)
	if m == nil {
		return "", false
	}
	host, path := strings.ToLower(m[1]), m[2]
	kind := map[string]string{"gitlab.com": "gitlab", "codeberg.org": "gitea", "bitbucket.org": "bitbucket"}[host]
	if kind == "" {
		kind = extraHosts()[host]
	}
	switch kind {
	case "gitlab":
		return "https://" + host + "/api/v4/projects/" + url.PathEscape(path), true
	case "gitea":
		return "https://" + host + "/api/v1/repos/" + path, true
	case "bitbucket":
		if host == "bitbucket.org" {
			host = "api.bitbucket.org"
		}
		return "https://" + host + "/2.0/repositories/" + path, true
	}
	return "", false
}

// checkAnonymous asks the host without credentials. A private repository
// answers 401, 403 or 404, so only a 200 proves the remote is public.
func checkAnonymous(remote string) error {
	api, ok := apiURL(remote)
	if !ok {
		return nil
	}
	if isPublic(api) {
		return fmt.Errorf("remote %s is public", remote)
	}
	return nil
}

func isPublic(api string) bool {
	c := http.Client{Timeout: checkTimeout()}
	resp, err := c.Get(api)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func checkTimeout() time.Duration {
	if n, err := strconv.Atoi(envvar.Get("GITINCOGNITO_REMOTE_CHECK_TIMEOUT_MS")); err == nil && n > 0 {
		return time.Duration(n) * time.Millisecond
	}
	return 4 * time.Second
}
