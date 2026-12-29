package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const appVersion = "0.2.0"

const versionsURL = "https://googlechromelabs.github.io/chrome-for-testing/known-good-versions-with-downloads.json"

// platformDownload describes one download artifact.
type platformDownload struct {
	Platform string `json:"platform"`
	URL      string `json:"url"`
}

// versionEntry is one entry from the Chrome for Testing versions JSON.
type versionEntry struct {
	Version   string                        `json:"version"`
	Downloads map[string][]platformDownload `json:"downloads"`
}

// versionsResponse is the top-level JSON returned by Chrome for Testing.
type versionsResponse struct {
	Versions []versionEntry `json:"versions"`
}

// Version represents a parsed Chrome version (major.minor.build.patch).
type Version struct {
	Parts [4]int
}

// parseVersion turns a version string into a comparable Version.
func parseVersion(s string) (Version, error) {
	var v Version
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 4 {
		return v, fmt.Errorf("invalid version %q", s)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || strings.HasPrefix(p, "+") || strings.HasPrefix(p, "-") {
			return v, fmt.Errorf("invalid version %q", s)
		}
		v.Parts[i] = n
	}
	return v, nil
}

// Less returns true if v is older than other.
func (v Version) Less(other Version) bool {
	for i := 0; i < 4; i++ {
		if v.Parts[i] != other.Parts[i] {
			return v.Parts[i] < other.Parts[i]
		}
	}
	return false
}

// fetchVersions returns the known-good versions list, using a local cache when fresh.
func fetchVersions() (versionsResponse, error) {
	plat, err := platform()
	if err != nil {
		return versionsResponse{}, err
	}
	data, err := catalog[versionsResponse]("versions.json", versionsURL)
	if err != nil {
		return versionsResponse{}, err
	}
	entries := data.Versions[:0]
	for _, e := range data.Versions {
		if !chromeVersion(e.Version) {
			continue
		}
		for _, d := range e.Downloads["chrome"] {
			if d.Platform == plat && d.URL != "" {
				entries = append(entries, e)
				break
			}
		}
	}
	return versionsResponse{Versions: entries}, nil
}

func chromeVersion(s string) bool {
	_, err := parseVersion(s)
	return err == nil && strings.Count(s, ".") == 3
}

// resolveVersion turns a user version argument into an exact Chrome version.
func resolveVersion(arg string) (string, error) {
	if chromeVersion(arg) && isCached(arg) {
		return arg, nil
	}
	data, err := fetchVersions()
	if err != nil {
		return "", err
	}

	if arg == "latest" {
		return latestVersion(data.Versions)
	}

	// Exact version requested.
	if chromeVersion(arg) {
		for _, e := range data.Versions {
			if e.Version == arg {
				return e.Version, nil
			}
		}
		return "", fmt.Errorf("version %q not found", arg)
	}

	// Prefix match (e.g. "115" or "115.0").
	return latestPrefix(data.Versions, arg)
}

// resolveCachedVersion turns a user version argument into an exact Chrome version,
// looking only at versions already present in the cache (no network, no downloads).
func resolveCachedVersion(arg string) (string, error) {
	versions, err := cachedVersions()
	if err != nil {
		return "", err
	}
	if len(versions) == 0 {
		return "", fmt.Errorf("cache is empty")
	}

	if arg == "latest" {
		sortStringsDesc(versions)
		return versions[0], nil
	}

	// Exact version requested.
	if chromeVersion(arg) {
		for _, v := range versions {
			if v == arg {
				return v, nil
			}
		}
		return "", fmt.Errorf("version %q not found in cache", arg)
	}

	// Prefix match among cached versions.
	var matches []string
	for _, v := range versions {
		if strings.HasPrefix(v, arg) {
			matches = append(matches, v)
		}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no cached version found with prefix %q", arg)
	}
	sortStringsDesc(matches)
	return matches[0], nil
}

func latestVersion(entries []versionEntry) (string, error) {
	if len(entries) == 0 {
		return "", fmt.Errorf("no versions available")
	}
	best := entries[0].Version
	bestParsed, err := parseVersion(best)
	if err != nil {
		return "", err
	}
	for _, e := range entries[1:] {
		parsed, err := parseVersion(e.Version)
		if err != nil {
			continue
		}
		if bestParsed.Less(parsed) {
			best = e.Version
			bestParsed = parsed
		}
	}
	return best, nil
}

func latestPrefix(entries []versionEntry, prefix string) (string, error) {
	var matches []versionEntry
	for _, e := range entries {
		if strings.HasPrefix(e.Version, prefix) {
			matches = append(matches, e)
		}
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("no version found with prefix %q", prefix)
	}
	// Prefer the highest version.
	sortVersionsDesc(matches)
	return matches[0].Version, nil
}

// sortVersionsDesc sorts version entries from newest to oldest.
func sortVersionsDesc(entries []versionEntry) {
	sort.Slice(entries, func(i, j int) bool {
		vi, ei := parseVersion(entries[i].Version)
		vj, ej := parseVersion(entries[j].Version)
		if ei != nil || ej != nil {
			return entries[i].Version > entries[j].Version
		}
		return vj.Less(vi)
	})
}

// sortStringsDesc sorts version strings from newest to oldest.
func sortStringsDesc(versions []string) {
	sort.Slice(versions, func(i, j int) bool {
		vi, ei := parseVersion(versions[i])
		vj, ej := parseVersion(versions[j])
		if ei != nil || ej != nil {
			return versions[i] > versions[j]
		}
		return vj.Less(vi)
	})
}

// cmdList prints available installable versions, optionally filtered by prefix.
func cmdList(prefix string) error {
	data, err := fetchVersions()
	if err != nil {
		return err
	}

	var versions []string
	for _, e := range data.Versions {
		if prefix == "" || strings.HasPrefix(e.Version, prefix) {
			versions = append(versions, e.Version)
		}
	}

	if len(versions) == 0 {
		msg := "No installable versions found"
		if prefix != "" {
			msg += fmt.Sprintf(" with prefix %q", prefix)
		}
		return printPaged(msg + "\n")
	}

	sortStringsDesc(versions)

	var b strings.Builder
	for _, v := range versions {
		b.WriteString(v)
		b.WriteByte('\n')
	}
	return printPaged(b.String())
}
