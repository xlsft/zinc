package browser

import (
	"archive/tar"
	"compress/bzip2"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ulikunitz/xz"
)

func extractFirefox(path, dest string) error {
	switch filepath.Ext(path) {
	case ".dmg":
		return copyFirefoxApp(path, dest)
	case ".exe":
		tool, err := exec.LookPath("7z")
		if err != nil {
			return fmt.Errorf("install 7-Zip and add 7z to PATH to extract Firefox: %w", err)
		}
		return runTool(tool, "x", "-y", "-o"+dest, path, "core/*", "-r")
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	var reader io.Reader
	if strings.HasSuffix(path, ".xz") {
		reader, err = xz.ReaderConfig{DictCap: 64 << 20}.NewReader(file)
		if err != nil {
			return err
		}
	} else {
		reader = bzip2.NewReader(file)
	}
	return untar(reader, dest)
}

func untar(reader io.Reader, dest string) error {
	stream := tar.NewReader(reader)
	x := extraction{root: dest}
	for {
		h, err := stream.Next()
		if err == io.EOF {
			return x.finish()
		}
		if err != nil {
			return err
		}
		var content io.Reader = stream
		size := h.Size
		switch h.Typeflag {
		case tar.TypeDir, tar.TypeReg:
		case tar.TypeSymlink:
			content = strings.NewReader(h.Linkname)
			size = int64(len(h.Linkname))
		default:
			return fmt.Errorf("unsupported tar entry %q", h.Name)
		}
		if err := x.add(h.Name, h.FileInfo().Mode(), size, content); err != nil {
			return err
		}
	}
}

func runTool(name string, args ...string) error {
	if output, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, output)
	}
	return nil
}

func copyFirefoxApp(path, dest string) (err error) {
	mount, err := os.MkdirTemp("", "zinc-mount-")
	if err != nil {
		return err
	}
	defer os.Remove(mount)
	if err := runTool("/usr/bin/hdiutil", "attach", "-readonly", "-nobrowse", "-mountpoint", mount, path); err != nil {
		return err
	}
	defer func() {
		if detachErr := runTool("/usr/bin/hdiutil", "detach", mount); err == nil {
			err = detachErr
		}
	}()
	return runTool("/usr/bin/ditto", filepath.Join(mount, "Firefox.app"), filepath.Join(dest, "Firefox.app"))
}
