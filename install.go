package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

func lockFile(name string) (*flock.Flock, error) {
	dir, err := zincDir()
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
func cacheLock(prune bool) (*flock.Flock, error) {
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
	} else if err := l.RLock(); err != nil {
		return nil, err
	}
	return l, nil
}

func publish(key, dir string, paths []string, prepare func(tmp, dest string) error) error {
	lock, err := lockFile(key)
	if err != nil {
		return err
	}
	if err := lock.Lock(); err != nil {
		return err
	}
	defer lock.Close()
	// Another process may have completed the same download while we waited.
	if _, err := executable(dir, paths); err == nil {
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
	if _, err := executable(dest, paths); err != nil {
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
	fmt.Fprintln(os.Stderr, "Installed in", dir)
	return nil
}
