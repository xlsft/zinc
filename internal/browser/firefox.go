package browser

import (
	"context"
	"crypto/sha512"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const mozilla = "https://product-details.mozilla.org/1.0/"
const firefoxArchive = "https://archive.mozilla.org/pub/firefox/releases/"

type firefoxTarget struct {
	platform, binary string
	minimum          int
}

var firefoxTargets = map[string]firefoxTarget{
	"darwin/amd64":  {"mac", "Firefox.app/Contents/MacOS/firefox", 115},
	"darwin/arm64":  {"mac", "Firefox.app/Contents/MacOS/firefox", 115},
	"linux/amd64":   {"linux-x86_64", "firefox/firefox", 115},
	"linux/arm64":   {"linux-aarch64", "firefox/firefox", 136},
	"windows/amd64": {"win64", "core/firefox.exe", 115},
	"windows/386":   {"win32", "core/firefox.exe", 115},
}

func (f firefoxTarget) valid(s string) bool {
	number := strings.TrimSuffix(s, "esr")
	v, err := parseVersion(number)
	dots := strings.Count(number, ".")
	return err == nil && dots >= 1 && dots <= 2 && v.Parts[0] >= f.minimum
}

func (f firefoxTarget) releases(ctx context.Context, m Manager) (map[string]string, error) {
	data, err := catalog[struct{ Releases map[string]struct{} }](ctx, m, "firefox.json", mozilla+"firefox.json")
	if err != nil {
		return nil, err
	}
	builds := make(map[string]string)
	// The release ID preserves the ESR suffix even when the version field omits it.
	for id := range data.Releases {
		if v, ok := strings.CutPrefix(id, "firefox-"); ok && f.valid(v) {
			builds[v] = firefoxArchive + v + "/"
		}
	}
	return builds, nil
}

func (f firefoxTarget) channel(ctx context.Context, m Manager, channel string) (string, string, error) {
	data, err := catalog[map[string]string](ctx, m, "firefox-channels.json", mozilla+"firefox_versions.json")
	if err != nil {
		return "", "", err
	}
	v := data["LATEST_FIREFOX_VERSION"]
	if channel == "esr" {
		v = data["FIREFOX_ESR"]
	}
	if !f.valid(v) {
		return "", "", fmt.Errorf("no Firefox %s for %s", channel, f.platform)
	}
	return v, firefoxArchive + v + "/", nil
}

func firefoxProfile(args []string, path string) []string {
	for _, arg := range args {
		key, _, _ := strings.Cut(strings.ToLower(arg), "=")
		switch key {
		case "-p", "--profile", "-profile", "--profilemanager", "-profilemanager", "--createprofile", "-createprofile":
			return args
		}
	}
	return append([]string{"--new-instance", "--profile", path}, args...)
}

func firefoxBrowser() (browser, error) {
	target, ok := firefoxTargets[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return browser{}, fmt.Errorf("unsupported Firefox platform %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return browser{
		regular: func(v string) bool { return !strings.HasSuffix(v, "esr") },
		name:    "firefox", paths: []string{target.binary}, valid: target.valid,
		profile: firefoxProfile, channels: []string{"stable", "esr"}, channel: target.channel,
		releases: target.releases, install: target.install,
		env: []string{"MOZ_DISABLE_UPDATE_PROCESSING=1"},
	}, nil
}

// Select the published en-US package from SHA512SUMS. This handles the
// transition from bzip2 to xz without guessing a cutoff for ESR releases.
func (f firefoxTarget) artifact(version string, sums []byte) (string, string, error) {
	names := []string{"firefox-" + version + ".tar.xz", "firefox-" + version + ".tar.bz2"}
	switch f.platform {
	case "mac":
		names = []string{"Firefox " + version + ".dmg"}
	case "win32", "win64":
		names = []string{"Firefox Setup " + version + ".exe"}
	}
	prefix := f.platform + "/en-US/"
	for _, line := range strings.Split(string(sums), "\n") {
		hash, path, ok := strings.Cut(line, "  ")
		if !ok || len(hash) != sha512.Size*2 {
			continue
		}
		for _, name := range names {
			if path == prefix+name {
				return prefix + url.PathEscape(name), hash, nil
			}
		}
	}
	return "", "", fmt.Errorf("no Firefox %s package for %s", version, f.platform)
}

func verifyFirefox(path, expected string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha512.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != expected {
		return fmt.Errorf("checksum mismatch for Firefox (SHA-512)")
	}
	return nil
}

func (f firefoxTarget) install(ctx context.Context, m Manager, version, source, tmp, dest string) error {
	sums, err := fetchIndex(ctx, source+"SHA512SUMS")
	if err != nil {
		return err
	}
	path, hash, err := f.artifact(version, sums)
	if err != nil {
		return err
	}
	archive := filepath.Join(tmp, "firefox"+filepath.Ext(path))
	if err := downloadFile(ctx, m, source+path, archive); err != nil {
		return err
	}
	if err := verifyFirefox(archive, hash); err != nil {
		return err
	}
	return extractFirefox(archive, dest)
}
