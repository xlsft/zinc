package main

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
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

// getDownloadURL finds the download URL for a given exact version and the current platform.
func getDownloadURL(version string) (string, error) {
	plat, err := platform()
	if err != nil {
		return "", err
	}
	data, err := fetchVersions()
	if err != nil {
		return "", err
	}
	for _, e := range data.Versions {
		if e.Version != version {
			continue
		}
		for _, d := range e.Downloads["chrome"] {
			if d.Platform == plat {
				return d.URL, nil
			}
		}
	}
	return "", fmt.Errorf("no download found for Chrome %s on %s", version, plat)
}

// downloadAndExtract fetches the requested Chrome version into the cache.
func downloadAndExtract(version string) error {
	url, err := getDownloadURL(version)
	if err != nil {
		return err
	}

	dir, err := versionDir(version)
	if err != nil {
		return err
	}

	tmpDir := filepath.Join(dir + ".tmp")
	if err := os.MkdirAll(tmpDir, 0755); err != nil {
		return fmt.Errorf("cannot create temp directory: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, "chrome.zip")
	fmt.Printf("Downloading Chrome %s...\n", version)
	if err := downloadFile(url, zipPath); err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := unzip(zipPath, extractDir); err != nil {
		return fmt.Errorf("extraction failed: %w", err)
	}

	// Move the extracted contents to the final cache directory.
	if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("cannot clean old cache entry: %w", err)
	}
	if err := os.Rename(extractDir, dir); err != nil {
		return fmt.Errorf("cannot move extracted chrome to cache: %w", err)
	}

	binary, err := findBinary(dir)
	if err != nil {
		return err
	}
	if err := os.Chmod(binary, 0755); err != nil {
		return fmt.Errorf("cannot make chrome executable: %w", err)
	}

	fmt.Printf("Chrome %s installed in %s\n", version, dir)
	return nil
}

func downloadFile(url, dst string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()

	total := resp.ContentLength
	var written int64
	var lastPct int64 = -1
	var lastMB int64 = -1
	buf := make([]byte, 32*1024)
	for {
		nr, rerr := resp.Body.Read(buf)
		if nr > 0 {
			_, werr := out.Write(buf[:nr])
			if werr != nil {
				return werr
			}
			written += int64(nr)
			if total > 0 {
				pct := 100 * written / total
				if pct != lastPct {
					lastPct = pct
					fmt.Fprintf(os.Stderr, "\r  %d / %d MB (%d%%)", written/1024/1024, total/1024/1024, pct)
				}
			} else {
				mb := written / 1024 / 1024
				if mb != lastMB {
					lastMB = mb
					fmt.Fprintf(os.Stderr, "\r  %d MB", mb)
				}
			}
		}
		if rerr != nil {
			if rerr == io.EOF {
				break
			}
			return rerr
		}
	}
	fmt.Fprintln(os.Stderr)
	return nil
}

func unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, f := range r.File {
		path := filepath.Join(dest, f.Name)
		// Prevent zip-slip: the cleaned path must stay inside dest.
		if !strings.HasPrefix(filepath.Clean(path)+string(os.PathSeparator), filepath.Clean(dest)+string(os.PathSeparator)) {
			continue
		}

		info := f.FileInfo()
		if info.IsDir() {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}

		mode := info.Mode()
		if mode == 0 {
			mode = 0644
		}
		// Ensure binaries are executable.
		if isExecutablePath(path) {
			mode |= 0111
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, mode)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func isExecutablePath(p string) bool {
	base := filepath.Base(p)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Ext(base), ".exe")
	}
	// Mark the main Mac binary executable; the zip often does not carry Unix permissions.
	if strings.Contains(filepath.ToSlash(filepath.Dir(p)), "Contents/MacOS/") {
		return true
	}
	return strings.EqualFold(base, "chrome") || strings.Contains(base, "Chrome")
}

// findBinary locates the Chrome executable inside an extracted cache directory.
func findBinary(root string) (string, error) {
	plat, err := platform()
	if err != nil {
		return "", err
	}

	switch plat {
	case "linux64":
		for _, name := range []string{"chrome", "google-chrome"} {
			p := filepath.Join(root, "chrome-linux64", name)
			if exists(p) {
				return p, nil
			}
		}
	case "mac-x64", "mac-arm64":
		// Chrome for Testing mac bundles are named "Google Chrome for Testing.app".
		// The main executable is at .../Contents/MacOS/<app name>.
		matches, _ := filepath.Glob(filepath.Join(root, "chrome-mac-*", "*.app", "Contents", "MacOS", "*"))
		for _, m := range matches {
			appDir := filepath.Dir(filepath.Dir(filepath.Dir(m)))
			appName := strings.TrimSuffix(filepath.Base(appDir), ".app")
			if filepath.Base(m) == appName && exists(m) {
				return m, nil
			}
		}
	case "win32":
		for _, dir := range []string{"chrome-win32", "chrome-win"} {
			p := filepath.Join(root, dir, "chrome.exe")
			if exists(p) {
				return p, nil
			}
		}
	case "win64":
		for _, dir := range []string{"chrome-win64", "chrome-win"} {
			p := filepath.Join(root, dir, "chrome.exe")
			if exists(p) {
				return p, nil
			}
		}
	}

	// Fallback: walk the tree looking for a likely executable.
	var found string
	walkErr := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		base := filepath.Base(path)
		if runtime.GOOS == "windows" {
			if strings.EqualFold(base, "chrome.exe") {
				found = path
				return filepath.SkipDir
			}
		} else {
			if strings.EqualFold(base, "chrome") || strings.Contains(base, "Chrome") {
				found = path
				return filepath.SkipDir
			}
		}
		return nil
	})
	if walkErr != nil {
		return "", walkErr
	}
	if found == "" {
		return "", fmt.Errorf("chrome binary not found in %s", root)
	}
	return found, nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func cmdInstall(versionArg string) error {
	version, err := resolveVersion(versionArg)
	if err != nil {
		return err
	}
	if isCached(version) {
		fmt.Printf("Chrome %s is already installed\n", version)
		return nil
	}
	return downloadAndExtract(version)
}

func cmdRun(versionArg string, args []string, cacheOnly bool) (int, error) {
	var version string
	var err error
	if cacheOnly {
		version, err = resolveCachedVersion(versionArg)
	} else {
		version, err = resolveVersion(versionArg)
	}
	if err != nil {
		return 1, err
	}
	if !cacheOnly && !isCached(version) {
		if err := downloadAndExtract(version); err != nil {
			return 1, err
		}
	}
	binary, err := findBinaryForVersion(version)
	if err != nil {
		return 1, err
	}
	return execChrome(binary, args)
}

func findBinaryForVersion(version string) (string, error) {
	dir, err := versionDir(version)
	if err != nil {
		return "", err
	}
	return findBinary(dir)
}

func execChrome(binary string, args []string) (int, error) {
	cmd := exec.Command(binary, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigCh)

	if err := cmd.Start(); err != nil {
		return 1, fmt.Errorf("failed to start chrome: %w", err)
	}

	go func() {
		for sig := range sigCh {
			if cmd.Process == nil {
				continue
			}
			if runtime.GOOS == "windows" {
				_ = cmd.Process.Kill()
			} else {
				_ = cmd.Process.Signal(sig)
			}
		}
	}()

	if err := cmd.Wait(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}
