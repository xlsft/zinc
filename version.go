package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const appVersion = "0.2.0"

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

// sortStringsDesc sorts version strings from newest to oldest.
func sortStringsDesc(versions []string) {
	sort.Slice(versions, func(i, j int) bool {
		vi, ei := parseVersion(strings.TrimSuffix(versions[i], "esr"))
		vj, ej := parseVersion(strings.TrimSuffix(versions[j], "esr"))
		if vi == vj {
			return versions[i] < versions[j]
		}
		if ei != nil || ej != nil {
			return versions[i] > versions[j]
		}
		return vj.Less(vi)
	})
}

func pick(versions []string, arg string, exact func(string) bool) (string, error) {
	sortStringsDesc(versions)
	full := exact(arg)
	for _, v := range versions {
		if v == arg || (!full && (arg == "latest" || strings.HasPrefix(v, arg)) && !strings.HasSuffix(v, "esr")) {
			return v, nil
		}
	}
	return "", fmt.Errorf("no version found for %q", arg)
}
