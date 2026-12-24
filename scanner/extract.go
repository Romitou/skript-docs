package main

import (
	"context"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Result is what `scanner extract` writes in its output directory (result.json), next to the
// export (export.json), the check of its examples (examples.json) and the end of the server's log
// (server.log). `scanner publish` treats all of them as untrusted: the job that wrote them ran the add-on's code.
type Result struct {
	Job          Job        `json:"job"`
	Status       string     `json:"status"` // "succeeded" | "failed"
	ErrorCode    string     `json:"errorCode,omitempty"`
	ErrorMessage string     `json:"errorMessage,omitempty"`
	JarSHA256    string     `json:"jarSha256,omitempty"`
	Plugin       PluginMeta `json:"plugin"`
	Image        string     `json:"image,omitempty"`
	Minecraft    string     `json:"minecraft,omitempty"`
	Skript       string     `json:"skript,omitempty"`
	Attempts     []Attempt  `json:"attempts,omitempty"` // the images tried, in order
	Dependencies []string   `json:"dependencies"`
	Warnings     []string   `json:"warnings"`
	DurationMs   int64      `json:"durationMs"`
	ExtractedAt  time.Time  `json:"extractedAt"`
}

// missingOptionalPrefix starts the warning listing the optional dependencies deps.json lacks;
// plan reads it back to generate again once one is added.
const missingOptionalPrefix = "Optional dependencies absent from deps.json: "

// Extract runs one job and writes its result in out. Only an unwritable output is an error:
// every extraction failure is a result, with a code.
func Extract(ctx context.Context, cfg Config, images []Image, catalog Catalog, job Job, out string) error {
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	start := time.Now()
	result := Result{Job: job, Status: "failed", Dependencies: []string{}, Warnings: []string{}}
	log, export, examples, err := extract(ctx, cfg, images, catalog, job, &result)
	result.DurationMs = time.Since(start).Milliseconds()
	result.ExtractedAt = time.Now().UTC().Truncate(time.Second)
	if err != nil {
		var f *Failure
		if !errors.As(err, &f) {
			f = &Failure{Code: "SCANNER_ERROR", Message: err.Error()}
		}
		result.ErrorCode, result.ErrorMessage = f.Code, truncate(f.Message, 2000)
	} else {
		result.Status = "succeeded"
		if err := os.WriteFile(filepath.Join(out, "export.json"), export, 0o644); err != nil {
			return err
		}
		if examples != nil {
			if err := os.WriteFile(filepath.Join(out, "examples.json"), examples, 0o644); err != nil {
				return err
			}
		}
	}
	if log != "" {
		if err := os.WriteFile(filepath.Join(out, "server.log"), []byte(log), 0o644); err != nil {
			return err
		}
	}
	raw, _ := json.MarshalIndent(result, "", "  ")
	return os.WriteFile(filepath.Join(out, "result.json"), raw, 0o644)
}

func extract(ctx context.Context, cfg Config, images []Image, catalog Catalog, job Job, result *Result) (string, []byte, []byte, error) {
	if isSkript(job.AddonSlug) {
		plugin, export, err := extractSkript(ctx, cfg, images, job, result)
		return plugin, export, nil, err
	}
	dir, err := os.MkdirTemp("", "skript-docs-job-")
	if err != nil {
		return "", nil, nil, err
	}
	defer os.RemoveAll(dir)
	inputDir := filepath.Join(dir, "input")
	depsDir := filepath.Join(dir, "deps")
	for _, d := range []string{inputDir, depsDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return "", nil, nil, err
		}
	}
	// The container user (uid 1000) reads the input and writes the output.
	if err := os.Chmod(dir, 0o755); err != nil {
		return "", nil, nil, err
	}

	jarPath := filepath.Join(inputDir, "addon.jar")
	sum, err := Download(ctx, job.JarURL, jarPath, cfg.AllowedHosts, cfg.MaxJarBytes)
	if err != nil {
		return "", nil, nil, err
	}
	result.JarSHA256 = sum
	if job.JarSHA512 != "" {
		if got, err := fileSHA512(jarPath); err != nil || got != job.JarSHA512 {
			return "", nil, nil, fail("JAR_CHECKSUM", "the downloaded jar's sha512 is not the one Modrinth published (%s)", job.JarSHA512)
		}
	}
	plugin, err := InspectJar(jarPath)
	if err != nil {
		return "", nil, nil, err
	}
	result.Plugin = PluginMeta{Name: plugin.Name, Version: plugin.Version, APIVersion: plugin.APIVersion}
	if strings.EqualFold(plugin.Name, "Skript") {
		return "", nil, nil, fail("SKRIPT_ITSELF", "this jar is Skript itself, whose documentation comes with each Skript release")
	}
	if !plugin.DependsOnSkript() {
		return "", nil, nil, fail("NOT_A_SKRIPT_ADDON", "%s does not depend on Skript (plugin.yml depend/softdepend)", plugin.Name)
	}

	plugin.Depend = append(plugin.Depend, job.Requires...)

	// The add-on must run on the image: its api-version, its Java (a jar compiled for Java 25 does not
	// even load on a Java 21 server).
	candidates := Candidates(images, plugin.APIVersion)
	if len(candidates) == 0 {
		return "", nil, nil, fail("NO_COMPATIBLE_IMAGE", "%s needs Minecraft %s or newer, no extractor image is that recent", plugin.Name, plugin.APIVersion)
	}
	classVersion, _ := ClassVersion(jarPath)
	if candidates = ForClassVersion(candidates, classVersion); len(candidates) == 0 {
		return "", nil, nil, fail("NO_COMPATIBLE_IMAGE", "%s needs Java %d, newer than every extractor image", plugin.Name, classVersion-44)
	}
	setups, err := resolveSetups(candidates, plugin.Name, func(image Image) (Resolution, error) {
		return catalog.Resolve(ctx, plugin, image, depsDir, FetchEntry(cfg.MaxJarBytes))
	})
	if err != nil {
		return "", nil, nil, err
	}

	start := time.Now()
	// The last run is the one kept, when one is.
	var last RunResult
	log, export, err := tryImages(setups, plugin.Name, result, func() bool { return time.Since(start) < cfg.TotalTimeout },
		func(i int, setup Setup) (RunResult, error) {
			runInput := filepath.Join(dir, fmt.Sprintf("input-%d", i))
			outputDir := filepath.Join(dir, fmt.Sprintf("output-%d", i))
			for _, d := range []string{runInput, outputDir} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					return RunResult{}, err
				}
			}
			if err := os.Chmod(outputDir, 0o777); err != nil {
				return RunResult{}, err
			}
			for _, jar := range append([]string{jarPath}, setup.Deps.Jars...) {
				if err := copyFile(jar, filepath.Join(runInput, filepath.Base(jar))); err != nil {
					return RunResult{}, err
				}
			}
			for _, file := range setup.Deps.Files {
				if err := FetchFile(ctx, file, filepath.Join(runInput, "files"), cfg.MaxJarBytes); err != nil {
					return RunResult{}, err
				}
			}
			// plugin.yml libraries, of the add-on and of its dependencies: Paper would download them at
			// startup, which the container cannot.
			if libraries := append(append([]string(nil), plugin.Libraries...), setup.Deps.Libraries...); len(libraries) > 0 {
				if err := FetchLibraries(ctx, cfg, libraries, filepath.Join(runInput, "libraries")); err != nil {
					return RunResult{}, err
				}
				if i == 0 {
					result.Warnings = append(result.Warnings, fmt.Sprintf("Downloaded beforehand: %s from plugin.yml (%s).", describeLibraries(libraries), strings.Join(libraries, ", ")))
				}
			}
			last, err = RunContainer(ctx, cfg, setup.Image, runInput, outputDir, plugin.Name)
			return last, err
		})
	return log, export, last.Examples, err
}

