package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// zincDir returns ~/.zinc, creating it if necessary.
func zincDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	root := filepath.Join(home, ".zinc")
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", fmt.Errorf("cannot create zinc directory: %w", err)
	}
	return root, nil
}

// cacheRoot returns ~/.zinc/cache, creating it if necessary.
func cacheRoot() (string, error) {
	root, err := zincDir()
	if err != nil {
		return "", err
	}
	cache := filepath.Join(root, "cache")
	if err := os.MkdirAll(cache, 0755); err != nil {
		return "", fmt.Errorf("cannot create cache directory: %w", err)
	}
	return cache, nil
}

// Only accept known layouts. Walk each component without following symlinks.
func executable(root string, paths []string) (string, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("invalid installation directory %s", root)
	}
	for _, rel := range paths {
		path := root
		for _, part := range strings.Split(rel, "/") {
			path = filepath.Join(path, part)
			info, err = os.Lstat(path)
			if err != nil || info.Mode()&os.ModeSymlink != 0 {
				break
			}
		}
		if err == nil && info.Mode().IsRegular() && info.Size() > 0 && (runtime.GOOS == "windows" || info.Mode().Perm()&0111 != 0) {
			return path, nil
		}
	}
	return "", fmt.Errorf("browser executable missing or invalid in %s", root)
}

func versionDir(version string) (string, error) {
	if !chromeVersion(version) {
		return "", fmt.Errorf("invalid Chrome version %q", version)
	}
	root, err := cacheRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, version), nil
}

// isCached reports whether the given version is fully downloaded and extracted.
func isCached(version string) bool {
	dir, err := versionDir(version)
	if err != nil {
		return false
	}
	binary, err := findBinary(dir)
	if err != nil {
		return false
	}
	_, err = os.Stat(binary)
	return err == nil
}

// cachedVersions returns the versions fully downloaded in the cache.
func cachedVersions() ([]string, error) {
	root, err := cacheRoot()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("cannot read cache: %w", err)
	}
	var versions []string
	for _, e := range entries {
		if !e.IsDir() || !chromeVersion(e.Name()) {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if _, err := findBinary(dir); err != nil {
			continue
		}
		versions = append(versions, e.Name())
	}
	return versions, nil
}

func cmdCacheList() error {
	versions, err := cachedVersions()
	if err != nil {
		return err
	}
	sortStringsDesc(versions)
	if len(versions) == 0 {
		fmt.Println("Cache is empty")
		return nil
	}
	for _, v := range versions {
		fmt.Println(v)
	}
	return nil
}

func cmdCachePrune() error {
	lock, err := cacheLock(true)
	if err != nil {
		return err
	}
	defer lock.Close()
	root, err := cacheRoot()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("cannot read cache: %w", err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		path := filepath.Join(root, e.Name())
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("cannot remove %s: %w", path, err)
		}
		fmt.Println("removed", e.Name())
	}
	return nil
}
