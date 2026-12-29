package main

import (
	"os"
	"path/filepath"
	"testing"
)

func testHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	return dir
}

func TestPruneArguments(t *testing.T) {
	marker := filepath.Join(testHome(t), ".zinc", "cache", "115.0.0.1")
	if err := os.MkdirAll(marker, 0755); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--help", "-h", "unknown", "--dry-run"} {
		code, err := runCLI([]string{"cache", "prune", flag})
		if (code == 0 && err == nil) != help(flag) {
			t.Fatalf("prune %q returned %d, %v", flag, code, err)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("prune %q removed cache", flag)
		}
	}
	if _, err := runCLI([]string{"cache", "prune"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("prune did not clear cache")
	}
}
