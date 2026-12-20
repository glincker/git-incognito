package provider

import (
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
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

// apiURL maps a remote on a known host to the anonymous API endpoint that
// answers 200 only for a public repository.
func apiURL(remote string) (string, bool) {
	m := hostRe.FindStringSubmatch(remote)
	if m == nil {
		return "", false
	}
	host, path := strings.ToLower(m[1]), m[2]
	switch host {
	case "gitlab.com":
		return "https://gitlab.com/api/v4/projects/" + url.PathEscape(path), true
	case "codeberg.org":
		return "https://codeberg.org/api/v1/repos/" + path, true
	case "bitbucket.org":
		return "https://api.bitbucket.org/2.0/repositories/" + path, true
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
	c := http.Client{Timeout: 4 * time.Second}
	resp, err := c.Get(api)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
