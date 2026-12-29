package main

import (
	"net/url"
	"path/filepath"
	"testing"
)

func TestCatalogCache(t *testing.T) {
	path := filepath.Join(testHome(t), ".zinc")
	if _, err := zincDir(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"first", "next"} {
		if err := writeAtomic(filepath.Join(path, "index.json"), []byte(`"`+value+`"`)); err != nil {
			t.Fatal(err)
		}
		if got, err := catalog[string]("index.json", "invalid"); err != nil || got != value {
			t.Fatalf("catalog = %q, %v", got, err)
		}
	}
}
func TestDownloadSource(t *testing.T) {
	for _, source := range []string{"http://storage.googleapis.com/a", "https://example.com/", "https://storage.googleapis.com@example.com/"} {
		u, err := url.Parse(source)
		if err != nil || trustedSource(u) {
			t.Fatalf("source %s, %v", source, err)
		}
	}
}
