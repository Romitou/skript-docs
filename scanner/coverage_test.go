package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCoverage(t *testing.T) {
	data := t.TempDir()
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	write := func(slug string, generations ...Generation) {
		if err := os.MkdirAll(addonDir(data, slug), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := writeJSON(filepath.Join(addonDir(data, slug), "index.json"), AddonIndex{Slug: slug, Generations: generations}); err != nil {
			t.Fatal(err)
		}
	}
	ok := Generation{Status: "succeeded", SyntaxCount: 12, GeneratedAt: at}
	write("good", ok, Generation{Status: "failed", GeneratedAt: at})
	// Documented once, but its last release is not: pending.
	write("broken", Generation{Status: "failed", ErrorCode: "TIMEOUT", GeneratedAt: at}, ok)
	tracked := []TrackedAddon{{Slug: "good"}, {Slug: "broken"}, {Slug: "new"}}
	excluded := []Exclusion{{Slug: "a", Reason: "no-public-jar", Date: "2026-12-22"}, {Slug: "b", Reason: "no-public-jar", Date: "2026-12-21"}, {Slug: "c", Reason: "incompatible", Date: "2026-12-21"}}

	c, err := MakeCoverage(data, tracked, excluded)
	if err != nil {
		t.Fatal(err)
	}
	if c.Tracked != 3 || c.Documented != 1 || c.Syntaxes != 12 || c.Excluded != 3 || c.ByReason["no-public-jar"] != 2 || c.Date != "2026-12-22" {
		t.Errorf("coverage: %+v", c)
	}
	if len(c.Pending) != 2 || c.Pending[0] != (PendingAddon{"broken", "TIMEOUT"}) || c.Pending[1] != (PendingAddon{"new", ""}) {
		t.Errorf("pending: %+v", c.Pending)
	}

	readme := filepath.Join(data, "README.md")
	if err := WriteCoverage(data, c); err == nil {
		t.Error("a missing README must be an error")
	}
	_ = os.WriteFile(readme, []byte("# x\n<!-- coverage:start (generated) -->\nold\n<!-- coverage:end -->\nafter\n"), 0o644)
	for range 2 { // the second time changes nothing
		if err := WriteCoverage(data, c); err != nil {
			t.Fatal(err)
		}
	}
	raw, _ := os.ReadFile(readme)
	text := string(raw)
	if strings.Contains(text, "old") || !strings.HasPrefix(text, "# x\n") || !strings.HasSuffix(text, "<!-- coverage:end -->\nafter\n") ||
		!strings.Contains(text, "| Documentés | 1 |") || strings.Count(text, "coverage:start") != 1 ||
		strings.Index(text, "no-public-jar") > strings.Index(text, "`incompatible`") {
		t.Errorf("README:\n%s", text)
	}
}

func TestLoadExcluded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "excluded.json")
	if got, err := LoadExcluded(path, nil); err != nil || got != nil {
		t.Errorf("no file: %v, %v", got, err)
	}
	valid := `{"slug":"a","name":"A","repo":"o/a","reason":"no-public-jar","detail":"d","errorCode":"NO_RELEASE","date":"2026-12-22","evidence":"https://github.com/o/a/releases"}`
	load := func(entries string, tracked ...TrackedAddon) error {
		_ = os.WriteFile(path, []byte(`{"excluded":[`+entries+`]}`), 0o644)
		_, err := LoadExcluded(path, tracked)
		return err
	}
	if err := load(valid); err != nil {
		t.Error(err)
	}
	if load(valid, TrackedAddon{Slug: "a"}) == nil {
		t.Error("an add-on both tracked and excluded")
	}
	for name, bad := range map[string]string{
		"twice":          valid + "," + valid,
		"unknown reason": strings.Replace(valid, "no-public-jar", "boring", 1),
		"no evidence":    strings.Replace(valid, "https://github.com/o/a/releases", " ", 1),
		"not a date":     strings.Replace(valid, "2026-12-22", "22/12/2026", 1),
		"no error code":  strings.Replace(valid, "NO_RELEASE", "", 1),
		"invalid repo":   strings.Replace(valid, "o/a\"", "a\"", 1),
	} {
		if load(bad) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
