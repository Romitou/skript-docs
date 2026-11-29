package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// A plugin.yml may list libraries (Maven coordinates) that Paper downloads from Maven Central when
// the server starts. The extraction container has no network, so they are downloaded beforehand,
// here, with their dependencies, by Maven in a container of its own: the add-on's code does not
// run. Paper then finds them in the server's libraries folder (its local Maven repository) and
// downloads nothing. The repository is recorded as "central", the id Paper uses, so that Paper
// accepts the files as already downloaded from it.

// MavenImage runs the download (SCANNER_MAVEN_IMAGE).
const defaultMavenImage = "maven:3.9-eclipse-temurin-21"

// maxLibraries bounds what an add-on may ask for.
const maxLibraries = 20

// Coordinates Paper accepts: group:artifact:version, with an optional extension and classifier;
// no version range (a range needs Maven metadata, which would be looked up again offline).
var libraryPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}:[A-Za-z0-9_.-]{1,100}(:[A-Za-z0-9_.-]{1,50}){0,2}:[A-Za-z0-9_.+-]{1,60}$`)

// FetchLibraries downloads libraries and their dependencies into repo, a Maven local repository.
func FetchLibraries(ctx context.Context, cfg Config, libraries []string, repo string) error {
	if len(libraries) > maxLibraries {
		return fail("LIBRARY_DOWNLOAD_FAILED", "%d libraries in plugin.yml, at most %d", len(libraries), maxLibraries)
	}
	for _, lib := range libraries {
		if !libraryPattern.MatchString(lib) || strings.ContainsAny(lib, "[]()") {
			return fail("LIBRARY_DOWNLOAD_FAILED", "unsupported library coordinates %q", lib)
		}
	}
	if err := os.MkdirAll(repo, 0o777); err != nil {
		return err
	}
	if err := os.Chmod(repo, 0o777); err != nil {
		return err
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	for _, lib := range libraries {
		args := MavenArgs(cfg, repo, lib)
		out, err := exec.CommandContext(runCtx, cfg.Docker, args...).CombinedOutput()
		if err != nil {
			return fail("LIBRARY_DOWNLOAD_FAILED", "%s: %v: %s", lib, err, tail(string(out), 1500))
		}
	}
	return nil
}

// MavenArgs is the docker command line downloading one library, kept apart to be tested.
func MavenArgs(cfg Config, repo, library string) []string {
	args := []string{"run", "--rm", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--memory", "1g", "--pids-limit", "256", "-v", repo + ":/repo"}
	args = append(args, cfg.MavenDockerArgs...)
	return append(args, cfg.MavenImage,
		"mvn", "-B", "-q", "-Dmaven.repo.local=/repo",
		"org.apache.maven.plugins:maven-dependency-plugin:3.8.1:get",
		"-Dartifact="+library, "-Dtransitive=true")
}

func describeLibraries(libraries []string) string {
	return fmt.Sprintf("%d librar%s", len(libraries), map[bool]string{true: "y", false: "ies"}[len(libraries) == 1])
}
