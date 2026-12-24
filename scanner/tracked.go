package main

import (
	"fmt"
	"regexp"
	"strings"
)

// TrackedAddon is an entry of addons.json: a GitHub repository whose latest release gets its
// syntaxes generated, or, when the entry names its Modrinth project, the latest version published
// there. Added and removed by pull request.
type TrackedAddon struct {
	Slug        string `json:"slug"`                  // folder under addons/, and the key consumers match on
	Name        string `json:"name"`                  // display name
	Repo        string `json:"repo"`                  // owner/name on github.com; empty when only on Modrinth
	Modrinth    string `json:"modrinth,omitempty"`    // Modrinth project slug: versions come from there
	Asset       string `json:"asset,omitempty"`       // regexp picking the jar when a release has several
	Prereleases bool   `json:"prereleases,omitempty"` // also document pre-releases
	// Requires are the plugins the add-on does not enable without, though its plugin.yml does not
	// say so (or calls them optional): names of deps.json.
	Requires []string `json:"requires,omitempty"`
}

type TrackedFile struct {
	Addons []TrackedAddon `json:"addons"`
}

var repoPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}/[A-Za-z0-9_.-]{1,100}$`)

// LoadTracked reads and checks addons.json: valid slugs and repositories, no slug twice, asset
// patterns that compile.
func LoadTracked(path string) ([]TrackedAddon, error) {
	var file TrackedFile
	if err := readJSON(path, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	var problems []string
	for i, a := range file.Addons {
		where := fmt.Sprintf("entry %d (%q)", i, a.Slug)
		if !slugPattern.MatchString(a.Slug) {
			problems = append(problems, where+": slug must be lowercase letters, digits and dashes")
		}
		if isSkript(a.Slug) {
			problems = append(problems, where+": \"skript\" is Skript's own generation, made from extractor/images.json")
		}
		if seen[a.Slug] {
			problems = append(problems, where+": slug listed twice")
		}
		seen[a.Slug] = true
		if strings.TrimSpace(a.Name) == "" {
			problems = append(problems, where+": name is empty")
		}
		// Without a repository, the versions come from Modrinth alone.
		if !repoPattern.MatchString(a.Repo) && (a.Repo != "" || a.Modrinth == "") {
			problems = append(problems, where+": repo must be owner/name (or empty, with modrinth)")
		}
		if a.Modrinth != "" && !modrinthSlugPattern.MatchString(a.Modrinth) {
			problems = append(problems, where+": invalid Modrinth project slug")
		}
		if a.Asset != "" {
			if _, err := regexp.Compile(a.Asset); err != nil {
				problems = append(problems, where+": invalid asset pattern: "+err.Error())
			}
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s:\n  %s", path, strings.Join(problems, "\n  "))
	}
	return file.Addons, nil
}

// Source names where the entry's versions come from, for messages.
func (a TrackedAddon) Source() string {
	if a.Modrinth != "" {
		return "modrinth:" + a.Modrinth
	}
	return a.Repo
}
