package canary

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/glincker/git-incognito/internal/envvar"
)

const (
	defaultTimeoutSecs = 10
	defaultMaxBytes    = 2 << 20
	maxRedirects       = 3
)

// WatchLimits comes from the environment: GITINCOGNITO_CANARY_TIMEOUT_SECS
// and GITINCOGNITO_CANARY_MAX_BYTES.
type WatchLimits struct {
	Timeout  time.Duration
	MaxBytes int64
}

func LimitsFromEnv() WatchLimits {
	l := WatchLimits{Timeout: defaultTimeoutSecs * time.Second, MaxBytes: defaultMaxBytes}
	var n int64
	if _, err := fmt.Sscanf(envvar.Get("GITINCOGNITO_CANARY_TIMEOUT_SECS"), "%d", &n); err == nil && n > 0 {
		l.Timeout = time.Duration(n) * time.Second
	}
	if _, err := fmt.Sscanf(envvar.Get("GITINCOGNITO_CANARY_MAX_BYTES"), "%d", &n); err == nil && n > 0 {
		l.MaxBytes = n
	}
	return l
}

// WatchResult has one row per URL: a fetch error leaves Err set and no hits.
type WatchResult struct {
	URL  string `json:"url"`
	Hits []Hit  `json:"hits"`
	Err  string `json:"error,omitempty"`
}

// NewClient builds a plain client: no cookies, no credentials, https only
// across redirects, a bounded redirect count.
func NewClient(l WatchLimits) *http.Client {
	return &http.Client{
		Timeout: l.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > maxRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "https" {
				return errors.New("redirect to a non https url")
			}
			return nil
		},
	}
}

// Watch fetches each public URL with a plain GET and looks for planted tokens.
// Only the page body is searched; discovering unknown pages is out of scope.
func Watch(home string, client *http.Client, l WatchLimits, urls []string) ([]WatchResult, error) {
	r, err := load(home)
	if err != nil {
		return nil, err
	}
	out := make([]WatchResult, 0, len(urls))
	for _, u := range urls {
		res := WatchResult{URL: u, Hits: []Hit{}}
		body, err := fetch(client, l, u)
		if err != nil {
			res.Err = err.Error()
		} else if h := findIn(r.Canaries, u, body); h != nil {
			res.Hits = h
		}
		out = append(out, res)
	}
	return out, nil
}

func fetch(client *http.Client, l WatchLimits, raw string) ([]byte, error) {
	pu, err := url.Parse(raw)
	if err != nil || pu.Scheme != "https" || pu.Host == "" {
		return nil, errors.New("only https urls are fetched")
	}
	if pu.User != nil {
		return nil, errors.New("urls with credentials are refused")
	}
	resp, err := client.Get(raw)
	if err != nil {
		return nil, errors.New("fetch failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, l.MaxBytes))
}
