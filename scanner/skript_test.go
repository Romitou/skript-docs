package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPlanSkript(t *testing.T) {
	images := []Image{
		{Minecraft: "1.21.11", Skript: "2.17.1", Ref: "r:1.21.11-skript2.17.1"},
		{Minecraft: "26.3", Skript: "2.17.1", Ref: "r:26.3-skript2.17.1"},
		{Minecraft: "1.20.6", Skript: "2.11.2", Ref: "r:1.20.6-skript2.11.2", Fallback: true},
	}
	if image, ok := skriptImage(images); !ok || image.Minecraft != "26.3" {
		t.Fatalf("Skript runs on the newest main image, got %+v", image)
	}
	// GitHub is only asked for Skript's release (no add-on is tracked).
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/SkriptLang/Skript/releases" {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		json.NewEncoder(w).Encode([]Release{{TagName: "2.17.1", Name: "Skript 2.17.1 (patch)", HTMLURL: "https://github.com/SkriptLang/Skript/releases/tag/2.17.1",
			PublishedAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC)}})
	}))
	defer github.Close()
	previous := GitHubAPI
	GitHubAPI = github.URL
	defer func() { GitHubAPI = previous }()

	data := t.TempDir()
	plan := func(opts PlanOptions) Plan {
		t.Helper()
		opts.Data, opts.Images, opts.Toolchain = data, images, "t"
		p, err := MakePlan(context.Background(), &GitHub{HTTP: http.DefaultClient}, &Modrinth{HTTP: http.DefaultClient}, nil, opts)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := plan(PlanOptions{})
	if len(p.Jobs) != 1 || p.Jobs[0].AddonSlug != "skript" || p.Jobs[0].Release.Tag != "2.17.1" ||
		p.Jobs[0].JarURL != "https://repo.skriptlang.org/releases/com/github/SkriptLang/Skript/2.17.1/Skript-2.17.1.jar" ||
		p.Jobs[0].Reason != "first generation" || p.Jobs[0].Release.Name != "Skript 2.17.1 (patch)" || p.Jobs[0].Release.PublishedAt.Day() != 2 {
		t.Fatalf("first plan: %+v", p.Jobs)
	}
	// Generated with these images: nothing to do until a new Skript version or new images.
	job := p.Jobs[0]
	writeJSON(filepath.Join(addonDir(data, "skript"), "index.json"), AddonIndex{Slug: "skript", Generations: []Generation{{
		Release: ReleaseInfo{Tag: job.Release.Tag}, JarURL: job.JarURL, Status: "succeeded", Toolchain: "t"}}})
	if p := plan(PlanOptions{}); len(p.Jobs) != 0 {
		t.Errorf("nothing changed: %+v", p.Jobs)
	}
	if p := plan(PlanOptions{Only: "skript", Force: true}); len(p.Jobs) != 1 || p.Jobs[0].Reason != "forced" {
		t.Errorf("--addon skript --force: %+v", p.Jobs)
	}
	images[0].Skript, images[1].Skript = "2.18.0", "2.18.0"
	if p := plan(PlanOptions{}); len(p.Jobs) != 1 || p.Jobs[0].Release.Tag != "2.18.0" || p.Jobs[0].Reason != "new release" {
		t.Errorf("new Skript version: %+v", p.Jobs)
	}

	// No image for the planned version (images.json changed since): a clear failure, nothing run.
	var result Result
	if _, _, err := extractSkript(context.Background(), Config{}, images, job, &result); !isFailure(err, "NO_COMPATIBLE_IMAGE") {
		t.Errorf("expected NO_COMPATIBLE_IMAGE, got %v", err)
	}
}

func TestTrackedRefusesSkript(t *testing.T) {
	path := filepath.Join(t.TempDir(), "addons.json")
	os.WriteFile(path, []byte(`{"addons":[{"slug":"skript","name":"Skript","repo":"SkriptLang/Skript"}]}`), 0o644)
	if _, err := LoadTracked(path); err == nil || !strings.Contains(err.Error(), "images.json") {
		t.Errorf("addons.json may not list skript, got %v", err)
	}
}

func TestRootIndexTracksSkript(t *testing.T) {
	data := t.TempDir()
	writeJSON(filepath.Join(addonDir(data, "skript"), "index.json"), AddonIndex{Slug: "skript", Name: "Skript"})
	if err := writeRootIndex(data, nil); err != nil {
		t.Fatal(err)
	}
	var root RootIndex
	readJSON(filepath.Join(data, "index.json"), &root)
	if len(root.Addons) != 1 || !root.Addons[0].Tracked {
		t.Errorf("Skript's generations are tracked: %+v", root.Addons)
	}
}

func TestSanitizeSkriptKeepsIDsPerCategory(t *testing.T) {
	raw := export(t, func(e map[string]any) {
		e["functions"] = []any{map[string]any{"id": "mongoskdocument", "name": "mongoskdocument", "patterns": []string{"mongoskdocument()"}}}
		e["effects"] = []any{
			map[string]any{"id": "EffA", "patterns": []string{"a"}},
			map[string]any{"id": "EffA", "patterns": []string{"b"}},
		}
	})
	skript, err := SanitizeSkript(raw)
	if err != nil {
		t.Fatal(err)
	}
	// A function and a type may share an id; two effects may not.
	if skript.Functions[0].ID != "mongoskdocument" || skript.Types[0].ID != "mongoskdocument" ||
		skript.Effects[0].ID != "EffA" || skript.Effects[1].ID != "EffA_effect" {
		t.Errorf("Skript: %+v %+v %+v", skript.Functions, skript.Types, skript.Effects)
	}
	addon, _ := Sanitize(raw)
	if addon.Functions[0].ID != "mongoskdocument_function" {
		t.Errorf("an add-on's ids stay unique across categories: %+v", addon.Functions)
	}
}
