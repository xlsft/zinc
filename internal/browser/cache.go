package browser

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/xlsft/zinc/internal/storage"
)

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

func Prune(removed func(string)) error {
	lock, err := cacheLock(context.Background(), true)
	if err != nil {
		return err
	}
	defer lock.Close()
	root, err := storage.CacheRoot()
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
		if removed != nil {
			removed(e.Name())
		}
	}
	return nil
}

func Cached() ([]string, error) {
	root, err := storage.CacheRoot()
	if err != nil {
		return nil, err
	}
	var names []string
	for name := range managed {
		names = append(names, name)
	}
	sort.Strings(names)
	var targets []string
	for _, name := range names {
		b, err := managed[name]()
		if err != nil {
			continue
		}
		versions, err := b.cached(root)
		if err != nil {
			return nil, err
		}
		sortStringsDesc(versions)
		for _, v := range versions {

			if name == "chrome" {
				targets = append(targets, v)
			} else {
				targets = append(targets, name+"@"+v)
			}
		}
	}
	return targets, nil
}