// Setup is an image to try, with the dependencies that run on it.
type Setup struct {
	Image Image
	Deps  Resolution
}

// resolveSetups gives each candidate image its dependencies, and lists the ones to try. An image a
// required dependency does not run on is left out; so is a main image an optional one does not run
// on, when another main image has them all (the add-on's syntaxes would be incomplete). A fallback
// image does without them.
func resolveSetups(candidates []Image, plugin string, resolve func(Image) (Resolution, error)) ([]Setup, error) {
	var setups []Setup
	var unfit []string
	complete := false
	for _, image := range candidates {
		deps, err := resolve(image)
		if err != nil {
			return nil, err
		}
		if len(deps.MissingHard) > 0 {
			return nil, fail("MISSING_DEPENDENCY", "%s requires %s, absent from deps.json", plugin, strings.Join(deps.MissingHard, ", "))
		}
		if len(deps.UnfitHard) > 0 {
			unfit = deps.UnfitHard
			continue
		}
		complete = complete || (!image.Fallback && len(deps.UnfitSoft) == 0)
		setups = append(setups, Setup{Image: image, Deps: deps})
	}
	if len(setups) == 0 {
		return nil, fail("NO_COMPATIBLE_IMAGE", "%s requires %s, which runs on none of the images %s runs on", plugin, strings.Join(unfit, ", "), plugin)
	}
	var images []Image
	byRef := map[string]Setup{}
	for _, setup := range setups {
		if complete && !setup.Image.Fallback && len(setup.Deps.UnfitSoft) > 0 {
			continue
		}
		images = append(images, setup.Image)
		byRef[setup.Image.Ref] = setup
	}
	var out []Setup
	for _, image := range Attempts(images) {
		out = append(out, byRef[image.Ref])
	}
	return out, nil
}

