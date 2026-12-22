package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Catalog is deps.json: the plugins add-ons may depend on (Vault, ProtocolLib, other Skript
// add-ons...), by download link and checksum. The repository never holds their jars (their
// licences rarely allow redistributing them): they are downloaded when an add-on needs them, and
// refused if the checksum differs. The extraction containers have no network: what an add-on
// needs must be listed here.
type Catalog struct {
	Plugins []CatalogEntry   `json:"plugins"`
	byName  map[string][]int // several entries of one name: its versions, preferred first
}

type CatalogEntry struct {
	Name     string   `json:"name"`     // plugin.yml name
	Provides []string `json:"provides"` // plugin.yml provides
	URL      string   `json:"url"`
	SHA256   string   `json:"sha256"`
	// Requires are the plugins this one does not work without, though its plugin.yml does not say so.
	Requires []string `json:"requires,omitempty"`
	// Minecraft is the oldest server version this one works on, when its api-version does not tell.
	Minecraft string `json:"minecraft,omitempty"`
	// Skript is the oldest Skript version this one works on (another add-on).
	Skript string `json:"skript,omitempty"`
	// Java is the oldest Java it runs on, when some of its classes, for newer servers only, are
	// compiled for a newer one.
	Java int `json:"java,omitempty"`
	// Files are what the plugin would download when it starts (its own libraries): put in the
	// server's folder beforehand.
	Files []CatalogFile `json:"files,omitempty"`
	// Libraries are the Maven libraries it asks Paper for by code (a paper-plugin.yml loader), like
	// plugin.yml's libraries.
	Libraries []string `json:"libraries,omitempty"`
	Note      string   `json:"note,omitempty"` // where the link comes from, licence...
}

// CatalogFile is a file to put in the server's folder, checked like a dependency's jar.
type CatalogFile struct {
	Path   string `json:"path"` // plugins/<Plugin>/…
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// valid tells whether the path stays under the server's plugins folder.
func (f CatalogFile) valid() bool {
	return strings.HasPrefix(f.Path, "plugins/") && path.Clean(f.Path) == f.Path && validSource(f.URL, f.SHA256)
}

func validSource(rawURL, sum string) bool {
	u, err := url.Parse(rawURL)
	return err == nil && u.Scheme == "https" && sha256Pattern.MatchString(sum)
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// LoadCatalog reads deps.json; a missing file is an empty catalog.
func LoadCatalog(path string) (Catalog, error) {
	catalog := Catalog{byName: map[string][]int{}}
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return catalog, nil
	}
	if err != nil {
		return catalog, err
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return catalog, fmt.Errorf("%s: %w", path, err)
	}
	catalog.byName = map[string][]int{}
	for i, entry := range catalog.Plugins {
		if entry.Name == "" || !validSource(entry.URL, entry.SHA256) {
			return catalog, fmt.Errorf("%s: entry %d (%q) needs a name, an https url and a lowercase sha256", path, i, entry.Name)
		}
		for _, version := range []string{entry.Minecraft, entry.Skript} {
			if version != "" && parseVersion(version) == nil {
				return catalog, fmt.Errorf("%s: %q: invalid minecraft or skript version %q", path, entry.Name, version)
			}
		}
		for _, file := range entry.Files {
			if !file.valid() {
				return catalog, fmt.Errorf("%s: %q: the file %q needs a path under plugins/, an https url and a lowercase sha256", path, entry.Name, file.Path)
			}
		}
		for _, name := range append([]string{entry.Name}, entry.Provides...) {
			key := strings.ToLower(name)
			catalog.byName[key] = append(catalog.byName[key], i)
		}
	}
	return catalog, nil
}

// HasAny tells whether the catalog has one of these plugins.
func (c Catalog) HasAny(names []string) bool {
	for _, name := range names {
		if _, ok := c.byName[strings.ToLower(name)]; ok {
			return true
		}
	}
	return false
}

// Resolution is what a plugin gets installed next to it.
type Resolution struct {
	Jars        []string // downloaded jars to install
	Installed   []string // their plugin names
	MissingHard []string // required but absent: the plugin will not enable
	MissingSoft []string // optional and absent: some syntaxes may be missing
	UnfitHard   []string // required, but no listed version runs on the image
	UnfitSoft   []string // optional, but no listed version runs on the image
	Libraries   []string // their plugin.yml libraries
	Files       []CatalogFile
}

// Fetcher downloads a catalog entry into dir and returns the jar's path. Download checks the
// checksum.
type Fetcher func(ctx context.Context, entry CatalogEntry, dir string) (string, error)

// dependencyHosts are the hosts a dependency's download may go through: its link's own, and for a
// GitHub release or a CodeMC build, the hosts those redirect files to. The checksum is checked anyway.
func dependencyHosts(rawURL string) []string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "github.com":
		return splitList(DefaultAllowedHosts)
	case "ci.codemc.io": // its Jenkins serves the artifacts from a second host
		return []string{host, "ci-resources.codemc.io"}
	}
	return []string{host}
}

