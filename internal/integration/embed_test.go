package integration_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xlsft/zinc"
)

func TestRejectBeforeResolvingBrowser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := zinc.Install(ctx, "chrome@stable"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := zinc.Check(ctx, "example.com", zinc.Options{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, o := range []zinc.ScreenshotOptions{
		{Full: true, Selector: "main"}, {Format: "svg"}, {Options: zinc.Options{Width: 100000}},
	} {
		if _, err := zinc.Screenshot(context.Background(), "example.com", o); err == nil {
			t.Fatalf("accepted invalid options %+v", o)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".zinc")); !os.IsNotExist(err) {
		t.Fatal("invalid or cancelled call touched the cache")
	}
}

func TestEmbeddedBrowser(t *testing.T) {
	if os.Getenv("ZINC_TEST_AUDITS") != "1" {
		t.Skip("requires a browser")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `<!doctype html><title>Fixture</title><main style="width:120px;height:80px"><button></button></main><script>console.error("example")</script>`)
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	opts := zinc.Options{Browser: "chrome@stable", Cached: true, Wait: "main"}
	if os.Getenv("ZINC_TEST_SYSTEM_CHROME") == "true" {
		opts.Browser = "chrome@system"
		opts.Cached = false
	}
	m, err := zinc.Check(ctx, server.URL, opts)
	if err != nil || m.Errors != 1 || m.Viewport != "1440x900" || m.Requests < 1 {
		t.Fatalf("metrics: %+v, %v", m, err)
	}
	data, err := zinc.Screenshot(ctx, server.URL, zinc.ScreenshotOptions{Options: opts, Selector: "main"})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || img.Width != 120 || img.Height != 80 {
		t.Fatalf("PNG: %+v, %v", img, err)
	}

	result, err := zinc.Accessibility(ctx, server.URL, opts, "main")
	if err != nil {
		t.Fatal(err)
	}
	for _, violation := range result.Violations {
		if violation.ID == "button-name" && len(violation.Nodes) > 0 {
			return
		}
	}
	t.Fatalf("expected an unlabeled button: %+v", result)
}

// Cancel after the server sees the request, while the driver is waiting for
// navigation. This covers a live browser rather than a pre-cancelled context.
func TestEmbeddedCancellation(t *testing.T) {
	if os.Getenv("ZINC_TEST_AUDITS") != "1" {
		t.Skip("requires a browser")
	}
	temp := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, temp)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cancel()
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer server.Close()
	opts := zinc.Options{Browser: "chrome@stable", Cached: true}
	if os.Getenv("ZINC_TEST_SYSTEM_CHROME") == "true" {
		opts.Browser = "chrome@system"
		opts.Cached = false
	}
	if _, err := zinc.Check(ctx, server.URL, opts); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected caller cancellation, got %v", err)
	}
	profiles, err := filepath.Glob(filepath.Join(temp, "zinc-audit-*"))
	if err != nil || len(profiles) != 0 {
		t.Fatalf("temporary profiles left after cancellation: %v %v", profiles, err)
	}
}
