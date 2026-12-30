package browser

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUnzipFrameworkLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("macOS frameworks use symlinks")
	}
	root := t.TempDir()
	src := filepath.Join(root, "chrome.zip")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for _, entry := range []struct {
		name, data string
		mode       os.FileMode
	}{
		{"Versions/Current", "115", os.ModeSymlink | 0777},
		{"Versions/115/Chrome", "binary", 0755},
	} {
		h := &zip.FileHeader{Name: entry.name}
		h.SetMode(entry.mode)
		out, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = out.Write([]byte(entry.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := unzip(src, root); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "Versions", "Current", "Chrome"))
	if err != nil || string(data) != "binary" {
		t.Fatalf("symlink: %q, %v", data, err)
	}
}

func TestArchiveLimits(t *testing.T) {
	x := extraction{root: t.TempDir()}
	for _, name := range []string{"../outside", "/absolute", "bad/../path", "C:\\invalid"} {
		if err := x.add(name, 0644, 0, strings.NewReader("")); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	if err := x.add("link", os.ModeSymlink, 4, strings.NewReader("../x")); err == nil {
		t.Fatal("accepted outside link")
	}
	if err := x.add("huge", 0644, maxExtracted+1, strings.NewReader("")); err == nil {
		t.Fatal("accepted oversized file")
	}
}
