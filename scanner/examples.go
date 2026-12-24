package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

const maxExamplesBytes = 4 << 20

// ExampleChecks says what Skript and the add-on itself make of the examples of a generation's syntaxes
// (addons/<slug>/<generation>.examples.json). They were parsed on the extraction server, never run:
// accepted means without any error, not that the example does what it says.
type ExampleChecks struct {
	FormatVersion int            `json:"formatVersion"`
	Addon         string         `json:"addon"`
	Generation    string         `json:"generation"`
	Skript        string         `json:"skript"`
	Minecraft     string         `json:"minecraft"`
	Results       []ExampleCheck `json:"results"` // one per syntax that has examples
}

type ExampleCheck struct {
	Category string `json:"category"` // event, condition, effect, expression, section, structure, type, function
	ID       string `json:"id"`
	Status   string `json:"status"`
	// Context is the event an extract was put in. Empty for a whole script.
	Context string `json:"context,omitempty"`
	// Error is the first one of the best try. Empty when accepted.
	Error string `json:"error,omitempty"`
}

// ExampleSummary is the counts of a check, in the generation's entry.
type ExampleSummary struct {
	Accepted int `json:"accepted"`
	Refused  int `json:"refused"`
	// Unconfirmed: refused where it was tried, but not all the add-on's events could be.
	Unconfirmed int `json:"unconfirmed"`
	Untested    int `json:"untested"`
}

// SanitizeExamples reads what the exporter wrote (ExampleChecker.java), as untrusted as the export: a
// result must be about a syntax of the export that has examples, once, and gets the id this syntax is
// published with.
func SanitizeExamples(raw []byte, export Export, ids map[string][]string) (ExampleChecks, *ExampleSummary, error) {
	checks := ExampleChecks{FormatVersion: FormatVersion, Results: []ExampleCheck{}}
	var report struct {
		Format        string `json:"format"`
		FormatVersion int    `json:"formatVersion"`
		Results       []struct {
			Category string `json:"category"`
			Index    int    `json:"index"`
			Status   string `json:"status"`
			Context  string `json:"context"`
			Error    string `json:"error"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		return checks, nil, err
	}
	if report.Format != "skmc-example-check" || report.FormatVersion != 1 {
		return checks, nil, fmt.Errorf("unsupported format %q v%d", report.Format, report.FormatVersion)
	}
	left := map[string]bool{}
	for _, category := range exportCategories(export) {
		for _, item := range category.items {
			left[category.name+"\x00"+item.ID] = len(item.Examples) > 0
		}
	}
	summary := &ExampleSummary{}
	for _, result := range report.Results {
		category := strings.TrimSuffix(result.Category, "s")
		published := ids[category]
		if result.Index < 0 || result.Index >= len(published) {
			continue
		}
		check := ExampleCheck{Category: category, ID: published[result.Index], Status: result.Status}
		if key := category + "\x00" + check.ID; !left[key] {
			continue
		}
		switch check.Status {
		case "accepted":
			summary.Accepted++
		case "refused":
			summary.Refused++
		case "unconfirmed":
			summary.Unconfirmed++
		case "untested":
			summary.Untested++
		default:
			continue
		}
		left[category+"\x00"+check.ID] = false
		check.Context = clean(result.Context, 200)
		if check.Status != "accepted" {
			check.Error = clean(result.Error, 500)
		}
		checks.Results = append(checks.Results, check)
	}
	return checks, summary, nil
}

// writeExamples publishes the example check of a successful generation next to its export. Nothing is
// written when there is none: older exporters (exporter-legacy) do not check examples.
func writeExamples(folder, resultDir, slug string, gen *Generation, export Export, ids map[string][]string) error {
	raw, err := readLimited(filepath.Join(resultDir, "examples.json"), maxExamplesBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	checks, summary, err := SanitizeExamples(raw, export, ids)
	if err != nil {
		return err
	}
	if len(checks.Results) == 0 {
		return nil
	}
	checks.Addon, checks.Generation, checks.Skript, checks.Minecraft = slug, gen.ID, gen.Skript, gen.Minecraft
	file := gen.ID + ".examples.json"
	if err := writeJSON(filepath.Join(folder, file), checks); err != nil {
		return err
	}
	gen.Examples, gen.ExampleSummary = file, summary
	return nil
}
