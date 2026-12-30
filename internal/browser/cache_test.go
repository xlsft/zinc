package browser

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func fixtureFile(t *testing.T, path string, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0755); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyCache(t *testing.T) {
	root := filepath.Join(testHome(t), ".zinc", "cache")
	plat, err := platform()
	if err != nil {
		t.Fatal(err)
	}
	path := chromePaths(plat)[0]
	const want = "115.0.5790.170"
	fixtureFile(t, filepath.Join(root, want, path), "ok")
	fixtureFile(t, filepath.Join(root, "149.0.0.0.tmp", "extract", path), "partial")
	fixtureFile(t, filepath.Join(root, "150.0.0.0", "Chrome.txt"), "bogus")
	fixtureFile(t, filepath.Join(root, "151.0.0.0", path), "")
	fixtureFile(t, filepath.Join(root, "152.0.0.0.tmp", path), "partial")
	b, err := chromeBrowser()
	if err != nil {
		t.Fatal(err)
	}
	b.releases = func(context.Context, Manager) (map[string]string, error) {
		t.Fatal("unexpected network")
		return nil, nil
	}
	for _, arg := range []string{"latest", "115", "115.0.5790", want} {
		got, err := b.ensure(context.Background(), Manager{}, arg, true)
		if err != nil || got.version != want {
			t.Fatalf("resolve %q = %q, %v", arg, got, err)
		}
	}
	if got, err := b.ensure(context.Background(), Manager{}, want, false); err != nil || got.version != want {
		t.Fatalf("exact offline: %q, %v", got, err)
	}
}

func TestSelector(t *testing.T) {
	for _, s := range []string{"115", "chrome@115"} {
		b, q, err := selector(s, false)
		if err != nil || b.name != "chrome" || q != "115" {
			t.Fatalf("selector(%q) = %q %q %v", s, b.name, q, err)
		}
	}
	for _, s := range []string{"chrome@", "bad@stable", "@123"} {
		if _, _, err := selector(s, false); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}

func testHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	return dir
}
