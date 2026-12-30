package cli

import (
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/xlsft/zinc/internal/audit"
)

// The CI browser step populates the cache before enabling this test.
func TestBrowserAudits(t *testing.T) {
	if os.Getenv("ZINC_TEST_AUDITS") != "1" {
		t.Skip("requires installed Chrome Stable and Firefox ESR")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<!doctype html><html lang="en"><title>Zinc</title><body><main><h1>Page</h1><button></button><img src="/missing"></main><script>console.error("demo")</script></body></html>`)
	}))
	defer srv.Close()
	chrome := "chrome@stable"
	if os.Getenv("ZINC_TEST_SYSTEM_CHROME") == "true" {
		chrome = "chrome@system"
	}
	for _, browser := range []string{chrome, "firefox@esr"} {
		t.Run(browser, func(t *testing.T) {
			dir := t.TempDir()
			run := func(command, name string, code int, args ...string) string {
				t.Helper()
				file := filepath.Join(dir, name)
				cli := append([]string{command, srv.URL, "--browser", browser, "-o", file}, args...)
				if browser != "chrome@system" {
					cli = append(cli, "--cache")
				}
				if got, err := Run(cli); err != nil || got != code {
					t.Fatalf("%v: exit %d: %v", cli, got, err)
				}
				return file
			}
			read := func(path string, out any) {
				t.Helper()
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err = json.Unmarshal(b, out); err != nil {
					t.Fatal(err)
				}
			}
			var m audit.Metrics
			read(run("check", "check.json", 2, "--json", "--fail-on-console-error"), &m)
			if m.Errors == 0 || m.Failed == 0 || m.Broken != 1 || m.Requests < 2 {
				t.Fatal(m)
			}
			path := run("screenshot", "image.png", 0, "--width", "640", "--height", "480", "--wait", "main")
			file, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			img, err := png.DecodeConfig(file)
			if err != nil || img.Width != 640 || img.Height != 480 {
				t.Fatal(img, err)
			}
			var a audit.Accessibility
			read(run("a11y", "axe.json", 2, "--fail-on", "serious", "--json"), &a)
			for _, v := range a.Violations {
				if v.ID == "button-name" {
					return
				}
			}
			t.Fatal("missing button-name violation")
		})
	}
}
