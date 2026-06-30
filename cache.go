package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// cacheRoot returns ~/.zinc/cache, creating it if necessary.
func cacheRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("cannot determine home directory: %w", err)
	}
	root := filepath.Join(home, ".zinc", "cache")
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", fmt.Errorf("cannot create cache directory: %w", err)
	}
	return root, nil
}

func versionDir(version string) (string, error) {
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

func cmdCacheList() error {
	root, err := cacheRoot()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("cannot read cache: %w", err)
	}
	var versions []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(root, e.Name())
		if _, err := findBinary(dir); err != nil {
			continue
		}
		versions = append(versions, e.Name())
	}
	sort.Strings(versions)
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
