package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Limits on a published export: it comes from running a third-party jar, so it is untrusted, like
// a file anyone could have written. Consumers should check what they import again.
const (
	MaxSyntaxes        = 3000
	maxIDLength        = 64
	maxNameLength      = 255
	maxLines           = 200
	maxLineLength      = 4000
	maxPatternsPerItem = 100
	maxWarnings        = 50
)

// Export is the format the exporter plugin writes (extractor/exporter, SyntaxExporter.java) and
// this repository publishes, once sanitized. Fields not listed here are dropped.
type Export struct {
	Format        string       `json:"format"`
	FormatVersion int          `json:"formatVersion"`
	Language      string       `json:"language"`
	Source        ExportSource `json:"source"`
	Events        []Item       `json:"events"`
	Conditions    []Item       `json:"conditions"`
	Effects       []Item       `json:"effects"`
	Expressions   []Item       `json:"expressions"`
	Sections      []Item       `json:"sections"`
	Structures    []Item       `json:"structures"`
	Types         []Item       `json:"types"`
	Functions     []Item       `json:"functions"`
	// HiddenTypes are those the add-on does not document: only of use with Parsing, and not counted.
	HiddenTypes []HiddenType `json:"hiddenTypes,omitempty"`
	Warnings    []string     `json:"warnings"`
	Stats       ExportStats  `json:"stats"`
}

type ExportSource struct {
	Plugin           string `json:"plugin"`
	Version          string `json:"version"`
	SkriptVersion    string `json:"skriptVersion"`
	MinecraftVersion string `json:"minecraftVersion"`
}

type ExportStats struct {
	Total        int `json:"total"`
	Ambiguous    int `json:"ambiguous"`
	Undocumented int `json:"undocumented"`
}

type Item struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Documented      bool     `json:"documented"`
	Description     []string `json:"description"`
	Patterns        []string `json:"patterns"`
	Examples        []string `json:"examples"`
	Since           []string `json:"since"`
	RequiredPlugins []string `json:"requiredPlugins"`
	Keywords        []string `json:"keywords,omitempty"`
	Deprecated      bool     `json:"deprecated,omitempty"`
	ReturnType      string   `json:"returnType,omitempty"`
	Cancellable     bool     `json:"cancellable,omitempty"`
	// CodeName is the name of a type in the patterns of Parsing.
	CodeName string `json:"codeName,omitempty"`
	// Parsing is for programs that read scripts. Absent from the images of exporter-legacy.
	Parsing *Parsing `json:"parsing,omitempty"`
}

var ErrInvalidExport = errors.New("INVALID_EXPORT")

// Sanitize parses an export, rejects what is not one, and returns it cleaned and bounded, with the
// warnings about what was dropped or renamed. An add-on's ids are made unique across categories
// (a type and an expression may share one: the second gets "_<category>"), as published since the
// beginning; Skript's own stay as its documentation has them, unique per category (SanitizeSkript).
func Sanitize(raw []byte) (Export, error) {
	e, _, err := sanitizeExport(raw, false)
	return e, err
}

// SanitizeSkript is Sanitize for Skript's own export: ids only made unique per category.
func SanitizeSkript(raw []byte) (Export, error) {
	e, _, err := sanitizeExport(raw, true)
	return e, err
}

// sanitizeExport also returns, for each category, the published id of each element of the raw export
// ("" when it was dropped).
func sanitizeExport(raw []byte, perCategory bool) (Export, map[string][]string, error) {
	var e Export
	if err := json.Unmarshal(raw, &e); err != nil {
		return e, nil, fmt.Errorf("%w: %v", ErrInvalidExport, err)
	}
	if e.Format != "skmc-syntax-export" || e.FormatVersion != 1 {
		return e, nil, fmt.Errorf("%w: unsupported format %q v%d", ErrInvalidExport, e.Format, e.FormatVersion)
	}
	categories := []struct {
		name  string
		items *[]Item
	}{
		{"event", &e.Events}, {"condition", &e.Conditions}, {"effect", &e.Effects}, {"expression", &e.Expressions},
		{"section", &e.Sections}, {"structure", &e.Structures}, {"type", &e.Types}, {"function", &e.Functions},
	}
	total := 0
	for _, c := range categories {
		total += len(*c.items)
	}
	if total > MaxSyntaxes {
		return e, nil, fmt.Errorf("%w: %d syntaxes, at most %d", ErrInvalidExport, total, MaxSyntaxes)
	}

	eventRefs := map[string]string{} // "#3", as the exporter names the add-on's events → the published id
	s := sanitizer{seen: map[string]string{}, ids: map[string][]string{}, perCategory: perCategory}
	for _, c := range categories {
		*c.items = s.items(*c.items, c.name)
		if c.name == "event" {
			for i, id := range s.ids["event"] {
				eventRefs[fmt.Sprintf("#%d", i)] = id
			}
		}
		for i := range *c.items {
			item := &(*c.items)[i]
			item.Parsing = item.Parsing.sanitized(eventRefs)
		}
	}
	e.HiddenTypes = sanitizedHiddenTypes(e.HiddenTypes)
	e.Language = "en"
	e.Source = ExportSource{
		Plugin:           clean(e.Source.Plugin, 128),
		Version:          clean(e.Source.Version, 128),
		SkriptVersion:    clean(e.Source.SkriptVersion, 32),
		MinecraftVersion: clean(e.Source.MinecraftVersion, 32),
	}
	e.Warnings = append(lines(e.Warnings, maxWarnings), s.warnings...)
	e.Stats.Total = 0
	for _, c := range categories {
		e.Stats.Total += len(*c.items)
	}
	return e, s.ids, nil
}

