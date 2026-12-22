package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// GitHubAPI is the REST API root; replaced by a local server in tests.
var GitHubAPI = "https://api.github.com"

type Release struct {
	ID          int64     `json:"id"`
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	HTMLURL     string    `json:"html_url"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	PublishedAt time.Time `json:"published_at"`
	Assets      []Asset   `json:"assets"`
}

type Asset struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	DownloadURL string `json:"browser_download_url"`
	UpdatedAt   string `json:"updated_at"`
}

var ErrRepoNotFound = errors.New("repository not found or private")

type GitHub struct {
	Token string
	HTTP  *http.Client
}

func NewGitHub() *GitHub {
	return &GitHub{Token: strings.TrimSpace(os.Getenv("GITHUB_TOKEN")), HTTP: &http.Client{Timeout: time.Minute}}
}

// get calls the API, retrying a few times on GitHub's own server errors (5xx), which happen.
func (g *GitHub) get(ctx context.Context, path string, into any) error {
	headers := map[string]string{"Accept": "application/vnd.github+json"}
	if g.Token != "" {
		headers["Authorization"] = "Bearer " + g.Token
	}
	return getJSON(ctx, g.HTTP, GitHubAPI+path, headers, ErrRepoNotFound, ErrGitHubUnavailable, into)
}

// retryDelay is the base wait between retries (2 s, 8 s, 18 s); shortened in tests.
var retryDelay = 2 * time.Second

// ErrGitHubUnavailable is a server error GitHub kept answering.
var ErrGitHubUnavailable = errors.New("GitHub server error")

// getJSON GETs a JSON API (GitHub, Modrinth), retrying server errors (5xx) and rate limits (429)
// a few times: notFound on a 404, unavailable when the server kept failing.
func getJSON(ctx context.Context, client *http.Client, url string, headers map[string]string, notFound, unavailable error, into any) error {
	var err error
	for attempt := 0; attempt < 4; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * retryDelay):
			}
		}
		var retry bool
		retry, err = getJSONOnce(ctx, client, url, headers, notFound, unavailable, into)
		if !retry {
			return err
		}
	}
	return err
}

func getJSONOnce(ctx context.Context, client *http.Client, url string, headers map[string]string, notFound, unavailable error, into any) (retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return true, fmt.Errorf("%w: %v", unavailable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, notFound
	}
	if resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return true, fmt.Errorf("%w: GET %s: HTTP %d: %s", unavailable, url, resp.StatusCode, body)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return false, fmt.Errorf("GET %s: HTTP %d: %s", url, resp.StatusCode, body)
	}
	return false, json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(into)
}

// userAgent identifies the scanner to the APIs it calls (Modrinth asks for a contact).
const userAgent = "skript-docs-scanner (github.com/Romitou/skript-docs)"

// Releases lists a repository's most recent releases, newest first (GitHub's order).
func (g *GitHub) Releases(ctx context.Context, repo string) ([]Release, error) {
	var releases []Release
	return releases, g.get(ctx, "/repos/"+repo+"/releases?per_page=30", &releases)
}

// RepoExists checks a repository is public (validate, for pull requests).
func (g *GitHub) RepoExists(ctx context.Context, repo string) error {
	var out struct {
		Private bool `json:"private"`
	}
	if err := g.get(ctx, "/repos/"+repo, &out); err != nil {
		return err
	}
	if out.Private {
		return ErrRepoNotFound
	}
	return nil
}

var excludedJar = regexp.MustCompile(`(?i)-(sources|javadoc)\.jar$`)

// LatestRelease is the release to document: the newest published one (drafts never, pre-releases
// only when the entry asks for them, or when the repository has nothing else) that has a usable
// jar.
func LatestRelease(addon TrackedAddon, releases []Release) (Release, Asset, error) {
	pick := func(prereleases bool) (Release, bool) {
		for _, rel := range releases {
			if !rel.Draft && (prereleases || !rel.Prerelease) {
				return rel, true
			}
		}
		return Release{}, false
	}
	rel, ok := pick(addon.Prereleases)
	if !ok {
		rel, ok = pick(true)
	}
	if !ok {
		return Release{}, Asset{}, errors.New("no published release")
	}
	// The newest release decides: an older one is not "the latest".
	asset, err := PickAsset(addon, rel)
	return rel, asset, err
}

// PickAsset chooses the plugin jar of a release: the assets matching the entry's asset pattern,
// or else every .jar but -sources/-javadoc; among several, the largest (usually the shaded one).
// Only files of the repository's own releases are accepted.
func PickAsset(addon TrackedAddon, rel Release) (Asset, error) {
	var pattern *regexp.Regexp
	if addon.Asset != "" {
		pattern = regexp.MustCompile(addon.Asset) // checked by LoadTracked
	}
	prefix := "https://github.com/" + addon.Repo + "/releases/download/"
	var best *Asset
	elsewhere := ""
	for i := range rel.Assets {
		a := &rel.Assets[i]
		if !strings.HasPrefix(a.DownloadURL, prefix) {
			elsewhere = a.DownloadURL
			continue
		}
		if pattern != nil {
			if !pattern.MatchString(a.Name) {
				continue
			}
		} else if !strings.HasSuffix(strings.ToLower(a.Name), ".jar") || excludedJar.MatchString(a.Name) {
			continue
		}
		if best == nil || a.Size > best.Size {
			best = a
		}
	}
	if best == nil {
		if elsewhere != "" {
			return Asset{}, fmt.Errorf("release %s belongs to another repository (renamed? update addons.json): %s", rel.TagName, elsewhere)
		}
		return Asset{}, fmt.Errorf("release %s has no jar", rel.TagName)
	}
	return *best, nil
}
