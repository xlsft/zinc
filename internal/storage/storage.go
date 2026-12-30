// Package storage owns Zinc's data directories and atomic file writes.
package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Dir returns ~/.zinc, creating it if necessary.
func Dir() (string, error) {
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

// CacheRoot returns ~/.zinc/cache, creating it if necessary.
func CacheRoot() (string, error) {
	root, err := Dir()
	if err != nil {
		return "", err
	}
	cache := filepath.Join(root, "cache")
	if err := os.MkdirAll(cache, 0755); err != nil {
		return "", fmt.Errorf("cannot create cache directory: %w", err)
	}
	return cache, nil
}

// WriteAtomic publishes a complete file in a single rename.
func WriteAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".zinc-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}

// JSON returns Zinc's indented, newline-terminated JSON representation.
func JSON(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func WriteJSON(path string, v any) error {
	data, err := JSON(v)
	if err != nil {
		return err
	}
	return WriteAtomic(path, data)
}
