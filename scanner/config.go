package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config of the extraction step, from the environment (see the README).
type Config struct {
	AllowedHosts []string
	MaxJarBytes  int64
	Timeout      time.Duration
	// TotalTimeout bounds the attempts on successive images: none starts after it.
	TotalTimeout time.Duration
	Runtime      string
	Memory       string
	CPUs         string
	Docker       string
	// MavenImage and MavenDockerArgs download the plugin.yml libraries (libraries.go);
	// SCANNER_MAVEN_DOCKER_ARGS only matters behind a proxy, for local runs.
	MavenImage      string
	MavenDockerArgs []string
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitList(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// DefaultAllowedHosts are where add-on jars come from: where GitHub serves release assets
// (github.com redirects to the others) and Modrinth's CDN.
const DefaultAllowedHosts = "github.com,objects.githubusercontent.com,release-assets.githubusercontent.com,cdn.modrinth.com"

func LoadConfig() (Config, error) {
	cfg := Config{
		AllowedHosts: splitList(env("SCANNER_ALLOWED_HOSTS", DefaultAllowedHosts)),
		Runtime:      env("SCANNER_DOCKER_RUNTIME", ""),
		Memory:       env("SCANNER_MEMORY", "1536m"),
		CPUs:         env("SCANNER_CPUS", "2"),
		Docker:       env("SCANNER_DOCKER", "docker"),
		MavenImage:   env("SCANNER_MAVEN_IMAGE", defaultMavenImage),
	}
	cfg.MavenDockerArgs = strings.Fields(env("SCANNER_MAVEN_DOCKER_ARGS", ""))
	var errs []error
	maxMB, err := strconv.Atoi(env("SCANNER_MAX_JAR_MB", "64"))
	if err != nil || maxMB <= 0 {
		errs = append(errs, fmt.Errorf("SCANNER_MAX_JAR_MB: not a positive number"))
	}
	cfg.MaxJarBytes = int64(maxMB) << 20
	if cfg.Timeout, err = time.ParseDuration(env("SCANNER_TIMEOUT", "4m")); err != nil {
		errs = append(errs, fmt.Errorf("SCANNER_TIMEOUT: %w", err))
	}
	if cfg.TotalTimeout, err = time.ParseDuration(env("SCANNER_TOTAL_TIMEOUT", "10m")); err != nil {
		errs = append(errs, fmt.Errorf("SCANNER_TOTAL_TIMEOUT: %w", err))
	}
	return cfg, errors.Join(errs...)
}
