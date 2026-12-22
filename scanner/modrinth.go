package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// ModrinthAPI is the REST API root; replaced by a local server in tests.
var ModrinthAPI = "https://api.modrinth.com/v2"

// modrinthCDN is where Modrinth serves the files of a project's versions.
const modrinthCDN = "https://cdn.modrinth.com/data/"

// modrinthLoaders are the server platforms an extractor image runs plugins of.
var modrinthLoaders = []string{"paper", "spigot", "bukkit", "purpur", "folia"}

var (
	ErrModrinthNotFound    = errors.New("Modrinth project not found")
	ErrModrinthUnavailable = errors.New("Modrinth server error")
)

var modrinthSlugPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,64}$`)

// ModrinthVersion is a version of a Modrinth project, as /project/{id}/version lists them.
type ModrinthVersion struct {
	ID            string         `json:"id"`
	ProjectID     string         `json:"project_id"`
	Name          string         `json:"name"`
	VersionNumber string         `json:"version_number"`
	VersionType   string         `json:"version_type"` // release, beta, alpha
	Loaders       []string       `json:"loaders"`
	DatePublished time.Time      `json:"date_published"`
	Files         []ModrinthFile `json:"files"`
}

type ModrinthFile struct {
	URL      string            `json:"url"`
	Filename string            `json:"filename"`
	Primary  bool              `json:"primary"`
	Size     int64             `json:"size"`
	Hashes   map[string]string `json:"hashes"` // sha1, sha512
}

type Modrinth struct {
	HTTP *http.Client
}

func NewModrinth() *Modrinth {
	return &Modrinth{HTTP: &http.Client{Timeout: time.Minute}}
}

func (m *Modrinth) get(ctx context.Context, path string, into any) error {
	return getJSON(ctx, m.HTTP, ModrinthAPI+path, nil, ErrModrinthNotFound, ErrModrinthUnavailable, into)
}

// Versions lists a project's versions for server plugins, newest first (Modrinth's order).
func (m *Modrinth) Versions(ctx context.Context, project string) ([]ModrinthVersion, error) {
	loaders := `["` + strings.Join(modrinthLoaders, `","`) + `"]`
	var versions []ModrinthVersion
	err := m.get(ctx, "/project/"+url.PathEscape(project)+"/version?loaders="+url.QueryEscape(loaders), &versions)
	return versions, err
}

// ProjectExists checks a Modrinth project exists (validate).
func (m *Modrinth) ProjectExists(ctx context.Context, project string) error {
	var out struct {
		ID string `json:"id"`
	}
	return m.get(ctx, "/project/"+url.PathEscape(project), &out)
}

// LatestModrinth is the version to document, in the shapes plan uses for a GitHub release: the
// newest release (beta and alpha versions only when the entry asks for pre-releases, or when the
// project has nothing else) that has a usable jar.
func LatestModrinth(addon TrackedAddon, versions []ModrinthVersion) (Release, Asset, string, error) {
	pick := func(stableOnly bool) (ModrinthVersion, bool) {
		for _, v := range versions {
			if !stableOnly || v.VersionType == "release" {
				return v, true
			}
		}
		return ModrinthVersion{}, false
	}
	v, ok := pick(!addon.Prereleases)
	if !ok {
		v, ok = pick(false)
	}
	if !ok {
		return Release{}, Asset{}, "", errors.New("no Modrinth version for a server platform (" + strings.Join(modrinthLoaders, ", ") + ")")
	}
	rel := Release{
		TagName:     v.VersionNumber,
		Name:        v.Name,
		HTMLURL:     "https://modrinth.com/plugin/" + addon.Modrinth + "/version/" + v.ID,
		Prerelease:  v.VersionType != "release",
		PublishedAt: v.DatePublished,
	}
	file, err := pickModrinthFile(addon, v)
	if err != nil {
		return rel, Asset{}, "", err
	}
	return rel, Asset{Name: file.Filename, Size: file.Size, DownloadURL: file.URL}, file.Hashes["sha512"], nil
}

// pickModrinthFile chooses the plugin jar of a version: the files matching the entry's asset
// pattern, or else its primary file, or else its largest .jar but -sources/-javadoc. Only files of
// the project's own versions, on Modrinth's CDN, with a sha512, are accepted.
func pickModrinthFile(addon TrackedAddon, v ModrinthVersion) (ModrinthFile, error) {
	var pattern *regexp.Regexp
	if addon.Asset != "" {
		pattern = regexp.MustCompile(addon.Asset) // checked by LoadTracked
	}
	prefix := modrinthCDN + v.ProjectID + "/versions/"
	var best *ModrinthFile
	for i := range v.Files {
		f := &v.Files[i]
		if v.ProjectID == "" || !strings.HasPrefix(f.URL, prefix) || !sha512Pattern.MatchString(f.Hashes["sha512"]) {
			continue
		}
		if pattern != nil {
			if !pattern.MatchString(f.Filename) {
				continue
			}
		} else if !strings.HasSuffix(strings.ToLower(f.Filename), ".jar") || excludedJar.MatchString(f.Filename) {
			continue
		}
		switch {
		case best == nil:
			best = f
		case pattern == nil && f.Primary != best.Primary:
			if f.Primary {
				best = f
			}
		case f.Size > best.Size:
			best = f
		}
	}
	if best == nil {
		return ModrinthFile{}, fmt.Errorf("Modrinth version %s has no jar", v.VersionNumber)
	}
	// A version may list two files of the same name, hence the same URL: the CDN then serves the last
	// one uploaded, which is listed last. Its own published sha512 is the one to check.
	for i := range v.Files {
		if f := &v.Files[i]; f.URL == best.URL && sha512Pattern.MatchString(f.Hashes["sha512"]) {
			best = f
		}
	}
	return *best, nil
}

var sha512Pattern = regexp.MustCompile(`^[0-9a-f]{128}$`)
