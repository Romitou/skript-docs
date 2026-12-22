package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func modrinthFile(project, version, name string, primary bool, size int64) ModrinthFile {
	return ModrinthFile{
		URL:      modrinthCDN + project + "/versions/" + version + "/" + name,
		Filename: name, Primary: primary, Size: size,
		Hashes: map[string]string{"sha512": strings.Repeat("ab", 64)},
	}
}

func TestLatestModrinth(t *testing.T) {
	addon := TrackedAddon{Slug: "skbee", Repo: "ShaneBeee/SkBee", Modrinth: "skbee"}
	at := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	versions := []ModrinthVersion{
		{ID: "b2", ProjectID: "P", VersionNumber: "3.27.0-beta", VersionType: "beta", DatePublished: at,
			Files: []ModrinthFile{modrinthFile("P", "b2", "SkBee-3.27.0-beta.jar", true, 10)}},
		{ID: "r1", ProjectID: "P", Name: "SkBee 3.26.0", VersionNumber: "3.26.0", VersionType: "release", DatePublished: at,
			Files: []ModrinthFile{
				modrinthFile("P", "r1", "SkBee-3.26.0-sources.jar", false, 50),
				modrinthFile("P", "r1", "SkBee-3.26.0-all.jar", false, 30),
				modrinthFile("P", "r1", "SkBee-3.26.0.jar", true, 20),
			}},
	}
	rel, asset, sha, err := LatestModrinth(addon, versions)
	if err != nil {
		t.Fatal(err)
	}
	// The newest release, not the beta; its primary jar, not a bigger secondary one.
	if rel.TagName != "3.26.0" || rel.Prerelease || asset.Name != "SkBee-3.26.0.jar" || sha != strings.Repeat("ab", 64) ||
		rel.HTMLURL != "https://modrinth.com/plugin/skbee/version/r1" {
		t.Fatalf("got %+v %+v %s", rel, asset, sha)
	}
	pre := addon
	pre.Prereleases = true
	if rel, _, _, _ := LatestModrinth(pre, versions); rel.TagName != "3.27.0-beta" || !rel.Prerelease {
		t.Errorf("prereleases: got %+v", rel)
	}
	// Only betas: the newest beta.
	if rel, _, _, _ := LatestModrinth(addon, versions[:1]); rel.TagName != "3.27.0-beta" {
		t.Errorf("only betas: got %+v", rel)
	}
	// The asset pattern beats the primary flag.
	pattern := addon
	pattern.Asset = `-all\.jar$`
	if _, asset, _, _ := LatestModrinth(pattern, versions[1:]); asset.Name != "SkBee-3.26.0-all.jar" {
		t.Errorf("asset pattern: got %+v", asset)
	}
	// Files of another project, off the CDN or without a sha512 are refused.
	bad := versions[1]
	bad.Files = []ModrinthFile{modrinthFile("Q", "r1", "Other.jar", true, 1), {URL: "https://example.com/x.jar", Filename: "x.jar", Primary: true}}
	noHash := modrinthFile("P", "r1", "NoHash.jar", true, 1)
	noHash.Hashes = map[string]string{"sha1": "x"}
	bad.Files = append(bad.Files, noHash)
	if _, _, _, err := LatestModrinth(addon, []ModrinthVersion{bad}); err == nil {
		t.Error("foreign or unchecked files must be refused")
	}
	if _, _, _, err := LatestModrinth(addon, nil); err == nil {
		t.Error("no version must fail")
	}
}

