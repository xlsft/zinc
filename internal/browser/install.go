package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/gofrs/flock"

	"github.com/xlsft/zinc/internal/storage"
)

func lockFile(name string) (*flock.Flock, error) {
	dir, err := storage.Dir()
	if err != nil {
		return nil, err
	}
	dir = filepath.Join(dir, "locks")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	return flock.New(filepath.Join(dir, name+".lock")), nil
}

// Runs and installs hold a shared lock. Prune must never remove their files.
func cacheLock(ctx context.Context, prune bool) (*flock.Flock, error) {
	l, err := lockFile("cache")
	if err != nil {
		return nil, err
	}
	if prune {
		ok, err := l.TryLock()
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("cache in use, close running browsers and retry")
		}
	} else if _, err := l.TryRLockContext(ctx, 50*time.Millisecond); err != nil {
		return nil, err
	}
	return l, nil
}

func publish(ctx context.Context, key, dir string, paths []string, prepare func(tmp, dest string) error) error {
	lock, err := lockFile(key)
	if err != nil {
		return err
	}
	if _, err := lock.TryLockContext(ctx, 50*time.Millisecond); err != nil {
		return err
	}
	defer lock.Close()
	// Another process may have completed the same download while we waited.
	if _, err := readyBinary(key, dir, paths); err == nil {
		return nil
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(parent, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dest := filepath.Join(tmp, "extract")
	if err := os.Mkdir(dest, 0755); err != nil {
		return err
	}
	if err := prepare(tmp, dest); err != nil {
		return err
	}
	if err := recordInstall(key, dest, paths); err != nil {
		return err
	}
	// Move an incomplete entry aside only after validating its replacement.
	old := filepath.Join(tmp, "previous")
	err = os.Rename(dir, old)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	moved := err == nil
	if err := os.Rename(dest, dir); err != nil {
		if moved {
			_ = os.Rename(old, dir)
		}
		return err
	}

	return nil
}

// The manifest is a completion marker, not a source of executable paths.
type manifest struct {
	Build    string `json:"build"`
	Platform string `json:"platform"`
	Binary   string `json:"binary"`
	Size     int64  `json:"size"`
}

func describeInstall(key, dir string, paths []string) (manifest, error) {
	path, err := executable(dir, paths)
	if err != nil {
		return manifest{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return manifest{}, err
	}
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return manifest{}, err
	}
	return manifest{key, runtime.GOOS + "/" + runtime.GOARCH, filepath.ToSlash(rel), info.Size()}, nil
}

func recordInstall(key, dir string, paths []string) error {
	data, err := describeInstall(key, dir, paths)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return storage.WriteAtomic(filepath.Join(dir, "zinc.json"), raw)
}

func readyBinary(key, dir string, paths []string) (string, error) {
	expected, err := describeInstall(key, dir, paths)
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "zinc.json"))
	if err != nil {
		return "", err
	}
	var got manifest
	if json.Unmarshal(raw, &got) != nil || got != expected {
		return "", fmt.Errorf("incomplete or changed installation %s", key)
	}
	return filepath.Join(dir, expected.Binary), nil
}
