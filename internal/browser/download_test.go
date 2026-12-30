package browser

import (
	"context"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/xlsft/zinc/internal/storage"
)

func TestCatalogCache(t *testing.T) {
	path := filepath.Join(testHome(t), ".zinc")
	if _, err := storage.Dir(); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"first", "next"} {
		if err := storage.WriteAtomic(filepath.Join(path, "index.json"), []byte(`"`+value+`"`)); err != nil {
			t.Fatal(err)
		}
		if got, err := catalog[string](context.Background(), Manager{}, "index.json", "invalid"); err != nil || got != value {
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
