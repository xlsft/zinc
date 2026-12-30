package field

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFieldVitals(t *testing.T) {
	testHome(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Goog-Api-Key") != "testing" || r.URL.RawQuery != "" {
			t.Error("expected key in header only")
		}
		fmt.Fprint(w, `{"record":{"metrics":{"largest_contentful_paint":{"percentiles":{"p75":1030}},"cumulative_layout_shift":{"percentiles":{"p75":"0.08"}}}}}`)
	}))
	defer s.Close()
	v, err := FetchVitals(s.URL, "https://example.com", "testing", true)
	if err != nil || v.INP != nil || v.CLS == nil || *v.CLS != 0.08 || v.LCP == nil || *v.LCP != 1030 || v.Device != "PHONE" {
		t.Fatal(v, err)
	}
}
