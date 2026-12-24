package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Skript's own syntaxes are a generation like an add-on's, under addons/skript: the version of
// Skript in the main extractor images (extractor/images.json), exported on the newest of them with
// all its hooks (see extractor/image/run.sh). A new Skript version reaches images.json by pull
// request (workflow skript-update.yml); the next run then generates it, and every add-on again
// (new images).
const (
	skriptSlug = "skript"
	skriptRepo = "SkriptLang/Skript"
)

// skriptImage is the image Skript's syntaxes are generated on: the newest main image (images are
// sorted oldest Minecraft first, fallbacks after).
func skriptImage(images []Image) (Image, bool) {
	var newest Image
	found := false
	for _, image := range images {
		if !image.Fallback {
			newest, found = image, true
		}
	}
	return newest, found
}

// skriptJarURL is where the images download Skript (extractor/image/Dockerfile).
func skriptJarURL(version string) string {
	return "https://repo.skriptlang.org/releases/com/github/SkriptLang/Skript/" + version + "/Skript-" + version + ".jar"
}

// skriptRelease is the "release" of Skript's generation: the images' Skript version.
func skriptRelease(version string) (Release, Asset) {
	return Release{TagName: version, Name: "Skript " + version, HTMLURL: "https://github.com/" + skriptRepo + "/releases/tag/" + version},
		Asset{Name: "Skript-" + version + ".jar", DownloadURL: skriptJarURL(version)}
}

// planSkript adds the generation of Skript's syntaxes to the plan when needed: a new Skript
// version in the images, new images, or forced (Decide's rules). The release's name and date come
// from GitHub when it answers.
func planSkript(ctx context.Context, github *GitHub, plan *Plan, images []Image, opts PlanOptions) error {
	image, ok := skriptImage(images)
	if !ok {
		return nil
	}
	index, err := loadAddonIndex(opts.Data, skriptSlug)
	if err != nil {
		return fmt.Errorf("%s: unreadable index: %w", skriptSlug, err)
	}
	rel, asset := skriptRelease(image.Skript)
	reason, needed := Decide(index, rel, asset, opts)
	if !needed {
		return nil
	}
	if releases, err := github.Releases(ctx, skriptRepo); err == nil {
		for _, r := range releases {
			if r.TagName == rel.TagName && !r.Draft {
				rel.Name, rel.HTMLURL, rel.Prerelease, rel.PublishedAt = cmp.Or(r.Name, rel.Name), cmp.Or(r.HTMLURL, rel.HTMLURL), r.Prerelease, r.PublishedAt
			}
		}
	}
	plan.Jobs = append(plan.Jobs, Job{
		AddonSlug: skriptSlug, AddonName: "Skript", Repo: skriptRepo,
		Release:   ReleaseInfo{Tag: rel.TagName, Name: rel.Name, URL: rel.HTMLURL, Prerelease: rel.Prerelease, PublishedAt: rel.PublishedAt},
		AssetName: asset.Name, JarURL: asset.DownloadURL, Reason: reason,
	})
	return nil
}

// extractSkript runs the generation of Skript's own syntaxes: no jar to download (the image has
// Skript), no dependency (Skript registers its hooks without their plugins).
func extractSkript(ctx context.Context, cfg Config, images []Image, job Job, result *Result) (string, []byte, error) {
	image, ok := skriptImage(images)
	if !ok || image.Skript != job.Release.Tag {
		return "", nil, fail("NO_COMPATIBLE_IMAGE", "no main extractor image runs Skript %s", job.Release.Tag)
	}
	result.Plugin = PluginMeta{Name: "Skript", Version: image.Skript}
	result.Image, result.Minecraft, result.Skript = image.Ref, image.Minecraft, image.Skript

	dir, err := os.MkdirTemp("", "skript-docs-skript-")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(dir)
	inputDir, outputDir := filepath.Join(dir, "input"), filepath.Join(dir, "output")
	for _, d := range []string{inputDir, outputDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", nil, err
		}
	}
	// The container user (uid 1000) reads the input and writes the output.
	if err := os.Chmod(dir, 0o755); err != nil {
		return "", nil, err
	}
	if err := os.Chmod(outputDir, 0o777); err != nil {
		return "", nil, err
	}
	run, err := RunContainer(ctx, cfg, image, inputDir, outputDir, "Skript")
	return run.Log, run.Export, err
}

// isSkript tells whether a slug is Skript's own generation, which addons.json may not list.
func isSkript(slug string) bool {
	return strings.EqualFold(slug, skriptSlug)
}
