package main

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

const psiFixture = `{
 "loadingExperience":{"metrics":{
 "CUMULATIVE_LAYOUT_SHIFT_SCORE":{"percentile":8,"distributions":[{"proportion":0.9},{"proportion":0.1},{"proportion":0}]},
 "LARGEST_CONTENTFUL_PAINT_MS":{"percentile":1674},"INTERACTION_TO_NEXT_PAINT":{"percentile":143},
 "FIRST_CONTENTFUL_PAINT_MS":{"percentile":1100},"EXPERIMENTAL_TIME_TO_FIRST_BYTE":{"percentile":500}}},
 "originLoadingExperience":{"metrics":{"LARGEST_CONTENTFUL_PAINT_MS":{"percentile":1211},"CUMULATIVE_LAYOUT_SHIFT_SCORE":{"percentile":0}}}}`

func TestPageSpeedProfiles(t *testing.T) {
	testHome(t)
	t.Setenv("CRUX_API_KEY", "  ")
	if endpoint, key := fieldProvider(); endpoint != pageSpeedEndpoint || key != "" {
		t.Fatal("expected public PSI")
	}
	t.Setenv("CRUX_API_KEY", "testing")
	if endpoint, key := fieldProvider(); endpoint != cruxEndpoint || key != "testing" {
		t.Fatal("expected direct CrUX")
	}
	const target = "https://example.com/a?x=1&y=2"
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.Method != "GET" || q.Get("url") != target || q.Has("key") || r.Header.Get("X-Goog-Api-Key") != "" {
			t.Error("unexpected PSI request")
		}
		switch q.Get("strategy") {
		case "desktop":
			fmt.Fprint(w, psiFixture)
		case "mobile":
			fmt.Fprint(w, `{"loadingExperience":{"origin_fallback":true,"metrics":{"LARGEST_CONTENTFUL_PAINT_MS":{"percentile":2000}}}}`)
		default:
			t.Error("missing strategy")
		}
	}))
	defer s.Close()
	f, err := collectField(s.URL, target+"#tab", "")
	if err != nil || len(f.Records) != 4 {
		t.Fatal(err, f)
	}
	page, phone, origin, phoneOrigin := f.Records[0], f.Records[1], f.Records[2], f.Records[3]
	if len(page.Metrics) != 5 || page.Assessment() != "Passed" || page.Rows()[2].Good != "90.0%" || *page.Metrics["CLS"].P75 != 0.08 || *origin.Metrics["CLS"].P75 != 0 {
		t.Fatal(f)
	}
	if len(phone.Metrics) != 0 || *phoneOrigin.Metrics["LCP"].P75 != 2000 {
		t.Fatal("origin incorrectly attributed", f)
	}
	v, err := fieldVitals(s.URL, target, "", false)
	if err != nil || v.Source != "PageSpeed Insights / CrUX p75" || *v.INP != 143 || *v.LCP != 1674 {
		t.Fatal(v, err)
	}
	if _, err = fieldVitals(s.URL, target, "", true); !errors.Is(err, errNoField) {
		t.Fatal(err)
	}
}
func TestFieldQuotaAndMissingData(t *testing.T) {
	testHome(t)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/empty":
			fmt.Fprint(w, `{"lighthouseResult":{"audits":{}}}`)
		case "/partial":
			if r.URL.Query().Get("strategy") == "desktop" {
				fmt.Fprint(w, psiFixture)
				return
			}
			w.WriteHeader(429)
		default:
			w.WriteHeader(429)
		}
	}))
	defer s.Close()
	const target = "https://example.com"
	if _, err := collectField(s.URL+"/empty", target, ""); !errors.Is(err, errNoField) {
		t.Fatal(err)
	}
	if f, err := collectField(s.URL+"/partial", target, ""); !errors.Is(err, errFieldQuota) || len(f.Records) != 2 {
		t.Fatal(f, err)
	}
	for _, key := range []string{"", "testing"} {
		if _, err := collectField(s.URL, target, key); !errors.Is(err, errFieldQuota) {
			t.Fatal(err)
		}
	}
}
func TestLocalFieldTargets(t *testing.T) {
	for _, raw := range []string{"http://localhost:3000", "http://[::1]", "https://192.168.0.1/", "http://test.local/"} {
		if _, err := fieldURL(raw); err == nil {
			t.Fatal(raw)
		}
	}
}
