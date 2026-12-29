package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestChromeProfiles(t *testing.T) {
	home := testHome(t)
	for _, v := range []string{"115.0.0.1", "116.0.0.2"} {
		args, err := profileArgs("chrome", v, chromeProfile, []string{"--help"})
		path := filepath.Join(home, ".zinc", "profiles", "chrome", v)
		if err != nil || !slices.Equal(args, []string{"--user-data-dir=" + path, "--help"}) {
			t.Fatalf("args: %q, %v", args, err)
		}
		if err := cmdCachePrune(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"--user-data-dir=custom"}, {"--user-data-dir", "custom", "--version"}} {
		if got := chromeProfile(args, "ignored"); !slices.Equal(got, args) {
			t.Errorf("changed custom profile %q", got)
		}
	}
}
