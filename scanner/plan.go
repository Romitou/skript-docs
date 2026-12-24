package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
)

// PlanOptions are the flags of `scanner plan`.
type PlanOptions struct {
	Data      string // repository root (addons/ lives there)
	Toolchain string // hash of images.json
	Fallbacks string // hash of fallback-images.json
	DepsHash  string // hash of deps.json
	Only      string // one addon slug (workflow_dispatch), empty for all
	Force     bool   // generate again even when nothing changed
	Max       int    // jobs per run; the rest waits for the next run
	Catalog   Catalog
	Images    []Image // the extractor images: Skript's generation runs on the newest main one
}

// Decide tells whether the latest release needs a new generation, given the add-on's newest one:
// a new release, or a new jar on the same release; new extractor images (the syntaxes a Skript
// version sees may differ); after a failure, changed fallback images, or a changed deps.json (a
// missing dependency may have been added); after a success, an optional dependency it lacked now in deps.json (the syntaxes
// it registers with it were missing); or forced. Nothing else: a generation is never repeated for
// nothing.
func Decide(index AddonIndex, rel Release, asset Asset, opts PlanOptions) (string, bool) {
	if len(index.Generations) == 0 {
		return "first generation", true
	}
	last := index.Generations[0]
	switch {
	case last.Release.Tag != rel.TagName:
		return "new release", true
	case last.AssetID != asset.ID || last.JarURL != asset.DownloadURL:
		return "new jar for the release", true
	case opts.Force:
		return "forced", true
	case last.Toolchain != opts.Toolchain:
		return "new extractor images", true
	case last.Status == "failed" && last.Fallbacks != opts.Fallbacks:
		return "retry: fallback images changed", true
	case last.Status == "failed" && last.DepsHash != opts.DepsHash:
		return "retry: deps.json changed", true
	case last.DepsHash != opts.DepsHash && opts.Catalog.HasAny(missingOptional(last)):
		return "optional dependency added to deps.json", true
	default:
		return "", false
	}
}

// missingOptional reads the optional dependencies a generation lacked from its warning (see
// extract).
func missingOptional(g Generation) []string {
	var names []string
	for _, w := range g.Warnings {
		rest, ok := strings.CutPrefix(w, missingOptionalPrefix)
		if !ok {
			continue
		}
		list, _, _ := strings.Cut(rest, ". ")
		for _, name := range strings.Split(list, ",") {
			name, _, _ = strings.Cut(strings.TrimSpace(name), " (")
			if name != "" {
				names = append(names, name)
			}
		}
	}
	return names
}

// MakePlan lists the generations to run. A repository GitHub cannot answer for, or whose latest
// release has no jar, is skipped and reported on stderr: the others still get done.
func MakePlan(ctx context.Context, github *GitHub, modrinth *Modrinth, tracked []TrackedAddon, opts PlanOptions) (Plan, error) {
	plan := Plan{Toolchain: opts.Toolchain, Fallbacks: opts.Fallbacks, DepsHash: opts.DepsHash, Jobs: []Job{}}
	sorted := append([]TrackedAddon(nil), tracked...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Slug < sorted[j].Slug })
	// Skript's own syntaxes first: every add-on is documented against them.
	if opts.Only == "" || isSkript(opts.Only) {
		if err := planSkript(ctx, github, &plan, opts.Images, opts); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if isSkript(opts.Only) {
			return plan, nil
		}
	}
	if opts.Only != "" {
		found := false
		for _, a := range sorted {
			found = found || a.Slug == opts.Only
		}
		if !found {
			return plan, fmt.Errorf("%q is not in addons.json", opts.Only)
		}
	}
	for _, addon := range sorted {
		if opts.Only != "" && addon.Slug != opts.Only {
			continue
		}
		rel, asset, sha512, err := latestVersion(ctx, github, modrinth, addon)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s (%s): %v\n", addon.Slug, addon.Source(), err)
			continue
		}
		index, err := loadAddonIndex(opts.Data, addon.Slug)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: unreadable index: %v\n", addon.Slug, err)
			continue
		}
		reason, needed := Decide(index, rel, asset, opts)
		if !needed {
			continue
		}
		plan.Jobs = append(plan.Jobs, Job{
			AddonSlug: addon.Slug, AddonName: addon.Name, Repo: addon.Repo,
			Release: ReleaseInfo{Tag: rel.TagName, Name: rel.Name, URL: rel.HTMLURL, Prerelease: rel.Prerelease, PublishedAt: rel.PublishedAt},
			AssetID: asset.ID, AssetName: asset.Name, JarURL: asset.DownloadURL, JarSHA512: sha512, Reason: reason, Requires: addon.Requires,
		})
		if opts.Max > 0 && len(plan.Jobs) >= opts.Max {
			fmt.Fprintf(os.Stderr, "plan: %d jobs, the rest waits for the next run\n", opts.Max)
			break
		}
	}
	return plan, nil
}

// latestVersion is the version to document: the latest GitHub release, or, when the entry names
// its Modrinth project, the most recently published of that release and the latest Modrinth
// version. The same version on both stays the GitHub release (its generations stay current);
// when one source fails, the other answers.
func latestVersion(ctx context.Context, github *GitHub, modrinth *Modrinth, addon TrackedAddon) (Release, Asset, string, error) {
	if addon.Repo == "" {
		return latestModrinth(ctx, modrinth, addon)
	}
	rel, asset, ghErr := latestGitHub(ctx, github, addon)
	if addon.Modrinth == "" {
		return rel, asset, "", ghErr
	}
	mRel, mAsset, sha512, mErr := latestModrinth(ctx, modrinth, addon)
	switch {
	case mErr != nil && ghErr != nil:
		return Release{}, Asset{}, "", fmt.Errorf("GitHub: %v; Modrinth: %v", ghErr, mErr)
	case mErr != nil:
		fmt.Fprintf(os.Stderr, "%s: modrinth:%s: %v (GitHub release used)\n", addon.Slug, addon.Modrinth, mErr)
		return rel, asset, "", nil
	case ghErr != nil:
		fmt.Fprintf(os.Stderr, "%s: %s: %v (Modrinth version used)\n", addon.Slug, addon.Repo, ghErr)
		return mRel, mAsset, sha512, nil
	case sameVersion(rel.TagName, mRel.TagName) || !mRel.PublishedAt.After(rel.PublishedAt):
		return rel, asset, "", nil
	default:
		return mRel, mAsset, sha512, nil
	}
}

func latestGitHub(ctx context.Context, github *GitHub, addon TrackedAddon) (Release, Asset, error) {
	releases, err := github.Releases(ctx, addon.Repo)
	if err != nil {
		return Release{}, Asset{}, err
	}
	return LatestRelease(addon, releases)
}

func latestModrinth(ctx context.Context, modrinth *Modrinth, addon TrackedAddon) (Release, Asset, string, error) {
	versions, err := modrinth.Versions(ctx, addon.Modrinth)
	if err != nil {
		return Release{}, Asset{}, "", err
	}
	return LatestModrinth(addon, versions)
}

// sameVersion tells whether a GitHub tag and a Modrinth version number name the same version:
// "v1.2.0", "1.2.0" and "1.2" do.
func sameVersion(a, b string) bool {
	norm := func(s string) string {
		s = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(s)), "v")
		for strings.HasSuffix(s, ".0") && strings.Count(s, ".") > 1 {
			s = strings.TrimSuffix(s, ".0")
		}
		return s
	}
	return norm(a) == norm(b)
}

// fileHash identifies a configuration file's content (empty for a missing file).
func fileHash(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}
