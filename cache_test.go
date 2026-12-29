package main

import (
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
	for _, arg := range []string{"latest", "115", "115.0.5790", want} {
		got, err := resolveCachedVersion(arg)
		if err != nil || got != want {
			t.Fatalf("resolve %q = %q, %v", arg, got, err)
		}
	}
	if got, err := resolveVersion(want); err != nil || got != want {
		t.Fatalf("exact offline: %q, %v", got, err)
	}
}
