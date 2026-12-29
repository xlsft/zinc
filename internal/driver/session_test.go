package driver

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<!doctype html><title>Go</title><p>Fixture</p>")
	}))
	defer server.Close()
	for _, name := range []string{"ZINC_TEST_CHROME", "ZINC_TEST_FIREFOX"} {
		t.Run(name, func(t *testing.T) {
			path := os.Getenv(name)
			if path == "" {
				t.Skip("requires browser executable")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			s, err := Start(ctx, path, name == "ZINC_TEST_FIREFOX", false)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err = s.Viewport(640, 480, false, false); err != nil {
				t.Fatal(err)
			}
			if err = s.Navigate(server.URL); err != nil {
				t.Fatal(err)
			}
			var title string
			if err = s.Eval("document.title", &title); err != nil || title != "Go" {
				t.Fatal(title, err)
			}
			data, err := s.Screenshot("png", false, nil)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil || img.Width != 640 || img.Height != 480 {
				t.Fatal(img, err)
			}
		})
	}
}

func TestDisposableKeychain(t *testing.T) {
	for _, visible := range []bool{false, true} {
		if slices.Contains(sessionArgs("tmp", false, visible), "--use-mock-keychain") != (runtime.GOOS == "darwin") {
			t.Fatal("incorrect keychain selection")
		}
		if slices.Contains(sessionArgs("tmp", true, visible), "--use-mock-keychain") {
			t.Fatal("Chrome flag sent to Firefox")
		}
	}
}
