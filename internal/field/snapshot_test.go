package field

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/xlsft/zinc/internal/storage"
)

func TestReportCrUX(t *testing.T) {
	testHome(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			URL, Origin, FormFactor string
			Metrics                 []string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Metrics) != 5 || r.Header.Get("X-Goog-Api-Key") != "test" {
			t.Error("malformed request", err)
		}
		if in.URL == "https://example.com/a" && in.FormFactor == "PHONE" {
			http.NotFound(w, r)
			return
		}
		if in.Origin != "https://example.com" && in.URL != "https://example.com/a" {
			t.Error("wrong scope")
		}
		fmt.Fprint(w, `{"record":{"collectionPeriod":{"firstDate":{"year":2026,"month":3,"day":1},"lastDate":{"year":2026,"month":3,"day":28}},"metrics":{"largest_contentful_paint":{"percentiles":{"p75":2500},"histogram":[{"density":0.8},{"density":0.2},{"density":0}]},"cumulative_layout_shift":{"percentiles":{"p75":"0.10"}}}}}`)
	}))
	defer s.Close()
	f, err := Collect(s.URL, "https://example.com/a#x", "test")
	if err != nil || len(f.Records) != 4 {
		t.Fatal(f, err)
	}
	row := f.Records[0]
	if row.Assessment() != "Passed (no INP)" || row.Period != "2026-03-01 – 2026-03-28" || row.Rows()[0].Good != "80.0%" || f.Records[1].Assessment() != "Insufficient data" {
		t.Fatal(f)
	}
	n := 201.
	row.Metrics["INP"] = distribution{P75: &n}
	if row.Assessment() != "Failed" {
		t.Fatal(row)
	}
	path := filepath.Join(t.TempDir(), "field.json")
	if err := storage.WriteJSON(path, f); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(path, "https://example.com/b"); err == nil {
		t.Fatal("accepted data for different URL")
	}
	if _, err := Read(path, "https://example.com/a"); err != nil {
		t.Fatal(err)
	}
}