// FetchEntry is the real Fetcher: https only, from the entry's own host (and GitHub's release
// file hosts for a GitHub link), checksum required.
func FetchEntry(maxBytes int64) Fetcher {
	return func(ctx context.Context, entry CatalogEntry, dir string) (string, error) {
		path := filepath.Join(dir, safeFileName(entry.Name)+"-"+entry.SHA256[:8]+".jar")
		if _, err := os.Stat(path); err == nil {
			return path, nil // downloaded and checked for another image
		}
		sum, err := Download(ctx, entry.URL, path, dependencyHosts(entry.URL), maxBytes)
		if err != nil {
			os.Remove(path)
			return "", fail("MISSING_DEPENDENCY", "%s could not be downloaded: %v", entry.Name, err)
		}
		if sum != entry.SHA256 {
			os.Remove(path)
			return "", fail("DEPENDENCY_CHECKSUM", "%s: the downloaded jar's sha256 is %s, deps.json says %s", entry.Name, sum, entry.SHA256)
		}
		return path, nil
	}
}

// FetchFile downloads a file a plugin would fetch when it starts to dir/<its path>.
func FetchFile(ctx context.Context, file CatalogFile, dir string, maxBytes int64) error {
	target := filepath.Join(dir, filepath.FromSlash(file.Path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	sum, err := Download(ctx, file.URL, target, dependencyHosts(file.URL), maxBytes)
	if err != nil {
		return fail("MISSING_DEPENDENCY", "%s could not be downloaded: %v", file.Path, err)
	}
	if sum != file.SHA256 {
		return fail("DEPENDENCY_CHECKSUM", "%s: the downloaded file's sha256 is %s, deps.json says %s", file.Path, sum, file.SHA256)
	}
	return nil
}

// Resolve downloads what plugin needs on an image: its hard dependencies (and theirs), and its soft
// dependencies the catalog has. Of a plugin listed several times, the first version that runs on
// the image (its Java, its Minecraft) is taken. Skript itself is in every image.
func (c Catalog) Resolve(ctx context.Context, plugin PluginInfo, image Image, dir string, fetch Fetcher) (Resolution, error) {
	var res Resolution
	seen := map[string]bool{strings.ToLower(plugin.Name): true, "skript": true}
	type want struct {
		name string
		hard bool
	}
	var queue []want
	for _, d := range plugin.Depend {
		queue = append(queue, want{d, true})
	}
	for _, d := range plugin.SoftDepend {
		queue = append(queue, want{d, false})
	}
	for len(queue) > 0 {
		w := queue[0]
		queue = queue[1:]
		key := strings.ToLower(w.name)
		if seen[key] {
			continue
		}
		seen[key] = true
		if len(c.byName[key]) == 0 {
			if w.hard {
				res.MissingHard = append(res.MissingHard, w.name)
			} else {
				res.MissingSoft = append(res.MissingSoft, w.name)
			}
			continue
		}
		found, failed := false, false
		for _, index := range c.byName[key] {
			entry := c.Plugins[index]
			if (entry.Minecraft != "" && !versionAtLeast(image.Minecraft, entry.Minecraft)) ||
				(entry.Skript != "" && !versionAtLeast(image.Skript, entry.Skript)) {
				continue
			}
			path, err := fetch(ctx, entry, dir)
			if err != nil {
				if !w.hard {
					failed = true
					break
				}
				return res, err
			}
			info, err := InspectJar(path)
			if err != nil {
				return res, fail("MISSING_DEPENDENCY", "%s from deps.json is not a plugin: %v", entry.Name, err)
			}
			classVersion, _ := ClassVersion(path)
			if entry.Java != 0 {
				classVersion = entry.Java + 44
			}
			if len(Candidates(ForClassVersion([]Image{image}, classVersion), info.APIVersion)) == 0 {
				continue
			}
			found = true
			seen[strings.ToLower(entry.Name)] = true
			res.Jars = append(res.Jars, path)
			res.Installed = append(res.Installed, info.Name)
			res.Libraries = append(append(res.Libraries, info.Libraries...), entry.Libraries...)
			res.Files = append(res.Files, entry.Files...)
			// A dependency's own hard dependencies are needed for it to enable.
			for _, d := range append(info.Depend, entry.Requires...) {
				queue = append(queue, want{d, w.hard})
			}
			break
		}
		switch {
		case found:
		case failed:
			res.MissingSoft = append(res.MissingSoft, w.name+" (download failed)")
		case w.hard:
			res.UnfitHard = append(res.UnfitHard, w.name)
		default:
			res.UnfitSoft = append(res.UnfitSoft, w.name)
		}
	}
	return res, nil
}

var unsafeFileChars = regexp.MustCompile(`[^A-Za-z0-9._+-]`)

// safeFileName turns a version label or plugin name into a file name: "1.0 beta/2" →
// "1.0_beta_2". Never empty, never hidden, never "..".
func safeFileName(s string) string {
	s = unsafeFileChars.ReplaceAllString(strings.TrimSpace(s), "_")
	s = strings.TrimLeft(s, ".")
	if s == "" {
		s = "_"
	}
	if len(s) > 100 {
		s = s[:100]
	}
	return s
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}
