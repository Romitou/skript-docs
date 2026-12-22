package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Exclusion is an entry of excluded.json: an add-on looked at and left out of addons.json, with the
// reason and what shows it.
type Exclusion struct {
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Repo   string `json:"repo"`
	Reason string `json:"reason"` // a key of exclusionReasons
	Detail string `json:"detail"`
	// ErrorCode is the failure met (README § Codes d'erreur), NO_RELEASE when there is no jar to try.
	ErrorCode string `json:"errorCode"`
	Date      string `json:"date"`     // when it was decided, 2026-12-22
	Evidence  string `json:"evidence"` // extract of the server's log, or link
}

type ExclusionFile struct {
	Excluded []Exclusion `json:"excluded"`
}

// exclusionReasons are the only grounds to leave an add-on out, with their label in the README.
var exclusionReasons = map[string]string{
	"not-an-addon":           "n'enregistre aucune syntaxe Skript",
	"no-public-jar":          "aucun jar publié",
	"unavailable-dependency": "dépend d'un plugin payant ou introuvable",
	"incompatible":           "abandonné ou défectueux, incompatible avec toutes les images",
	"needs-service":          "exige un service réseau au démarrage",
	"author-request":         "retiré à la demande de l'auteur",
}

// LoadExcluded reads and checks excluded.json (absent: nothing excluded). An add-on is either
// tracked or excluded, never both.
func LoadExcluded(path string, tracked []TrackedAddon) ([]Exclusion, error) {
	var file ExclusionFile
	if err := readJSON(path, &file); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	seen := map[string]bool{}
	for _, a := range tracked {
		seen[a.Slug] = true
	}
	var problems []string
	for i, e := range file.Excluded {
		problem := func(text string) {
			problems = append(problems, fmt.Sprintf("entry %d (%q): %s", i, e.Slug, text))
		}
		if !slugPattern.MatchString(e.Slug) {
			problem("invalid slug")
		}
		if seen[e.Slug] {
			problem("slug listed twice, or also in addons.json")
		}
		seen[e.Slug] = true
		if !repoPattern.MatchString(e.Repo) {
			problem("repo must be owner/name")
		}
		if exclusionReasons[e.Reason] == "" {
			problem(fmt.Sprintf("unknown reason %q", e.Reason))
		}
		if !errorCodePattern.MatchString(e.ErrorCode) {
			problem("invalid errorCode")
		}
		if _, err := time.Parse(time.DateOnly, e.Date); err != nil {
			problem("date must be YYYY-MM-DD")
		}
		if strings.TrimSpace(e.Name) == "" || strings.TrimSpace(e.Detail) == "" || strings.TrimSpace(e.Evidence) == "" {
			problem("name, detail and evidence are required")
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s:\n  %s", path, strings.Join(problems, "\n  "))
	}
	return file.Excluded, nil
}

// Coverage is coverage.json: how many add-ons are documented, and why the others are not.
type Coverage struct {
	FormatVersion int            `json:"formatVersion"`
	Date          string         `json:"date"` // of the newest generation or exclusion counted
	Tracked       int            `json:"tracked"`
	Documented    int            `json:"documented"` // last generation succeeded
	Syntaxes      int            `json:"syntaxes"`   // of the documented add-ons
	Pending       []PendingAddon `json:"pending"`    // tracked, not documented (yet)
	Excluded      int            `json:"excluded"`
	ByReason      map[string]int `json:"excludedByReason"`
}

type PendingAddon struct {
	Slug      string `json:"slug"`
	ErrorCode string `json:"errorCode,omitempty"` // empty: never generated
}

// MakeCoverage counts from the published generations.
func MakeCoverage(data string, tracked []TrackedAddon, excluded []Exclusion) (Coverage, error) {
	c := Coverage{FormatVersion: FormatVersion, Tracked: len(tracked), Pending: []PendingAddon{},
		Excluded: len(excluded), ByReason: map[string]int{}}
	for _, a := range tracked {
		var index AddonIndex
		err := readJSON(filepath.Join(addonDir(data, a.Slug), "index.json"), &index)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return c, fmt.Errorf("%s: %w", a.Slug, err)
		}
		if len(index.Generations) == 0 {
			c.Pending = append(c.Pending, PendingAddon{Slug: a.Slug})
			continue
		}
		last := index.Generations[0]
		c.Date = max(c.Date, last.GeneratedAt.UTC().Format(time.DateOnly))
		if last.Status != "succeeded" || last.SyntaxCount == 0 {
			c.Pending = append(c.Pending, PendingAddon{Slug: a.Slug, ErrorCode: last.ErrorCode})
			continue
		}
		c.Documented++
		c.Syntaxes += last.SyntaxCount
	}
	for _, e := range excluded {
		c.ByReason[e.Reason]++
		c.Date = max(c.Date, e.Date)
	}
	return c, nil
}

// Markdown is the README's table.
func (c Coverage) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Au %s :\n\n| | |\n|---|---|\n", c.Date)
	fmt.Fprintf(&b, "| Add-ons suivis (`addons.json`) | %d |\n", c.Tracked)
	fmt.Fprintf(&b, "| Documentés | %d |\n", c.Documented)
	fmt.Fprintf(&b, "| En attente ou en échec | %d |\n", len(c.Pending))
	fmt.Fprintf(&b, "| Syntaxes publiées | %d |\n", c.Syntaxes)
	fmt.Fprintf(&b, "| Exclus (`excluded.json`) | %d |\n", c.Excluded)
	reasons := make([]string, 0, len(c.ByReason))
	for reason := range c.ByReason {
		reasons = append(reasons, reason)
	}
	sort.Slice(reasons, func(i, j int) bool {
		if a, b := c.ByReason[reasons[i]], c.ByReason[reasons[j]]; a != b {
			return a > b
		}
		return reasons[i] < reasons[j]
	})
	for _, reason := range reasons {
		fmt.Fprintf(&b, "| — %s (`%s`) | %d |\n", exclusionReasons[reason], reason, c.ByReason[reason])
	}
	return b.String()
}

var coverageSection = regexp.MustCompile(`(?s)(<!-- coverage:start[^>]*-->\n).*?(<!-- coverage:end -->)`)

// WriteCoverage writes coverage.json and the README's section, between its two markers.
func WriteCoverage(data string, c Coverage) error {
	if err := writeJSON(filepath.Join(data, "coverage.json"), c); err != nil {
		return err
	}
	path := filepath.Join(data, "README.md")
	readme, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	parts := coverageSection.FindSubmatchIndex(readme)
	if parts == nil {
		return fmt.Errorf("%s: no coverage:start / coverage:end markers", path)
	}
	updated := append([]byte{}, readme[:parts[3]]...)
	updated = append(updated, "\n"+c.Markdown()+"\n"...)
	updated = append(updated, readme[parts[4]:]...)
	if bytes.Equal(updated, readme) {
		return nil
	}
	return os.WriteFile(path, updated, 0o644)
}