type sanitizer struct {
	seen map[string]string // id (per category: category + id) → category
	// perCategory: ids need only be unique within their category.
	perCategory bool
	ids         map[string][]string // category → the final ids, in the order of the raw export
	warnings    []string
}

// untranslatedType is how Skript calls a type to which its add-on gave no name: the key of the missing
// translation, "types.bungeeplayer".
var untranslatedType = regexp.MustCompile(`(^|[^\w.])types\.([a-zA-Z])`)

// readableType only leaves the code name of such types: "%types.bungeeplayer%" becomes "%bungeeplayer%".
func readableType(text string) string {
	return untranslatedType.ReplaceAllString(text, "$1$2")
}

func readableTypes(patterns []string) []string {
	out := make([]string, len(patterns))
	for i, pattern := range patterns {
		out[i] = readableType(pattern)
	}
	return out
}

func (s *sanitizer) items(items []Item, category string) []Item {
	out := []Item{}
	for _, item := range items {
		id := clean(item.ID, 1000)
		patterns := readableTypes(lines(item.Patterns, maxPatternsPerItem))
		if id == "" || len(patterns) == 0 {
			s.warnings = append(s.warnings, fmt.Sprintf("Dropped an element of category %s without id or pattern (%q).", category, clean(item.Name, 100)))
			s.ids[category] = append(s.ids[category], "")
			continue
		}
		id = fitID(id)
		key := func(id string) string {
			if s.perCategory {
				return category + "\x00" + id
			}
			return id
		}
		// Skript only keeps ids unique per category.
		if other, taken := s.seen[key(id)]; taken {
			renamed := fitID(id + "_" + category)
			for n := 2; s.seen[key(renamed)] != ""; n++ {
				renamed = fitID(fmt.Sprintf("%s_%s_%d", id, category, n))
			}
			if other == category {
				s.warnings = append(s.warnings, fmt.Sprintf("The id %q is used by several elements of category %s: this one is renamed %q.", id, category, renamed))
			} else {
				s.warnings = append(s.warnings, fmt.Sprintf("The id %q is used in categories %s and %s: the %s one is renamed %q.", id, other, category, category, renamed))
			}
			id = renamed
		}
		s.seen[key(id)] = category
		s.ids[category] = append(s.ids[category], id)
		name := clean(item.Name, maxNameLength)
		if name == "" {
			name = id
		}
		out = append(out, Item{
			ID:              id,
			Name:            name,
			Documented:      item.Documented,
			Description:     lines(item.Description, maxLines),
			Patterns:        patterns,
			Examples:        lines(item.Examples, maxLines),
			Since:           lines(item.Since, 20),
			RequiredPlugins: lines(item.RequiredPlugins, 20),
			Keywords:        lines(item.Keywords, 50),
			Deprecated:      item.Deprecated,
			ReturnType:      readableType(clean(item.ReturnType, 128)),
			Cancellable:     item.Cancellable,
			CodeName:        clean(item.CodeName, 128),
			Parsing:         item.Parsing,
		})
	}
	return out
}

// fitID keeps an id within 64 bytes (a common database column size), unique thanks to a hash of
// the full id.
func fitID(id string) string {
	if len(id) <= maxIDLength {
		return id
	}
	sum := sha256.Sum256([]byte(id))
	suffix := "~" + hex.EncodeToString(sum[:4])
	cut := id[:maxIDLength-len(suffix)]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return cut + suffix
}

func lines(values []string, max int) []string {
	out := []string{}
	for _, v := range values {
		if len(out) >= max {
			break
		}
		if v = clean(v, maxLineLength); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// clean drops invalid UTF-8 and control characters (tabs and newlines kept: examples are indented
// code) and bounds the length.
func clean(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(s, " \n")
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return s
}
