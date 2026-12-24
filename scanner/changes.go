package main

import (
	"fmt"
	"path/filepath"
	"slices"
)

// Changes is a generation's changelog (addons/<slug>/<generation>.changes.json): what changed
// since the add-on's previous successful generation. Syntaxes are matched on their category and
// id; an id that moves to another category is removed from one and added to the other.
type Changes struct {
	FormatVersion int          `json:"formatVersion"`
	Addon         string       `json:"addon"`
	Generation    string       `json:"generation"`
	Previous      string       `json:"previous,omitempty"` // empty: the first successful generation
	Added         []ChangeRef  `json:"added"`
	Removed       []ChangeRef  `json:"removed"`
	Changed       []ChangedRef `json:"changed"`
	Unchanged     int          `json:"unchanged"`
}

type ChangeRef struct {
	Category string `json:"category"` // event, condition, effect, expression, section, structure, type, function
	ID       string `json:"id"`
	Name     string `json:"name"`
}

type ChangedRef struct {
	ChangeRef
	Fields []string `json:"fields"` // the export fields that differ: patterns, description...
}

// ChangeSummary is a changelog's counts, in the generation's entry.
type ChangeSummary struct {
	Previous  string `json:"previous,omitempty"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Changed   int    `json:"changed"`
	Unchanged int    `json:"unchanged"`
}

func (c Changes) Summary() *ChangeSummary {
	return &ChangeSummary{Previous: c.Previous, Added: len(c.Added), Removed: len(c.Removed), Changed: len(c.Changed), Unchanged: c.Unchanged}
}

// exportCategories lists an export's syntaxes by category, in a fixed order.
func exportCategories(e Export) []struct {
	name  string
	items []Item
} {
	return []struct {
		name  string
		items []Item
	}{
		{"event", e.Events}, {"condition", e.Conditions}, {"effect", e.Effects}, {"expression", e.Expressions},
		{"section", e.Sections}, {"structure", e.Structures}, {"type", e.Types}, {"function", e.Functions},
	}
}

// Diff compares two exports of an add-on (previous may be nil: everything is added).
func Diff(previous *Export, current Export) Changes {
	changes := Changes{FormatVersion: FormatVersion, Added: []ChangeRef{}, Removed: []ChangeRef{}, Changed: []ChangedRef{}}
	before := map[string]Item{}
	if previous != nil {
		for _, c := range exportCategories(*previous) {
			for _, item := range c.items {
				before[c.name+"\x00"+item.ID] = item
			}
		}
	}
	seen := map[string]bool{}
	for _, c := range exportCategories(current) {
		for _, item := range c.items {
			key := c.name + "\x00" + item.ID
			seen[key] = true
			ref := ChangeRef{Category: c.name, ID: item.ID, Name: item.Name}
			old, existed := before[key]
			switch {
			case !existed:
				changes.Added = append(changes.Added, ref)
			case len(changedFields(old, item)) > 0:
				changes.Changed = append(changes.Changed, ChangedRef{ChangeRef: ref, Fields: changedFields(old, item)})
			default:
				changes.Unchanged++
			}
		}
	}
	if previous != nil {
		for _, c := range exportCategories(*previous) {
			for _, item := range c.items {
				if !seen[c.name+"\x00"+item.ID] {
					changes.Removed = append(changes.Removed, ChangeRef{Category: c.name, ID: item.ID, Name: item.Name})
				}
			}
		}
	}
	return changes
}

// changedFields names the fields of a syntax that differ between two exports. Parsing is not one of them: it
// follows from the patterns and from what the exporter can find out, and is no news for a reader. Nor are the
// names of untranslated types, which old exports did not clean.
func changedFields(a, b Item) []string {
	var fields []string
	add := func(name string, differs bool) {
		if differs {
			fields = append(fields, name)
		}
	}
	add("name", a.Name != b.Name)
	add("documented", a.Documented != b.Documented)
	add("description", !slices.Equal(a.Description, b.Description))
	add("patterns", !slices.Equal(readableTypes(a.Patterns), readableTypes(b.Patterns)))
	add("examples", !slices.Equal(a.Examples, b.Examples))
	add("since", !slices.Equal(a.Since, b.Since))
	add("requiredPlugins", !slices.Equal(a.RequiredPlugins, b.RequiredPlugins))
	add("keywords", !slices.Equal(a.Keywords, b.Keywords))
	add("deprecated", a.Deprecated != b.Deprecated)
	add("returnType", readableType(a.ReturnType) != readableType(b.ReturnType))
	add("cancellable", a.Cancellable != b.Cancellable)
	return fields
}

// changesFile is the changelog's file name, next to the export.
func changesFile(generation string) string {
	return generation + ".changes.json"
}

// writeChanges computes a successful generation's changelog against previous (the add-on's
// previous successful generation, nil for the first), writes it, and records it in gen.
func writeChanges(folder, slug string, gen *Generation, export Export, previous *Generation) error {
	var before *Export
	if previous != nil {
		var e Export
		if err := readJSON(filepath.Join(folder, previous.File), &e); err != nil {
			return fmt.Errorf("%s: previous generation %s: %w", slug, previous.ID, err)
		}
		before = &e
	}
	changes := Diff(before, export)
	changes.Addon, changes.Generation = slug, gen.ID
	if previous != nil {
		changes.Previous = previous.ID
	}
	gen.Changes = changesFile(gen.ID)
	gen.ChangeSummary = changes.Summary()
	return writeJSON(filepath.Join(folder, gen.Changes), changes)
}

// BackfillChanges writes the changelogs the successful generations published before changelogs
// existed lack (scanner changes). Returns how many it wrote.
func BackfillChanges(data string) (int, error) {
	paths, _ := filepath.Glob(filepath.Join(data, "addons", "*", "index.json"))
	slices.Sort(paths)
	written := 0
	for _, path := range paths {
		var index AddonIndex
		if err := readJSON(path, &index); err != nil {
			return written, fmt.Errorf("%s: %w", path, err)
		}
		folder := filepath.Dir(path)
		updated := false
		// Oldest first: each successful generation against the one before it.
		var previous *Generation
		for i := len(index.Generations) - 1; i >= 0; i-- {
			gen := &index.Generations[i]
			if gen.Status != "succeeded" {
				continue
			}
			if gen.Changes == "" {
				var export Export
				if err := readJSON(filepath.Join(folder, gen.File), &export); err != nil {
					return written, fmt.Errorf("%s %s: %w", index.Slug, gen.ID, err)
				}
				if err := writeChanges(folder, index.Slug, gen, export, previous); err != nil {
					return written, err
				}
				written++
				updated = true
			}
			previous = gen
		}
		if updated {
			if err := writeJSON(path, index); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}
