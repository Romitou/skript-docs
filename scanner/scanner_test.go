package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestLoadImagesAndCandidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "images.json")
	os.WriteFile(path, []byte(`{"repository":"ghcr.io/x/y","images":[
		{"minecraft":"26.3","java":"25","skript":"2.17.1"},{"minecraft":"1.21.11","java":"21","skript":"2.17.1"}]}`), 0o644)
	images, err := LoadImages(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if images[0].Ref != "ghcr.io/x/y:1.21.11-skript2.17.1" || images[1].Ref != "ghcr.io/x/y:26.3-skript2.17.1" {
		t.Fatalf("unexpected images %+v", images)
	}
	if local, _ := LoadImages(path, "skmc-extractor"); local[1].Ref != "skmc-extractor:26.3-skript2.17.1" {
		t.Errorf("repository override: %+v", local)
	}
	refs := func(api string) []string {
		var out []string
		for _, image := range Candidates(images, api) {
			out = append(out, image.Minecraft)
		}
		return out
	}
	cases := map[string][]string{
		"": {"1.21.11", "26.3"}, "1.13": {"1.21.11", "26.3"}, "1.21": {"1.21.11", "26.3"},
		"26.1": {"26.3"}, "26.3": {"26.3"}, "27": nil,
	}
	for api, want := range cases {
		if got := refs(api); !slices.Equal(got, want) {
			t.Errorf("api-version %q: got %v, want %v", api, got, want)
		}
	}
	// Java 25 class files (69) only run on the Java 25 image.
	if got := ForClassVersion(images, 69); len(got) != 1 || got[0].Minecraft != "26.3" {
		t.Errorf("class version 69: %+v", got)
	}
	if got := ForClassVersion(images, 65); len(got) != 2 {
		t.Errorf("class version 65: %+v", got)
	}
	if got := ForClassVersion(images, 0); len(got) != 2 {
		t.Errorf("class version 0: %+v", got)
	}
}

func TestCatalog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deps.json")
	sha := strings.Repeat("a", 64)
	os.WriteFile(path, []byte(fmt.Sprintf(`{"plugins":[
		{"name":"Vault","url":"https://example.com/vault.jar","sha256":"%[1]s"},
		{"name":"SkBee","url":"https://example.com/skbee.jar","sha256":"%[1]s"},
		{"name":"NBTAPI","url":"https://example.com/nbt.jar","sha256":"%[1]s"},
		{"name":"ProtocolLibFork","provides":["ProtocolLib"],"url":"https://example.com/plf.jar","sha256":"%[1]s"},
		{"name":"Broken","url":"https://example.com/broken.jar","sha256":"%[1]s"}]}`, sha)), 0o644)
	catalog, err := LoadCatalog(path)
	if err != nil {
		t.Fatal(err)
	}
	descriptors := map[string]string{
		"Vault": "name: Vault\n", "SkBee": "name: SkBee\ndepend: [Skript, NBTAPI]\n",
		"NBTAPI": "name: NBTAPI\n", "ProtocolLibFork": "name: ProtocolLibFork\nprovides: [ProtocolLib]\n",
	}
	var fetched []string
	fetch := func(ctx context.Context, entry CatalogEntry, dir string) (string, error) {
		fetched = append(fetched, entry.Name)
		if entry.Name == "Broken" {
			return "", fail("DEPENDENCY_CHECKSUM", "mismatch")
		}
		jar := filepath.Join(dir, entry.Name+".jar")
		writeJar(t, jar, descriptors[entry.Name])
		return jar, nil
	}
	image := Image{Minecraft: "1.21.11", Java: 21}
	res, err := catalog.Resolve(context.Background(), PluginInfo{Name: "MyAddon", Depend: []string{"Skript", "SkBee"},
		SoftDepend: []string{"Vault", "WorldGuard", "ProtocolLib", "Broken"}}, image, dir, fetch)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Installed, []string{"SkBee", "Vault", "ProtocolLibFork", "NBTAPI"}) {
		t.Errorf("installed %v", res.Installed)
	}
	if !slices.Equal(res.MissingSoft, []string{"WorldGuard", "Broken (download failed)"}) || len(res.MissingHard) != 0 {
		t.Errorf("missing %v %v", res.MissingHard, res.MissingSoft)
	}
	if _, err := catalog.Resolve(context.Background(), PluginInfo{Name: "X", Depend: []string{"Broken"}}, image, dir, fetch); !isFailure(err, "DEPENDENCY_CHECKSUM") {
		t.Errorf("a hard dependency that cannot be fetched must fail, got %v", err)
	}
	res, _ = catalog.Resolve(context.Background(), PluginInfo{Name: "Y", Depend: []string{"Citizens"}}, image, dir, fetch)
	if !slices.Equal(res.MissingHard, []string{"Citizens"}) {
		t.Errorf("missing hard %v", res.MissingHard)
	}

	os.WriteFile(path, []byte(`{"plugins":[{"name":"Vault","url":"http://example.com/v.jar","sha256":"`+sha+`"}]}`), 0o644)
	if _, err := LoadCatalog(path); err == nil {
		t.Error("an http link must be refused")
	}
	if c, err := LoadCatalog(filepath.Join(dir, "missing.json")); err != nil || len(c.Plugins) != 0 {
		t.Error("a missing deps.json is an empty catalog")
	}
}

