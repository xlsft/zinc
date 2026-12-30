package browser

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/xlsft/zinc/internal/storage"
)

func TestLocalBrowsersStayOutsideCache(t *testing.T) {
	home := testHome(t)
	for name := range localBrowsers {
		if _, err := (Manager{}).Install(context.Background(), name); err == nil {
			t.Fatalf("accepted install %s", name)
		}
		if _, err := (Manager{}).Run(context.Background(), name, nil, true, nil); err == nil {
			t.Fatalf("accepted cached run %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".zinc")); !os.IsNotExist(err) {
		t.Fatal("unexpected cache access")
	}
}

func TestChromiumDiscovery(t *testing.T) {
	home := testHome(t)
	t.Setenv("PATH", home)
	t.Setenv("ProgramFiles(x86)", home)
	var path string
	switch runtime.GOOS {
	case "linux":
		path = filepath.Join(home, "chromium")
	case "windows":
		path = filepath.Join(home, "Chromium", "Application", "chrome.exe")
	case "darwin":
		path = filepath.Join(home, "Applications", "Chromium.app", "Contents", "MacOS", "Chromium")
	}
	fixtureFile(t, path, "fixture")
	got, err := localBrowsers["chromium@system"].locate()
	if err != nil || got == "" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestChromeListKeepsManagedCatalog(t *testing.T) {
	testHome(t)
	dir, err := storage.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "versions.json"), []byte(`{"versions":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = (Manager{}).List(context.Background(), "chrome"); err != nil {
		t.Fatal(err)
	}
	b, query, err := selector("chrome", true)
	if err != nil || b.name != "chrome" || query != "" {
		t.Fatal(query, err)
	}
}
