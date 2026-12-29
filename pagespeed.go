package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const pageSpeedEndpoint = "https://www.googleapis.com/pagespeedonline/v5/runPagespeed"

var errFieldQuota = errors.New("field data quota exhausted at Google (HTTP 429)")

// A single PSI request can return both page and origin data for one device.
type fieldResult struct {
	Metrics map[string]distribution
	Origin  map[string]distribution
	Period  json.RawMessage
}

type psiExperience struct {
	OriginFallback bool `json:"origin_fallback"`
	Fallback       bool `json:"originFallback"`
	Metrics        map[string]struct {
		Percentile    *float64
		Distributions []struct{ Proportion float64 }
	}
}

func (e psiExperience) values() map[string]distribution {
	values := make(map[string]distribution)
	for id, name := range map[string]string{
		"FIRST_CONTENTFUL_PAINT_MS": "FCP", "LARGEST_CONTENTFUL_PAINT_MS": "LCP",
		"CUMULATIVE_LAYOUT_SHIFT_SCORE": "CLS", "INTERACTION_TO_NEXT_PAINT": "INP",
		"EXPERIMENTAL_TIME_TO_FIRST_BYTE": "TTFB",
	} {
		m := e.Metrics[id]
		if m.Percentile == nil || *m.Percentile < 0 {
			continue
		}
		p := *m.Percentile
		// PSI represents CLS in hundredths. CrUX and Zinc use the unitless score.
		if name == "CLS" {
			p /= 100
		}
		d := distribution{P75: &p}
		if len(m.Distributions) == 3 {
			for _, bin := range m.Distributions {
				d.Shares = append(d.Shares, bin.Proportion)
			}
		}
		values[name] = d
	}
	return values
}

func queryPageSpeed(endpoint, target, device string) (fieldResult, error) {
	var result fieldResult
	strategy := "desktop"
	if device == "PHONE" {
		strategy = "mobile"
	}
	q := url.Values{"strategy": {strategy}, "url": {target}, "fields": {"loadingExperience,originLoadingExperience"}}
	client := http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(endpoint + "?" + q.Encode())
	if err != nil {
		// Avoid printing the requested URL (including any query string) in errors.
		return result, errors.New("PageSpeed Insights request failed")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return result, errFieldQuota
	}
	if res.StatusCode != http.StatusOK {
		return result, fmt.Errorf("PageSpeed Insights returned HTTP %d", res.StatusCode)
	}
	var data struct{ LoadingExperience, OriginLoadingExperience psiExperience }
	if err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&data); err != nil {
		return result, fmt.Errorf("invalid PageSpeed response: %w", err)
	}
	result.Origin = data.OriginLoadingExperience.values()
	if page := data.LoadingExperience; page.OriginFallback || page.Fallback {
		if len(result.Origin) == 0 {
			result.Origin = page.values()
		}
	} else {
		result.Metrics = page.values()
	}
	if len(result.Metrics)+len(result.Origin) == 0 {
		return result, errNoField
	}
	return result, nil
}
