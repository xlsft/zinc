package browser

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// Local-only browsers have no downloadable release or cache entry.
type localBrowser struct {
	app     string
	linux   []string
	windows string
	safari  bool
}

var localBrowsers = map[string]localBrowser{
	"chrome@system":   {app: "Google Chrome", linux: []string{"google-chrome", "google-chrome-stable"}, windows: "Google/Chrome/Application/chrome.exe"},
	"edge@system":     {app: "Microsoft Edge", linux: []string{"microsoft-edge", "microsoft-edge-stable"}, windows: "Microsoft/Edge/Application/msedge.exe"},
	"chromium@system": {app: "Chromium", linux: []string{"chromium", "chromium-browser"}, windows: "Chromium/Application/chrome.exe"},
	"safari@system":   {app: "Safari", safari: true},
	"safari@preview":  {app: "Safari Technology Preview", safari: true},
}

func (b localBrowser) locate() (string, error) {
	var paths []string
	switch runtime.GOOS {
	case "linux":
		for _, name := range b.linux {
			if path, err := exec.LookPath(name); err == nil {
				return path, nil
			}
		}
	case "darwin":
		dirs := []string{"/Applications"}
		if home, err := os.UserHomeDir(); err == nil {
			dirs = append(dirs, filepath.Join(home, "Applications"))
		}
		for _, dir := range dirs {
			paths = append(paths, filepath.Join(dir, b.app+".app", "Contents", "MacOS", b.app))
		}
	case "windows":
		if b.windows != "" {
			for _, name := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
				if dir := os.Getenv(name); filepath.IsAbs(dir) {
					paths = append(paths, filepath.Join(dir, b.windows))
				}
			}
		}
	}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && (runtime.GOOS == "windows" || info.Mode().Perm()&0111 != 0) {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s installation not found on %s", b.app, runtime.GOOS)
}

func (b localBrowser) run(key string, args []string, offline bool, launch Launch) (int, error) {
	if offline {
		return 1, fmt.Errorf("%s is outside the cache, omit --cache to launch it", key)
	}
	binary, err := b.locate()
	if err != nil {
		return 1, err
	}
	if b.safari {
		contents := filepath.Dir(filepath.Dir(binary))
		if len(args) == 1 && args[0] == "--version" {
			return launch("/usr/bin/plutil", []string{"-extract", "CFBundleShortVersionString", "raw", "-o", "-", filepath.Join(contents, "Info.plist")}, nil)
		}
		for _, arg := range args {
			u, err := url.Parse(arg)
			if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
				return 1, fmt.Errorf("use HTTP(S) URLs or --version with Safari")
			}
		}
		return launch("/usr/bin/open", append([]string{"-a", filepath.Dir(contents)}, args...), nil)
	}
	args, err = profileArgs(b.app, "system", chromeProfile, args)
	if err != nil {
		return 1, err
	}
	return launch(binary, args, nil)
}
