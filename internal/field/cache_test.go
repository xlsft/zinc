package field

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xlsft/zinc/internal/browser"
)

func TestSharedFieldCache(t *testing.T) {
	home := testHome(t)
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method == "POST" {
			fmt.Fprint(w, `{"record":{"metrics":{"largest_contentful_paint":{"percentiles":{"p75":2000}}}}}`)
			return
		}
		fmt.Fprint(w, psiFixture)
	}))
	defer s.Close()
	const target = "https://example.com/a?x=private"
	get := func(key string, mobile bool, want float64, count int32) {
		t.Helper()
		v, err := FetchVitals(s.URL, target+"#anchor", key, mobile)
		if err != nil || v.LCP == nil || *v.LCP != want || calls.Load() != count {
			t.Fatalf("got %+v %v hits=%d, want %d", v, err, calls.Load(), count)
		}
	}
	get("", false, 1674, 1)
	entries, err := filepath.Glob(filepath.Join(home, ".zinc", "cache", "field", "*.json"))
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	path := entries[0]
	age := func(hours int) {
		t.Helper()
		tm := time.Now().Add(-time.Duration(hours) * time.Hour)
		if err := os.Chtimes(path, tm, tm); err != nil {
			t.Fatal(err)
		}
	}
	age(23)
	get("", false, 1674, 1)
	age(24)
	get("", false, 1674, 2)
	if err = os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	get("", false, 1674, 3)
	report, err := Collect(s.URL, target, "")
	if err != nil || len(report.Records) != 4 || len(report.Records[2].Metrics) == 0 || calls.Load() != 4 {
		t.Fatal(report, err, calls.Load())
	}
	get("", true, 1674, 4)
	get("private-key", true, 2000, 5)
	get("private-key", true, 2000, 5)
	if _, err = Collect(s.URL, target, "private-key"); err != nil || calls.Load() != 8 {
		t.Fatal(err, calls.Load())
	}
	get("private-key", false, 2000, 8)
	entries, _ = filepath.Glob(filepath.Join(filepath.Dir(path), "*.json"))
	for _, entry := range entries {
		b, err := os.ReadFile(entry)
		if err != nil || bytes.Contains(b, []byte("private")) || bytes.Contains(b, []byte("example.com")) {
			t.Fatal("unsafe cache", err)
		}
	}
	if err = browser.Prune(nil); err != nil {
		t.Fatal(err)
	}
	get("", false, 1674, 9)
}

func TestQuotaDoesNotPoisonCache(t *testing.T) {
	testHome(t)
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Query().Get("strategy") == "desktop" {
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, psiFixture)
	}))
	defer s.Close()
	const target = "https://example.com/"
	if _, err := FetchVitals(s.URL, target, "", true); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		f, err := Collect(s.URL, target, "")
		if !errors.Is(err, ErrQuota) || len(f.Records) != 2 || f.Records[0].Device != "PHONE" {
			t.Fatal(f, err)
		}
	}
	if calls.Load() != 3 {
		t.Fatal(calls.Load())
	}
}

func testHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	return dir
}
