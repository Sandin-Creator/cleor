package dataset

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const CleorDatasetRoot = "datasets/cleor"

var versionDirPattern = regexp.MustCompile(`^v(\d+)$`)

// ActiveVersionFile stores the currently active dataset version name.
type ActiveVersionFile struct {
	Version   string `json:"version"`
	UpdatedAt string `json:"updated_at"`
}

// ResolveDatasetRoot returns the filesystem root for a dataset version.
func ResolveDatasetRoot(repoRoot, version string) string {
	if repoRoot == "" {
		repoRoot = "."
	}
	if version == "" {
		version = "v1"
	}
	return filepath.Join(repoRoot, CleorDatasetRoot, version)
}

// ActiveVersion returns the active dataset version (default v1).
func ActiveVersion(repoRoot string) (string, error) {
	path := filepath.Join(repoRoot, CleorDatasetRoot, "active_version.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "v1", nil
		}
		return "", err
	}
	var av ActiveVersionFile
	if err := json.Unmarshal(data, &av); err != nil {
		return "v1", nil
	}
	v := strings.TrimSpace(av.Version)
	if v == "" {
		return "v1", nil
	}
	return v, nil
}

// SetActiveVersion writes the active dataset version pointer.
func SetActiveVersion(repoRoot, version string) error {
	if version == "" {
		version = "v1"
	}
	root := filepath.Join(repoRoot, CleorDatasetRoot)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	av := ActiveVersionFile{
		Version:   version,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return writeJSON(filepath.Join(root, "active_version.json"), av)
}

// EnsureVersionDirs creates the standard folder layout for one dataset version.
func EnsureVersionDirs(versionRoot string) error {
	dirs := []string{
		filepath.Join(versionRoot, "images", "rooms"),
		filepath.Join(versionRoot, "labels", "yolo"),
		filepath.Join(versionRoot, "json"),
		filepath.Join(versionRoot, "corrections"),
		filepath.Join(versionRoot, "manifests"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// ListVersions returns sorted version directory names (v1, v2, ...).
func ListVersions(repoRoot string) ([]string, error) {
	root := filepath.Join(repoRoot, CleorDatasetRoot)
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var versions []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if versionDirPattern.MatchString(name) {
			versions = append(versions, name)
		}
	}
	sort.Slice(versions, func(i, j int) bool {
		return versionNum(versions[i]) < versionNum(versions[j])
	})
	return versions, nil
}

// NextVersion returns the next unused version name.
func NextVersion(repoRoot string) (string, error) {
	versions, err := ListVersions(repoRoot)
	if err != nil {
		return "", err
	}
	maxN := 0
	for _, v := range versions {
		if n := versionNum(v); n > maxN {
			maxN = n
		}
	}
	return fmt.Sprintf("v%d", maxN+1), nil
}

func versionNum(v string) int {
	m := versionDirPattern.FindStringSubmatch(v)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}