func TestSafeFileName(t *testing.T) {
	for in, want := range map[string]string{"3.0.0": "3.0.0", "1.0 beta/2": "1.0_beta_2", "../x": "_x", "": "_", "..": "_", "v2+build": "v2+build"} {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func export(t *testing.T, mutate func(map[string]any)) []byte {
	t.Helper()
	e := map[string]any{
		"format": "skmc-syntax-export", "formatVersion": 1,
		"source": map[string]any{"plugin": "MongoSK", "version": "3.0.0", "server": "SENTINEL_UNKNOWN"},
		"expressions": []any{map[string]any{"id": "ExprMongoKeys", "name": "Mongo document keys", "documented": true,
			"patterns": []string{"mongo keys of %mongoskdocument%"}, "examples": []string{"\tindented"}, "unknownField": "SENTINEL_UNKNOWN"}},
		"types":    []any{map[string]any{"id": "mongoskdocument", "name": "MongoSK Document", "patterns": []string{"mongoskdocument"}}},
		"warnings": []string{"from the exporter"},
		"stats":    map[string]any{"total": 99, "undocumented": 0},
	}
	if mutate != nil {
		mutate(e)
	}
	raw, _ := json.Marshal(e)
	return raw
}

func TestSanitize(t *testing.T) {
	e, err := Sanitize(export(t, func(e map[string]any) {
		e["effects"] = []any{
			map[string]any{"id": strings.Repeat("a", 100), "name": "Long\x00", "patterns": []string{"x\x07y"}},
			map[string]any{"id": "", "patterns": []string{"x"}},
			map[string]any{"id": "mongoskdocument", "patterns": []string{"y"}},
		}
	}))
	if err != nil {
		t.Fatal(err)
	}
	if e.Stats.Total != 4 || len(e.Effects) != 2 || len(e.Effects[0].ID) > 64 || e.Effects[0].Name != "Long" || e.Effects[0].Patterns[0] != "xy" {
		t.Fatalf("not sanitized: %+v", e)
	}
	if e.Types[0].ID != "mongoskdocument_type" || e.Expressions[0].Examples[0] != "\tindented" {
		t.Errorf("clash or examples: %+v %+v", e.Types, e.Expressions)
	}
	// Three elements of a category with one id: all three keep a distinct id.
	dup, err := Sanitize(export(t, func(e map[string]any) {
		e["effects"] = []any{
			map[string]any{"id": "Dup", "patterns": []string{"a"}},
			map[string]any{"id": "Dup", "patterns": []string{"b"}},
			map[string]any{"id": "Dup", "patterns": []string{"c"}},
		}
	}))
	if err != nil || len(dup.Effects) != 3 || dup.Effects[0].ID != "Dup" || dup.Effects[1].ID != "Dup_effect" || dup.Effects[2].ID != "Dup_effect_2" {
		t.Errorf("duplicate ids: %+v %v", dup.Effects, err)
	}
	raw, _ := json.Marshal(e)
	if strings.Contains(string(raw), "SENTINEL_UNKNOWN") {
		t.Errorf("unknown fields must be dropped: %s", raw)
	}
	for name, bad := range map[string][]byte{
		"not json": []byte("{"), "other format": export(t, func(e map[string]any) { e["format"] = "x" }),
		"too many": export(t, func(e map[string]any) {
			items := make([]any, MaxSyntaxes+1)
			for i := range items {
				items[i] = map[string]any{"id": "x", "patterns": []string{"x"}}
			}
			e["effects"] = items
		}),
	} {
		if _, err := Sanitize(bad); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestDependencyHosts(t *testing.T) {
	github := dependencyHosts("https://github.com/dmulloy2/ProtocolLib/releases/download/5.4.0/ProtocolLib.jar")
	if !slices.Contains(github, "release-assets.githubusercontent.com") || !slices.Contains(github, "objects.githubusercontent.com") {
		t.Errorf("a GitHub release link must allow GitHub's file hosts, got %v", github)
	}
	if got := dependencyHosts("https://cdn.modrinth.com/data/x/y.jar"); !slices.Equal(got, []string{"cdn.modrinth.com"}) {
		t.Errorf("any other link allows its own host only, got %v", got)
	}
	if got := dependencyHosts("https://ci.codemc.io/job/x/1/artifact/y.jar"); !slices.Equal(got, []string{"ci.codemc.io", "ci-resources.codemc.io"}) {
		t.Errorf("CodeMC redirects to its resources host, got %v", got)
	}
}

func TestLibraries(t *testing.T) {
	info, err := ParseDescriptor([]byte("name: A\ndepend: [Skript]\nlibraries:\n  - com.mysql:mysql-connector-j:9.2.0\n  - org.xerial:sqlite-jdbc:3.46.0.0\n"))
	if err != nil || !slices.Equal(info.Libraries, []string{"com.mysql:mysql-connector-j:9.2.0", "org.xerial:sqlite-jdbc:3.46.0.0"}) {
		t.Fatalf("libraries: %+v %v", info.Libraries, err)
	}
	for lib, ok := range map[string]bool{
		"com.mysql:mysql-connector-j:9.2.0":    true,
		"io.netty:netty-transport:jar:linux:4": true,
		"com.mysql:mysql-connector-j:[9,10)":   false,
		"com.mysql:mysql-connector-j":          false,
		"-Dexec=1:a:b":                         false,
		"a:b:c; rm -rf /":                      false,
	} {
		if accepted := libraryPattern.MatchString(lib) && !strings.ContainsAny(lib, "[]()"); accepted != ok {
			t.Errorf("%q: expected accepted=%v", lib, ok)
		}
	}
	args := strings.Join(MavenArgs(Config{MavenImage: "maven:x"}, "/tmp/repo", "/tmp/project"), " ")
	for _, want := range []string{"-v /tmp/repo:/repo", "-v /tmp/project:/project:ro", "--cap-drop ALL", "maven:x mvn", "-Dmaven.repo.local=/repo", ":resolve"} {
		if !strings.Contains(args, want) {
			t.Errorf("maven args lack %q: %s", want, args)
		}
	}
	pom := LibrariesPOM([]string{"com.mysql:mysql-connector-j:9.2.0", "a:b:zip:natives:1.0"})
	for _, want := range []string{
		"<groupId>com.mysql</groupId><artifactId>mysql-connector-j</artifactId><version>9.2.0</version><scope>runtime</scope>",
		"<groupId>a</groupId><artifactId>b</artifactId><version>1.0</version><type>zip</type><classifier>natives</classifier>",
	} {
		if !strings.Contains(pom, want) {
			t.Errorf("pom lacks %q:\n%s", want, pom)
		}
	}
	if err := FetchLibraries(context.Background(), Config{}, []string{"a:b:[1,2)"}, t.TempDir()); !isFailure(err, "LIBRARY_DOWNLOAD_FAILED") {
		t.Errorf("a version range must be refused, got %v", err)
	}
}

func TestFallbackImages(t *testing.T) {
	dir := t.TempDir()
	main, fallback := filepath.Join(dir, "images.json"), filepath.Join(dir, "fallback-images.json")
	os.WriteFile(main, []byte(`{"repository":"r","images":[{"minecraft":"26.3","java":"25","skript":"2.17.1"},
		{"minecraft":"1.21.11","java":"21","skript":"2.17.1"},{"minecraft":"26.4","java":"25","skript":"2.17.1"}]}`), 0o644)
	if images, err := LoadAllImages(main, fallback, ""); err != nil || len(images) != 3 {
		t.Fatalf("a missing fallback file means none: %+v %v", images, err)
	}
	os.WriteFile(fallback, []byte(`{"images":[{"minecraft":"1.16.5","java":"17","skript":"2.6.4"},
		{"minecraft":"1.21.11","java":"21","skript":"2.14.3"},{"minecraft":"1.20.4","java":"21","skript":"2.8.7"}]}`), 0o644)
	images, err := LoadAllImages(main, fallback, "")
	if err != nil {
		t.Fatal(err)
	}
	refs := func(images []Image) string {
		var out []string
		for _, image := range images {
			out = append(out, strings.TrimPrefix(image.Ref, "r:"))
		}
		return strings.Join(out, " ")
	}
	// The two closest main images, then the fallbacks, newest Skript first.
	for _, c := range []struct {
		api          string
		classVersion int
		want         string
	}{
		{"", 0, "1.21.11-skript2.17.1 26.3-skript2.17.1 1.21.11-skript2.14.3 1.20.4-skript2.8.7 1.16.5-skript2.6.4"},
		{"1.20", 0, "1.21.11-skript2.17.1 26.3-skript2.17.1 1.21.11-skript2.14.3 1.20.4-skript2.8.7"},
		{"1.13", 65, "1.21.11-skript2.17.1 26.3-skript2.17.1 1.21.11-skript2.14.3 1.20.4-skript2.8.7"},
		{"26.1", 0, "26.3-skript2.17.1 26.4-skript2.17.1"},
	} {
		if got := refs(Attempts(ForClassVersion(Candidates(images, c.api), c.classVersion))); got != c.want {
			t.Errorf("api %q class %d:\n got %s\nwant %s", c.api, c.classVersion, got, c.want)
		}
	}
	os.WriteFile(fallback, []byte(`{"images":[{"minecraft":"26.3","java":"25","skript":"2.17.1"}]}`), 0o644)
	if _, err := LoadAllImages(main, fallback, ""); err == nil {
		t.Error("an image listed twice must be refused")
	}
}

func TestTryImages(t *testing.T) {
	images := []Image{
		{Ref: "main1", Minecraft: "1.21.11", Skript: "2.17.1"}, {Ref: "main2", Minecraft: "26.3", Skript: "2.17.1"},
		{Ref: "old1", Minecraft: "1.20.4", Skript: "2.8.7", Fallback: true}, {Ref: "old2", Minecraft: "1.16.5", Skript: "2.6.4", Fallback: true},
	}
	const full, empty = `{"stats":{"total":3}}`, `{"stats":{"total":0}}`
	always := func() bool { return true }
	for name, c := range map[string]struct {
		outcomes []string // an export, or an error code
		inTime   func() bool
		image    string
		code     string
		tried    int
		export   string
	}{
		"first":              {[]string{full}, always, "main1", "", 1, full},
		"old Skript":         {[]string{"TARGET_NOT_ENABLED", "TARGET_NOT_ENABLED", full}, always, "old1", "", 3, full},
		"empty, then found":  {[]string{empty, empty, empty, full}, always, "old2", "", 4, full},
		"empty everywhere":   {[]string{empty, empty, empty, empty}, always, "main1", "", 4, empty},
		"fallback may crash": {[]string{"TARGET_NOT_ENABLED", "TARGET_NOT_ENABLED", "CONTAINER_FAILED", full}, always, "old2", "", 4, full},
		"all fail":           {[]string{"TARGET_NOT_ENABLED", "TARGET_NOT_FOUND", "TIMEOUT", "TARGET_NOT_ENABLED"}, always, "main1", "TARGET_NOT_ENABLED", 4, ""},
		"other failure":      {[]string{"TARGET_NOT_ENABLED", "TIMEOUT"}, always, "main2", "TIMEOUT", 2, ""},
		"out of time":        {[]string{"TARGET_NOT_ENABLED"}, func() bool { return false }, "main1", "TARGET_NOT_ENABLED", 1, ""},
	} {
		result := &Result{}
		var setups []Setup
		for _, image := range images {
			setups = append(setups, Setup{Image: image})
		}
		log, export, err := tryImages(setups, "X", result, c.inTime, func(i int, setup Setup) (RunResult, error) {
			image := setup.Image
			if outcome := c.outcomes[i]; !strings.HasPrefix(outcome, "{") {
				return RunResult{Log: "log of " + image.Ref}, fail(outcome, "x")
			}
			return RunResult{Log: "log of " + image.Ref, Export: []byte(c.outcomes[i])}, nil
		})
		if (c.code == "") != (err == nil) || (err != nil && !isFailure(err, c.code)) {
			t.Errorf("%s: error %v, want %q", name, err, c.code)
		}
		if result.Image != c.image || len(result.Attempts) != c.tried || string(export) != c.export {
			t.Errorf("%s: image %s, attempts %+v, export %s", name, result.Image, result.Attempts, export)
		}
		if err != nil && !strings.Contains(log, "log of main1") {
			t.Errorf("%s: the log must hold every attempt's: %s", name, log)
		}
	}
	long := joinLogs([]string{"a\n" + strings.Repeat("x", 1<<20), "b\n" + strings.Repeat("y", 1<<20)})
	if len(long) > maxLogBytes || !strings.HasPrefix(long, "a\n") || !strings.Contains(long, "\nb\n") {
		t.Errorf("joined logs: %d bytes", len(long))
	}
}

func TestDependencyVersions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deps.json")
	sha := strings.Repeat("a", 64)
	os.WriteFile(path, []byte(fmt.Sprintf(`{"plugins":[
		{"name":"Citizens","url":"https://example.com/new.jar","sha256":"%[1]s"},
		{"name":"Citizens","url":"https://example.com/old.jar","sha256":"%[1]s","files":[{"path":"plugins/Citizens/lib/a.jar","url":"https://example.com/a.jar","sha256":"%[1]s"}]},
		{"name":"Recent","url":"https://example.com/recent.jar","sha256":"%[1]s","minecraft":"1.21","skript":"2.14","requires":["Undeclared"]}]}`, sha)), 0o644)
	catalog, err := LoadCatalog(path)
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(ctx context.Context, entry CatalogEntry, dir string) (string, error) {
		jar := filepath.Join(dir, filepath.Base(entry.URL))
		api := map[string]string{"new.jar": "1.21", "old.jar": "1.13", "recent.jar": "1.13"}[filepath.Base(entry.URL)]
		writeJar(t, jar, "name: "+entry.Name+"\napi-version: '"+api+"'\n")
		return jar, nil
	}
	resolve := func(minecraft string) Resolution {
		res, err := catalog.Resolve(context.Background(), PluginInfo{Name: "X", Depend: []string{"Citizens"}, SoftDepend: []string{"Recent"}},
			Image{Minecraft: minecraft, Skript: "2.17.1", Java: 21}, dir, fetch)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	if res := resolve("1.21.11"); filepath.Base(res.Jars[0]) != "new.jar" || len(res.Jars) != 2 || len(res.Files) != 0 {
		t.Errorf("recent image: %+v", res)
	}
	if res := resolve("1.21.11"); !slices.Equal(res.MissingSoft, []string{"Undeclared"}) {
		t.Errorf("an entry's requires must be resolved too: %+v", res)
	}
	if res := resolve("1.19.4"); filepath.Base(res.Jars[0]) != "old.jar" || !slices.Equal(res.UnfitSoft, []string{"Recent"}) || len(res.Files) != 1 {
		t.Errorf("old image: %+v", res)
	}
	java := Image{Minecraft: "1.21.11", Skript: "2.17.1", Java: 7}
	fetchJava8 := func(ctx context.Context, entry CatalogEntry, dir string) (string, error) {
		jar := filepath.Join(dir, "java8.jar")
		file, _ := os.Create(jar)
		defer file.Close()
		zw := zip.NewWriter(file)
		w, _ := zw.Create("plugin.yml")
		w.Write([]byte("name: Recent\n"))
		w, _ = zw.Create("A.class")
		w.Write([]byte{0xCA, 0xFE, 0xBA, 0xBE, 0, 0, 0, 52})
		return jar, zw.Close()
	}
	if res, err := catalog.Resolve(context.Background(), PluginInfo{Name: "X", SoftDepend: []string{"Recent"}}, java, dir, fetchJava8); err != nil || len(res.Jars) != 0 {
		t.Errorf("a jar the image's Java cannot load: %+v %v", res, err)
	}
	catalog.Plugins[2].Java = 7
	if res, _ := catalog.Resolve(context.Background(), PluginInfo{Name: "X", SoftDepend: []string{"Recent"}}, java, dir, fetchJava8); len(res.Jars) != 1 {
		t.Errorf("the entry's java wins over its newest class: %+v", res)
	}
	java.Skript = "2.8.7"
	if res, _ := catalog.Resolve(context.Background(), PluginInfo{Name: "X", SoftDepend: []string{"Recent"}}, java, dir, fetchJava8); len(res.Jars) != 0 {
		t.Errorf("an entry for a newer Skript: %+v", res)
	}
	for _, bad := range []string{"plugins/../x", "/plugins/x", "libraries/x", "plugins/a/../../x"} {
		if (CatalogFile{Path: bad, URL: "https://example.com/a", SHA256: sha}).valid() {
			t.Errorf("%q must be refused", bad)
		}
	}

	images := []Image{{Ref: "a", Minecraft: "1.21.11"}, {Ref: "b", Minecraft: "26.3"}, {Ref: "c", Minecraft: "1.16.5", Fallback: true}}
	refs := func(byRef map[string]Resolution) (string, error) {
		setups, err := resolveSetups(images, "X", func(image Image) (Resolution, error) { return byRef[image.Ref], nil })
		var out string
		for _, setup := range setups {
			out += setup.Image.Ref
		}
		return out, err
	}
	hard, soft := Resolution{UnfitHard: []string{"D"}}, Resolution{UnfitSoft: []string{"D"}}
	for _, c := range []struct {
		byRef map[string]Resolution
		want  string
	}{
		{nil, "abc"}, {map[string]Resolution{"a": soft, "c": soft}, "bc"}, {map[string]Resolution{"a": soft, "b": soft}, "abc"},
		{map[string]Resolution{"a": hard, "c": hard}, "b"},
	} {
		if got, err := refs(c.byRef); err != nil || got != c.want {
			t.Errorf("%+v: got %q %v, want %q", c.byRef, got, err, c.want)
		}
	}
	if _, err := refs(map[string]Resolution{"a": hard, "b": hard, "c": hard}); !isFailure(err, "NO_COMPATIBLE_IMAGE") {
		t.Errorf("a required dependency that runs nowhere: %v", err)
	}
	if _, err := refs(map[string]Resolution{"a": {MissingHard: []string{"D"}}}); !isFailure(err, "MISSING_DEPENDENCY") {
		t.Errorf("a missing required dependency: %v", err)
	}
}
