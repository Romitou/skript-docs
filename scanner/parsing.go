package main

import "strings"

const (
	maxEventValues = 1000
	maxOnlyIn      = 1000
	maxChangeTypes = 50
	maxHiddenTypes = 1000
)

// Parsing is what a parser needs to know of a syntax without having the add-on (SyntaxProbe.java). Types are
// code names here ("offlineplayer", "offlineplayers" for several values). A missing field means unknown.
type Parsing struct {
	// Patterns are those the add-on registered: with code names, optional types ("-") and parse marks.
	Patterns []ParsingPattern `json:"patterns,omitempty"`
	// Body is "required" for a section, "optional" for one that also works without anything under it.
	Body string `json:"body,omitempty"`
	// Returns is the type of an expression.
	Returns string `json:"returns,omitempty"`
	// Changers are the ways an expression can be changed (set, add, remove, reset...), with the types each one takes.
	Changers map[string][]string `json:"changers,omitzero"`
	// OnlyIn lists the events a syntax works in, when it does not work everywhere: ids of this add-on's events,
	// "skript:<id>" for Skript's, "skript:#command", "skript:#function", and "skript:#section" for under a section of this
	// add-on.
	OnlyIn []string `json:"onlyIn,omitempty"`
	// Values are the types x for which "event-x" exists in an event.
	Values []string `json:"values,omitzero"`
	// For a type: whether a value of it can be written as such in a script, the types that can be given instead
	// of it, and those it can be given instead of.
	Literals *bool `json:"literals,omitempty"`
	// Constants are all the values of a type that has a fixed list of them, as written in a script.
	Constants []string `json:"constants,omitempty"`
	// Events are those of Skript in which "event-x" exists for a type x, as in OnlyIn.
	Events []string `json:"events,omitzero"`
	From   []string `json:"from,omitzero"`
	To     []string `json:"to,omitzero"`
}

// HiddenType is a type that has no documentation.
type HiddenType struct {
	CodeName string   `json:"codeName"`
	Parsing  *Parsing `json:"parsing,omitempty"`
}

func sanitizedHiddenTypes(types []HiddenType) []HiddenType {
	var out []HiddenType
	for _, t := range types {
		if name := clean(t.CodeName, 128); name != "" && len(out) < maxHiddenTypes {
			out = append(out, HiddenType{CodeName: name, Parsing: t.Parsing.sanitized(nil)})
		}
	}
	return out
}

type ParsingPattern struct {
	Pattern string `json:"pattern"`
	// Single is whether the expression gives a single value, when it is given single ones.
	Single *bool `json:"single,omitempty"`
	// Declared is whether it only accepts, for its regular expressions (or its texts when it has none), names
	// that a structure of the add-on declares.
	Declared bool `json:"declared,omitempty"`
}

var changeModes = map[string]bool{"set": true, "add": true, "remove": true, "remove_all": true, "delete": true, "reset": true}

func (p *Parsing) sanitized(eventRefs map[string]string) *Parsing {
	if p == nil {
		return nil
	}
	out := &Parsing{Returns: clean(p.Returns, 128), Literals: p.Literals}
	for _, pattern := range p.Patterns {
		if text := clean(pattern.Pattern, maxLineLength); text != "" && len(out.Patterns) < maxPatternsPerItem {
			out.Patterns = append(out.Patterns, ParsingPattern{Pattern: text, Single: pattern.Single, Declared: pattern.Declared})
		}
	}
	if p.Body == "required" || p.Body == "optional" {
		out.Body = p.Body
	}
	if p.Changers != nil {
		out.Changers = map[string][]string{}
		for mode, types := range p.Changers {
			if changeModes[mode] {
				out.Changers[mode] = lines(types, maxChangeTypes)
			}
		}
	}
	if p.Values != nil {
		out.Values = lines(p.Values, maxEventValues)
	}
	if p.From != nil {
		out.From = lines(p.From, maxEventValues)
	}
	if p.To != nil {
		out.To = lines(p.To, maxEventValues)
	}
	out.Constants = lines(p.Constants, maxEventValues)
	if p.Events != nil {
		out.Events = lines(p.Events, maxOnlyIn)
	}
	for _, id := range p.OnlyIn {
		if len(out.OnlyIn) == maxOnlyIn {
			break
		}
		if strings.HasPrefix(id, "#") {
			id = eventRefs[id]
		} else if !strings.HasPrefix(id, "skript:") {
			continue
		}
		if id = clean(id, 128); id != "" {
			out.OnlyIn = append(out.OnlyIn, id)
		}
	}
	return out
}
