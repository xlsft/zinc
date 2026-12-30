package browser

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxExtracted = 2 << 30
	maxEntries   = 50000
)

// Extract into a private, empty directory. Create links last so a subsequent
// archive entry can never write through one of them.
type extraction struct {
	root    string
	total   int64
	entries int
	links   map[string]string
}

func localPath(name string) bool {
	return filepath.IsLocal(name) && !strings.ContainsAny(name, "\\:") &&
		!strings.Contains("/"+name+"/", "/../")
}

func (x *extraction) add(name string, mode os.FileMode, size int64, r io.Reader) error {
	x.entries++
	if x.entries > maxEntries || size < 0 || size > maxExtracted-x.total {
		return errors.New("archive exceeds extraction limits")
	}
	x.total += size
	if !localPath(name) {
		return fmt.Errorf("invalid archive path %q", name)
	}
	dst := filepath.Join(x.root, filepath.FromSlash(name))
	if mode.IsDir() {
		return os.MkdirAll(dst, 0755)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	if mode&os.ModeSymlink != 0 {
		if size > 4096 {
			return errors.New("link target too long")
		}
		target, err := io.ReadAll(io.LimitReader(r, size+1))
		if err != nil {
			return err
		}
		if int64(len(target)) != size || !localPath(string(target)) {
			return fmt.Errorf("invalid link target for %s", name)
		}
		if x.links == nil {
			x.links = make(map[string]string)
		}
		x.links[dst] = string(target)
		return nil
	}
	if !mode.IsRegular() {
		return fmt.Errorf("unexpected archive entry %s", name)
	}
	perm := os.FileMode(0644)
	if mode.Perm()&0111 != 0 {
		perm = 0755
	}
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(r, size+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("invalid size for %s", name)
	}
	return closeErr
}

func (x *extraction) finish() error {
	for name, target := range x.links {
		if err := os.Symlink(target, name); err != nil {
			return err
		}
	}
	return nil
}

func unzip(src, dest string) error {
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()
	x := extraction{root: dest}
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = x.add(f.Name, f.Mode(), int64(f.UncompressedSize64), rc)
		rc.Close()
		if err != nil {
			return err
		}
	}
	return x.finish()
}
