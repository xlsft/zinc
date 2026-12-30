package browser

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

// platform returns the Chrome for Testing platform identifier for this machine.
func platform() (string, error) {
	switch runtime.GOOS {
	case "darwin":
		switch runtime.GOARCH {
		case "amd64":
			return "mac-x64", nil
		case "arm64":
			return "mac-arm64", nil
		}
	case "linux":
		if runtime.GOARCH == "arm64" {
			return "linux-arm64", nil
		}
		if runtime.GOARCH == "amd64" {
			return "linux64", nil
		}
	case "windows":
		switch runtime.GOARCH {
		case "amd64":
			return "win64", nil
		case "386":
			return "win32", nil
		}
	}
	return "", fmt.Errorf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
}

func chromePaths(plat string) []string {
	dir := "chrome-" + plat + "/"
	switch plat {
	case "mac-x64", "mac-arm64":
		return []string{dir + "Google Chrome for Testing.app/Contents/MacOS/Google Chrome for Testing"}
	case "win32", "win64":
		return []string{dir + "chrome.exe", "chrome-win/chrome.exe"}
	default:
		return []string{dir + "chrome", dir + "google-chrome"}
	}
}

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

func chromeVersion(s string) bool {
	_, err := parseVersion(s)
	return err == nil && strings.Count(s, ".") == 3
}

func chromeBrowser() (browser, error) {
	plat, err := platform()
	if err != nil {
		return browser{}, err
	}
	return browser{
		profile:  chromeProfile,
		channels: []string{"stable", "beta", "dev", "canary"},
		channel: func(ctx context.Context, m Manager, name string) (string, string, error) {
			const source = "https://googlechromelabs.github.io/chrome-for-testing/last-known-good-versions-with-downloads.json"
			data, err := catalog[struct{ Channels map[string]versionEntry }](ctx, m, "chrome-channels.json", source)
			if err != nil {
				return "", "", err
			}
			for key, entry := range data.Channels {
				if strings.EqualFold(key, name) {
					if url := entry.download(plat); url != "" {
						return entry.Version, url, nil
					}
				}
			}
			return "", "", fmt.Errorf("no Chrome %s build on %s", name, plat)
		},
		name: "chrome", paths: chromePaths(plat), valid: chromeVersion,
		releases: func(ctx context.Context, m Manager) (map[string]string, error) {
			data, err := catalog[versionsResponse](ctx, m, "versions.json", versionsURL)
			if err != nil {
				return nil, err
			}
			releases := make(map[string]string)
			for _, entry := range data.Versions {
				if url := entry.download(plat); url != "" {
					releases[entry.Version] = url
				}
			}
			return releases, nil
		},
		install: func(ctx context.Context, m Manager, version, source, tmp, dest string) error {
			archive := filepath.Join(tmp, "chrome.zip")
			if err := downloadFile(ctx, m, source, archive); err != nil {
				return err
			}
			return unzip(archive, dest)
		},
	}, nil
}

func (e versionEntry) download(plat string) string {
	if chromeVersion(e.Version) {
		for _, file := range e.Downloads["chrome"] {
			if file.Platform == plat && strings.HasPrefix(file.URL, "https://storage.googleapis.com/chrome-for-testing-public/"+e.Version+"/"+plat+"/") {
				return file.URL
			}
		}
	}
	return ""
}

func chromeProfile(args []string, path string) []string {
	for _, arg := range args {
		if arg == "--user-data-dir" || strings.HasPrefix(arg, "--user-data-dir=") {
			return args
		}
	}
	return append([]string{"--user-data-dir=" + path}, args...)
}
