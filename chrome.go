package main

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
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

func findBinary(root string) (string, error) {
	plat, err := platform()
	if err != nil {
		return "", err
	}
	return executable(root, chromePaths(plat))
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
