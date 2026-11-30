package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
//
// All libraries are resolved together, as Paper does: resolving them one by one gives other
// dependency graphs, whose versions (and descriptors) Paper may then miss offline.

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
	project, err := os.MkdirTemp("", "skript-docs-libraries-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(project)
	if err := os.WriteFile(filepath.Join(project, "pom.xml"), []byte(LibrariesPOM(libraries)), 0o644); err != nil {
		return err
	}
	if err := os.Chmod(project, 0o755); err != nil {
		return err
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(runCtx, cfg.Docker, MavenArgs(cfg, repo, project)...).CombinedOutput()
	if err != nil {
		return fail("LIBRARY_DOWNLOAD_FAILED", "%s: %v: %s", strings.Join(libraries, ", "), err, tail(string(out), 1500))
	}
	return nil
}

// LibrariesPOM is a project depending on the libraries (group:artifact[:extension[:classifier]]:version,
// already checked against libraryPattern), the way Paper asks for them.
func LibrariesPOM(libraries []string) string {
	var deps strings.Builder
	for _, lib := range libraries {
		parts := strings.Split(lib, ":")
		group, artifact, version := parts[0], parts[1], parts[len(parts)-1]
		fmt.Fprintf(&deps, "    <dependency><groupId>%s</groupId><artifactId>%s</artifactId><version>%s</version>", group, artifact, version)
		if len(parts) >= 4 {
			fmt.Fprintf(&deps, "<type>%s</type>", parts[2])
		}
		if len(parts) == 5 {
			fmt.Fprintf(&deps, "<classifier>%s</classifier>", parts[3])
		}
		deps.WriteString("<scope>runtime</scope></dependency>\n")
	}
	return `<?xml version="1.0" encoding="UTF-8"?>
<project xmlns="http://maven.apache.org/POM/4.0.0">
  <modelVersion>4.0.0</modelVersion>
  <groupId>skript-docs</groupId>
  <artifactId>libraries</artifactId>
  <version>0</version>
  <dependencies>
` + deps.String() + `  </dependencies>
</project>
`
}

// MavenArgs is the docker command line resolving the libraries project (its pom.xml) in project.
func MavenArgs(cfg Config, repo, project string) []string {
	args := []string{"run", "--rm", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--memory", "1g", "--pids-limit", "256", "-v", repo + ":/repo", "-v", project + ":/project:ro", "-w", "/project"}
	args = append(args, cfg.MavenDockerArgs...)
	return append(args, cfg.MavenImage,
		"mvn", "-B", "-q", "-Dmaven.repo.local=/repo",
		"org.apache.maven.plugins:maven-dependency-plugin:3.8.1:resolve", "-DincludeScope=runtime")
}

func describeLibraries(libraries []string) string {
	return fmt.Sprintf("%d librar%s", len(libraries), map[bool]string{true: "y", false: "ies"}[len(libraries) == 1])
}