func TestMakePlanModrinth(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }
	var loaders string
	modrinthVersion := map[string]ModrinthVersion{
		"newer":  {ID: "n", ProjectID: "P", VersionNumber: "2.0", VersionType: "release", DatePublished: day(20)},
		"same":   {ID: "s", ProjectID: "P", VersionNumber: "1.0", VersionType: "release", DatePublished: day(20)},
		"older":  {ID: "o", ProjectID: "P", VersionNumber: "0.9", VersionType: "release", DatePublished: day(5)},
		"nojar":  {ID: "j", ProjectID: "P", VersionNumber: "3.0", VersionType: "release", DatePublished: day(20)},
		"github": {},
	}
	modrinth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		project, isVersions := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/project/"), "/version")
		v, ok := modrinthVersion[project]
		switch {
		case !ok || project == "github":
			http.NotFound(w, r)
		case !isVersions:
			w.Write([]byte(`{"id":"P"}`))
		default:
			loaders = r.URL.Query().Get("loaders")
			if project != "nojar" {
				v.Files = []ModrinthFile{modrinthFile("P", v.ID, project+".jar", true, 1)}
			}
			json.NewEncoder(w).Encode([]ModrinthVersion{v})
		}
	}))
	defer modrinth.Close()
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		repo := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/repos/"), "/releases")
		json.NewEncoder(w).Encode([]Release{{TagName: "v1.0", PublishedAt: day(10), Assets: []Asset{asset(1, "A.jar", 1, repo)}}})
	}))
	defer github.Close()
	previous, previousGitHub := ModrinthAPI, GitHubAPI
	ModrinthAPI, GitHubAPI = modrinth.URL, github.URL
	defer func() { ModrinthAPI, GitHubAPI = previous, previousGitHub }()

	var tracked []TrackedAddon
	for _, slug := range []string{"newer", "same", "older", "nojar", "github"} {
		tracked = append(tracked, TrackedAddon{Slug: slug, Name: slug, Repo: "o/" + slug, Modrinth: slug})
	}
	tracked = append(tracked, TrackedAddon{Slug: "norepo", Name: "norepo", Modrinth: "older"})
	plan, err := MakePlan(context.Background(), &GitHub{HTTP: http.DefaultClient}, &Modrinth{HTTP: http.DefaultClient}, tracked, PlanOptions{Data: t.TempDir(), Toolchain: "t"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]Job{}
	for _, job := range plan.Jobs {
		got[job.AddonSlug] = job
	}
	if j := got["newer"]; j.Release.Tag != "2.0" || j.JarURL != modrinthCDN+"P/versions/n/newer.jar" || j.JarSHA512 != strings.Repeat("ab", 64) {
		t.Errorf("a newer Modrinth version wins: %+v", j)
	}
	for _, slug := range []string{"same", "older", "nojar", "github"} {
		if j := got[slug]; j.Release.Tag != "v1.0" || j.JarSHA512 != "" || !strings.HasPrefix(j.JarURL, "https://github.com/o/"+slug+"/") {
			t.Errorf("%s: the GitHub release must be used: %+v", slug, j)
		}
	}
	if j := got["norepo"]; j.Release.Tag != "0.9" || j.Repo != "" || j.JarSHA512 == "" {
		t.Errorf("without a repository, Modrinth's version is used: %+v", j)
	}
	if !strings.Contains(loaders, `"paper"`) || !strings.Contains(loaders, `"spigot"`) {
		t.Errorf("versions must be filtered on server loaders, got %q", loaders)
	}
	if !sameVersion("v1.2.0", "1.2.0") || !sameVersion("v1.2", "1.2.0") || sameVersion("1.2", "1.2.1") || sameVersion("1.0", "1") {
		t.Error("sameVersion")
	}
	m := &Modrinth{HTTP: http.DefaultClient}
	if err := m.ProjectExists(context.Background(), "same"); err != nil {
		t.Error(err)
	}
	if err := m.ProjectExists(context.Background(), "gone"); !errors.Is(err, ErrModrinthNotFound) {
		t.Errorf("a missing project: got %v", err)
	}
}

func TestTrackedModrinthSlug(t *testing.T) {
	path := filepath.Join(t.TempDir(), "addons.json")
	os.WriteFile(path, []byte(`{"addons":[{"slug":"a","name":"A","repo":"o/a","modrinth":"../x"}]}`), 0o644)
	if _, err := LoadTracked(path); err == nil || !strings.Contains(err.Error(), "Modrinth") {
		t.Errorf("an invalid Modrinth slug must be refused, got %v", err)
	}
	os.WriteFile(path, []byte(`{"addons":[{"slug":"a","name":"A","modrinth":"addon"}]}`), 0o644)
	if _, err := LoadTracked(path); err != nil {
		t.Errorf("an add-on published on Modrinth only: %v", err)
	}
	os.WriteFile(path, []byte(`{"addons":[{"slug":"a","name":"A"}]}`), 0o644)
	if _, err := LoadTracked(path); err == nil {
		t.Error("an add-on without repository nor Modrinth project must be refused")
	}
}

func TestFileSHA512(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	os.WriteFile(path, []byte("abc"), 0o644)
	got, err := fileSHA512(path)
	want := "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f"
	if err != nil || got != want {
		t.Errorf("got %s, %v", got, err)
	}
}

// SkriptModuleLoader 1.3.0: a primary file replaced by another upload of the same name.
func TestModrinthReplacedFile(t *testing.T) {
	url := modrinthCDN + "2CquA8vO/versions/4xwzBeEb/SML.jar"
	file := func(sha string, primary bool) ModrinthFile {
		return ModrinthFile{URL: url, Filename: "SML.jar", Primary: primary, Size: 6304, Hashes: map[string]string{"sha512": strings.Repeat(sha, 128)}}
	}
	v := ModrinthVersion{ProjectID: "2CquA8vO", VersionNumber: "1.3.0", Files: []ModrinthFile{file("a", true), file("b", false)}}
	got, err := pickModrinthFile(TrackedAddon{Slug: "sml"}, v)
	if err != nil || got.Hashes["sha512"] != strings.Repeat("b", 128) {
		t.Errorf("the last upload is the one served: %+v %v", got, err)
	}
	// A replacement without a valid checksum never wins: the download is then refused by its sha512.
	v.Files[1].Hashes["sha512"] = "nope"
	if got, _ := pickModrinthFile(TrackedAddon{Slug: "sml"}, v); got.Hashes["sha512"] != strings.Repeat("a", 128) {
		t.Errorf("a file without sha512 must not be picked: %+v", got)
	}
}
