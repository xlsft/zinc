package browser

import (
	"os"
	"path/filepath"

	"github.com/xlsft/zinc/internal/storage"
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
