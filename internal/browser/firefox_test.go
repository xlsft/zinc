package browser

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha512"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFirefoxReleases(t *testing.T) {
	root := filepath.Join(testHome(t), ".zinc")
	fixtureFile(t, filepath.Join(root, "firefox.json"), `{"releases":{"firefox-140.0":{},"firefox-140.0.1":{},"firefox-140.12.0esr":{},"firefox-141.0b1":{},"firefox-60.0":{}}}`)
	b, query, err := selector("firefox@140", false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := b.releases(context.Background(), Manager{})
	if err != nil || len(data) != 3 {
		t.Fatalf("releases: %v, %v", data, err)
	}
	b.install = func(_ context.Context, _ Manager, version, source, tmp, dest string) error {
		fixtureFile(t, filepath.Join(dest, b.paths[0]), "browser")
		return nil
	}
	for arg, want := range map[string]string{query: "140.0.1", "140.0": "140.0", "latest": "140.0.1"} {
		build, err := b.ensure(context.Background(), Manager{}, arg, false)
		got := build.version
		if err != nil || got != want {
			t.Fatalf("%s -> %s, %v", arg, got, err)
		}
	}
	fixtureFile(t, filepath.Join(root, "firefox-channels.json"), `{"FIREFOX_ESR":"140.12.0esr"}`)
	b.install = func(_ context.Context, _ Manager, version, source, tmp, dest string) error {
		if source != firefoxArchive+"140.12.0esr/" {
			t.Fatalf("source %s", source)
		}
		fixtureFile(t, filepath.Join(dest, b.paths[0]), "browser")
		return nil
	}
	for _, offline := range []bool{false, true} {
		got, err := b.ensure(context.Background(), Manager{}, "esr", offline)
		if err != nil || got.version != "140.12.0esr" {
			t.Fatalf("ESR: %v, %v", got, err)
		}
	}
	if _, err := b.ensure(context.Background(), Manager{}, "140.0.2", true); err == nil {
		t.Fatal("used wrong release")
	}
}

func TestFirefoxPackage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "archive")
	fixtureFile(t, path, "data")
	hash := fmt.Sprintf("%x", sha512.Sum512([]byte("data")))
	if verifyFirefox(path, hash) != nil || verifyFirefox(path, "bad") == nil {
		t.Fatal("checksum verification failed")
	}
	for target, name := range map[string]string{"darwin/arm64": "Firefox 140.0.dmg", "windows/amd64": "Firefox Setup 140.0.exe", "linux/amd64": "firefox-140.0.tar.xz", "linux/arm64": "firefox-140.0.tar.bz2"} {
		f := firefoxTargets[target]
		sums := []byte(hash + "  " + f.platform + "/en-US/" + name + "\n")
		got, checksum, err := f.artifact("140.0", sums)
		if err != nil || checksum != hash || strings.Contains(got, " ") || !strings.HasPrefix(got, f.platform+"/en-US/") {
			t.Fatalf("%s: %q, %v", target, got, err)
		}
		if _, _, err := f.artifact("140.1", sums); err == nil {
			t.Fatal("picked wrong version")
		}
	}
}

func TestFirefoxTar(t *testing.T) {
	var data bytes.Buffer
	w := tar.NewWriter(&data)
	if err := w.WriteHeader(&tar.Header{Name: "firefox/firefox", Size: 2, Mode: 0755}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("ok")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := untar(&data, root); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "firefox", "firefox")); err != nil || string(raw) != "ok" {
		t.Fatal(err)
	}
}

func TestFirefoxProfile(t *testing.T) {
	if got := firefoxProfile([]string{"--version"}, "dir"); !slices.Equal(got, []string{"--new-instance", "--profile", "dir", "--version"}) {
		t.Fatal(got)
	}
	for _, args := range [][]string{{"--profile", "custom"}, {"-P", "my profile"}, {"--profile=custom"}} {
		if !slices.Equal(firefoxProfile(args, "ignored"), args) {
			t.Fatal("changed explicit profile")
		}
	}
}

func TestOfflineESROnly(t *testing.T) {
	root := filepath.Join(testHome(t), ".zinc", "cache")
	b, err := firefoxBrowser()
	if err != nil {
		t.Fatal(err)
	}
	const v = "140.12.0esr"
	fixtureFile(t, filepath.Join(b.root(root), v, b.paths[0]), "browser")
	if err := recordInstall("firefox-"+v, filepath.Join(b.root(root), v), b.paths); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{v, "140", "latest"} {
		got, err := b.ensure(context.Background(), Manager{}, query, true)
		if err != nil || got.version != v {
			t.Fatalf("offline %s: %v %v", query, got, err)
		}
	}
}