// Attempt is one image an extraction tried, and how it failed (empty when it is the one kept).
type Attempt struct {
	Image     string `json:"image"`
	ErrorCode string `json:"errorCode,omitempty"`
}

// otherImageMayDo are the failures another server or Skript version may not have: the server refused
// the plugin (api-version too new: not even loaded), it did not enable, registered nothing, or
// brought the server down.
var otherImageMayDo = map[string]bool{
	"TARGET_NOT_ENABLED": true, "TARGET_NOT_FOUND": true, "NO_SYNTAX": true, "CONTAINER_FAILED": true,
}

// tryImages runs the add-on on each image in turn until one exports syntaxes. A failure of a main
// image that no other version may avoid (otherImageMayDo) ends the extraction; one of a fallback
// image only rules that image out. When every image fails, the result is the
// first image's, the closest to a current server; the log is every attempt's.
func tryImages(setups []Setup, plugin string, result *Result, inTime func() bool, run func(int, Setup) (RunResult, error)) (string, []byte, error) {
	var first struct {
		setup  Setup
		export []byte
		err    error
	}
	var logs []string
	keep := func(setup Setup) {
		result.Image, result.Minecraft, result.Skript = setup.Image.Ref, setup.Image.Minecraft, setup.Image.Skript
		result.Dependencies = append([]string{}, setup.Deps.Installed...)
		if missing := setup.Deps.MissingSoft; len(missing) > 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf(
				"%s%s. The syntaxes %s only registers when they are installed are missing.", missingOptionalPrefix, strings.Join(missing, ", "), plugin))
		}
		if unfit := setup.Deps.UnfitSoft; len(unfit) > 0 {
			result.Warnings = append(result.Warnings, fmt.Sprintf(
				"No version of %s in deps.json runs on Minecraft %s: the syntaxes %s only registers with them are missing.", strings.Join(unfit, ", "), setup.Image.Minecraft, plugin))
		}
	}
	for i, setup := range setups {
		image := setup.Image
		if i > 0 && !inTime() {
			result.Warnings = append(result.Warnings, fmt.Sprintf("Out of time: %d image(s) not tried", len(setups)-i))
			break
		}
		r, err := run(i, setup)
		empty := err == nil && exportIsEmpty(r.Export)
		if err == nil && !empty {
			keep(setup)
			result.Attempts = append(result.Attempts, Attempt{Image: image.Ref})
			return r.Log, r.Export, nil
		}
		code := "NO_SYNTAX"
		if err != nil {
			var f *Failure
			if !errors.As(err, &f) {
				return r.Log, nil, err
			}
			code = f.Code
		}
		result.Attempts = append(result.Attempts, Attempt{Image: image.Ref, ErrorCode: code})
		logs = append(logs, fmt.Sprintf("===== %s: %s =====\n%s", ImageTag(image.Minecraft, image.Skript), code, r.Log))
		if i == 0 {
			first.setup, first.export, first.err = setup, r.Export, err
		}
		if !image.Fallback && !otherImageMayDo[code] {
			first.setup, first.export, first.err = setup, r.Export, err
			break
		}
		result.Warnings = append(result.Warnings, fmt.Sprintf("%s did not work on Minecraft %s with Skript %s (%s)", plugin, image.Minecraft, image.Skript, code))
	}
	keep(first.setup)
	return joinLogs(logs), first.export, first.err
}

// joinLogs keeps the end of each attempt's log, an equal share each, within what publish keeps.
func joinLogs(logs []string) string {
	if len(logs) == 0 {
		return ""
	}
	share := maxLogBytes/len(logs) - 100
	for i, log := range logs {
		if header, body, ok := strings.Cut(log, "\n"); ok && len(log) > share {
			logs[i] = header + "\n" + tail(body, share-len(header))
		}
	}
	return strings.Join(logs, "\n")
}

// exportIsEmpty tells whether an export holds no syntax (publish then answers NO_SYNTAX). The
// count is the exporter's own, only used to choose whether to try another image.
func exportIsEmpty(export []byte) bool {
	var e struct {
		Stats ExportStats `json:"stats"`
	}
	return json.Unmarshal(export, &e) == nil && e.Stats.Total == 0
}

func truncate(s string, max int) string {
	s = strings.ToValidUTF8(s, "")
	if len(s) <= max {
		return s
	}
	cut := s[:max]
	for len(cut) > 0 && strings.ToValidUTF8(cut, "�") != cut {
		cut = cut[:len(cut)-1]
	}
	return cut + "…"
}

func fileSHA512(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha512.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
