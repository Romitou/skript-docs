package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Image is an extractor image (extractor/image) and the versions its server runs.
type Image struct {
	Minecraft string
	Skript    string
	Java      int // the image's Java version: the newest class files it runs
	Ref       string
	Fallback  bool // from fallback-images.json: only tried once the main images failed
}

// MaxClassVersion is the newest class file version the image's Java runs (Java 21: 65).
func (i Image) MaxClassVersion() int {
	return i.Java + 44
}

// ImagesFile is extractor/images.json, also read by the images workflow, which builds and
// publishes one image per entry.
type ImagesFile struct {
	// Revision only makes the file, hence the toolchain, different: raised when the exporter finds out more, so
	// that every add-on is extracted again.
	Revision   int    `json:"revision,omitempty"`
	Repository string `json:"repository"`
	Images     []struct {
		Minecraft string `json:"minecraft"`
		Java      string `json:"java"`
		Skript    string `json:"skript"`
		Exporter  string `json:"exporter,omitempty"` // fallback images: the exporter's folder (images workflow)
	} `json:"images"`
}

// ImageTag is the tag of an image: "26.3-skript2.17.1".
func ImageTag(minecraft, skript string) string {
	return minecraft + "-skript" + skript
}

// LoadImages reads images.json, oldest Minecraft first; images are named <repository>:<tag>. repository overrides the file's
// (SCANNER_IMAGE_REPOSITORY, to test with locally built images).
func LoadImages(path, repository string) ([]Image, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file ImagesFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if repository == "" {
		repository = file.Repository
	}
	var images []Image
	for _, spec := range file.Images {
		if parseVersion(spec.Minecraft) == nil || spec.Skript == "" {
			return nil, fmt.Errorf("%s: invalid image %+v", path, spec)
		}
		java, err := strconv.Atoi(spec.Java)
		if err != nil || java < 8 {
			return nil, fmt.Errorf("%s: invalid java %q for %s", path, spec.Java, spec.Minecraft)
		}
		images = append(images, Image{
			Minecraft: spec.Minecraft,
			Skript:    spec.Skript,
			Java:      java,
			Ref:       repository + ":" + ImageTag(spec.Minecraft, spec.Skript),
		})
	}
	if len(images) == 0 {
		return nil, fmt.Errorf("%s: no image", path)
	}
	sort.SliceStable(images, func(i, j int) bool {
		return compareVersions(images[i].Minecraft, images[j].Minecraft) < 0
	})
	return images, nil
}

// LoadAllImages reads images.json, then the fallback images (extractor/fallback-images.json): older
// Minecraft and Skript versions, for the add-ons the main images cannot run. They come after the
// main ones, the newest Skript first (the closest to what the add-on would meet today), then the
// newest Minecraft. A missing file means no fallback.
func LoadAllImages(path, fallbackPath, repository string) ([]Image, error) {
	images, err := LoadImages(path, repository)
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(fallbackPath); os.IsNotExist(err) {
		return images, nil
	}
	if repository == "" {
		var file ImagesFile
		if err := readJSON(path, &file); err != nil {
			return nil, err
		}
		repository = file.Repository // the fallback file does not repeat it
	}
	fallbacks, err := LoadImages(fallbackPath, repository)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(fallbacks, func(i, j int) bool {
		if c := compareVersions(fallbacks[i].Skript, fallbacks[j].Skript); c != 0 {
			return c > 0
		}
		return compareVersions(fallbacks[i].Minecraft, fallbacks[j].Minecraft) > 0
	})
	refs := map[string]bool{}
	for _, image := range images {
		refs[image.Ref] = true
	}
	for _, image := range fallbacks {
		if refs[image.Ref] {
			return nil, fmt.Errorf("%s: %s is listed twice", fallbackPath, image.Ref)
		}
		refs[image.Ref] = true
		image.Fallback = true
		images = append(images, image)
	}
	return images, nil
}

// maxMainImages is how many main images are tried: the closest to the add-on's api-version and the
// next one.
const maxMainImages = 2

// Attempts bounds the candidates to what one extraction tries, in order: the first main images,
// then every fallback image.
func Attempts(candidates []Image) []Image {
	var out []Image
	main := 0
	for _, image := range candidates {
		if !image.Fallback {
			if main++; main > maxMainImages {
				continue
			}
		}
		out = append(out, image)
	}
	return out
}

// ForClassVersion keeps the images whose Java runs class files of that version (0: any).
func ForClassVersion(images []Image, classVersion int) []Image {
	var out []Image
	for _, image := range images {
		if classVersion == 0 || image.MaxClassVersion() >= classVersion {
			out = append(out, image)
		}
	}
	return out
}

// Candidates lists the images to try for a plugin's api-version, best first: the oldest server
// the plugin accepts (Paper keeps older plugins working, but removes APIs over time), then the
// newer ones. Without an api-version (legacy plugin), the oldest image comes first. A plugin
// asking for a newer API than every image gets none.
func Candidates(images []Image, apiVersion string) []Image {
	if strings.TrimSpace(apiVersion) == "" || parseVersion(apiVersion) == nil {
		return append([]Image(nil), images...)
	}
	var out []Image
	for _, image := range images {
		if versionAtLeast(image.Minecraft, apiVersion) {
			out = append(out, image)
		}
	}
	return out
}

// versionAtLeast reports whether server satisfies api: "1.21.11" satisfies "1.21", "26.3"
// satisfies "26.1" and "1.21", "1.21.11" does not satisfy "26.1".
func versionAtLeast(server, api string) bool {
	s, a := parseVersion(server), parseVersion(api)
	for i := 0; i < len(a); i++ {
		var sv int
		if i < len(s) {
			sv = s[i]
		}
		if sv != a[i] {
			return sv > a[i]
		}
	}
	return true
}

func compareVersions(a, b string) int {
	va, vb := parseVersion(a), parseVersion(b)
	for i := 0; i < len(va) || i < len(vb); i++ {
		var x, y int
		if i < len(va) {
			x = va[i]
		}
		if i < len(vb) {
			y = vb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parseVersion(v string) []int {
	v = strings.Trim(strings.TrimSpace(v), `"'`)
	if v == "" {
		return nil
	}
	var parts []int
	for _, part := range strings.Split(v, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil
		}
		parts = append(parts, n)
	}
	return parts
}
