package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLocalBrowsersStayOutsideCache(t *testing.T) {
	home := testHome(t)
	for name := range localBrowsers {
		if err := cmdInstall(name); err == nil {
			t.Fatalf("accepted install %s", name)
		}
		if _, err := cmdRun(name, nil, true); err == nil {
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
