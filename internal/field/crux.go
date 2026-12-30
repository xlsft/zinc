package field

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Vitals struct {
	Source string          `json:"source"`
	URL    string          `json:"url"`
	Device string          `json:"device,omitempty"`
	Period json.RawMessage `json:"collectionPeriod,omitempty"`
	LCP    *float64        `json:"lcp"`
	CLS    *float64        `json:"cls"`
	INP    *float64        `json:"inp"`
}

var ErrNoData = errors.New("no real-user data available for this selection")

type cruxResponse struct {
	Record struct {
		CollectionPeriod json.RawMessage
		Metrics          map[string]struct {
			Percentiles struct{ P75 json.Number }
			Histogram   []struct{ Density float64 }
		}
	}
}

func queryCrUX(endpoint, key, scope, value, device string) (response cruxResponse, err error) {
	ids := make([]string, 0, len(fieldMetrics))
	for _, m := range fieldMetrics {
		ids = append(ids, m.id)
	}
	body, _ := json.Marshal(map[string]any{scope: value, "formFactor": device, "metrics": ids})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return response, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", key)
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return response, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return response, ErrQuota
	}
	if res.StatusCode == 404 {
		return response, ErrNoData
	}
	if res.StatusCode != 200 {
		return response, fmt.Errorf("CrUX returned HTTP %d", res.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&response); err != nil {
		return response, err
	}
	return response, nil
}
func FetchVitals(endpoint, target, key string, mobile bool) (v Vitals, err error) {
	u, err := fieldURL(target)
	if err != nil {
		return v, err
	}
	v.Source = "CrUX p75"
	if key == "" {
		v.Source = "PageSpeed Insights / CrUX p75"
	}
	v.URL = target
	v.Device = "DESKTOP"
	if mobile {
		v.Device = "PHONE"
	}
	lookup := fieldLookup{endpoint: endpoint, key: key}
	data := lookup.get("url", u.String(), v.Device)
	if lookup.err != nil {
		return v, lookup.err
	}
	v.Period = data.Period
	v.LCP = data.Metrics["LCP"].P75
	v.CLS = data.Metrics["CLS"].P75
	v.INP = data.Metrics["INP"].P75
	if v.LCP == nil && v.CLS == nil && v.INP == nil {
		return v, ErrNoData
	}
	return v, nil
}
