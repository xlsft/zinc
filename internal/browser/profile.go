package browser

import (
	"github.com/xlsft/zinc/internal/storage"
	"os"
	"path/filepath"
)

func profileArgs(name, version string, profile func([]string, string) []string, args []string) ([]string, error) {
	root, err := storage.Dir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, "profiles", name, version)
	withProfile := profile(args, path)
	if len(withProfile) != len(args) {
		if err := os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
	}
	return withProfile, nil
}
