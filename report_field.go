package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
)

const cruxEndpoint = "https://chromeuxreport.googleapis.com/v1/records:queryRecord"

var fieldMetrics = []struct{ name, id string }{
	{"LCP", "largest_contentful_paint"}, {"INP", "interaction_to_next_paint"}, {"CLS", "cumulative_layout_shift"},
	{"FCP", "first_contentful_paint"}, {"TTFB", "experimental_time_to_first_byte"},
}

type distribution struct {
	P75    *float64  `json:"p75"`
	Shares []float64 `json:"shares,omitempty"`
}
type fieldRecord struct {
	Scope   string                  `json:"scope"`
	Device  string                  `json:"device"`
	Period  string                  `json:"period"`
	Metrics map[string]distribution `json:"metrics"`
}
type fieldSnapshot struct {
	URL     string        `json:"url"`
	Source  string        `json:"source"`
	Records []fieldRecord `json:"records"`
}
type fieldRow struct{ Metric, Value, Good, Improve, Poor string }

func (f fieldRecord) Rows() []fieldRow {
	rows := make([]fieldRow, 0, len(fieldMetrics))
	for _, metric := range fieldMetrics {
		m := f.Metrics[metric.name]
		unit := "ms"
		if metric.name == "CLS" {
			unit = ""
		}
		row := fieldRow{metric.name, display(m.P75, unit), "—", "—", "—"}
		if len(m.Shares) == 3 {
			pct := func(v float64) string { return fmt.Sprintf("%.1f%%", 100*v) }
			row.Good, row.Improve, row.Poor = pct(m.Shares[0]), pct(m.Shares[1]), pct(m.Shares[2])
		}
		rows = append(rows, row)
	}
	return rows
}

// PSI can assess a page without INP only if LCP and CLS are both available.
func (f fieldRecord) Assessment() string {
	lcp, cls, inp := f.Metrics["LCP"].P75, f.Metrics["CLS"].P75, f.Metrics["INP"].P75
	if lcp == nil || cls == nil {
		return "Insufficient data"
	}
	result := "Passed"
	if *lcp > 2500 || *cls > 0.1 || (inp != nil && *inp > 200) {
		result = "Failed"
	}
	if inp == nil {
		result += " (no INP)"
	}
	return result
}

type collectionDate struct{ Year, Month, Day int }

func (d collectionDate) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

func collectField(endpoint, target, key string) (fieldSnapshot, error) {
	var result fieldSnapshot
	if key == "" {
		return result, errors.New("set CRUX_API_KEY for --field, or supply --field-file")
	}
	u, err := url.Parse(target)
	if err != nil || u.Hostname() == "" {
		return result, errors.New("invalid field URL")
	}
	u.Fragment = ""
	target = u.String()
	result.URL = target
	result.Source = "Google CrUX API"
	for _, scope := range []string{"url", "origin"} {
		for _, device := range []string{"DESKTOP", "PHONE"} {
			value := target
			if scope == "origin" {
				value = u.Scheme + "://" + u.Host
			}
			row := fieldRecord{Scope: scope, Device: device, Metrics: map[string]distribution{}}
			data, err := queryCrUX(endpoint, key, scope, value, device)
			if errors.Is(err, errNoField) {
				result.Records = append(result.Records, row)
				continue
			}
			if err != nil {
				return fieldSnapshot{}, err
			}
			var period struct{ FirstDate, LastDate collectionDate }
			if json.Unmarshal(data.Record.CollectionPeriod, &period) == nil && period.FirstDate.Year > 0 {
				row.Period = fmt.Sprintf("%s – %s", period.FirstDate, period.LastDate)
			}
			for _, metric := range fieldMetrics {
				m, ok := data.Record.Metrics[metric.id]
				if !ok || m.Percentiles.P75 == "" {
					continue
				}
				n, e := m.Percentiles.P75.Float64()
				if e != nil {
					return fieldSnapshot{}, e
				}
				v := distribution{P75: &n}
				if len(m.Histogram) == 3 {
					for _, bin := range m.Histogram {
						v.Shares = append(v.Shares, bin.Density)
					}
				}
				row.Metrics[metric.name] = v
			}
			result.Records = append(result.Records, row)
		}
	}
	return result, nil
}

func readField(path, target string) (fieldSnapshot, error) {
	var f fieldSnapshot
	file, err := os.Open(path)
	if err != nil {
		return f, err
	}
	defer file.Close()
	if err = json.NewDecoder(http.MaxBytesReader(nil, file, 1<<20)).Decode(&f); err != nil {
		return f, err
	}
	normalize := func(s string) string {
		u, e := url.Parse(s)
		if e != nil {
			return ""
		}
		u.Fragment = ""
		if u.Path == "" {
			u.Path = "/"
		}
		return u.String()
	}
	if normalize(f.URL) != normalize(target) || strings.TrimSpace(f.Source) == "" || len(f.Records) == 0 {
		return f, errors.New("expected a field snapshot for the requested URL with source and records")
	}
	seen := map[string]bool{}
	for _, row := range f.Records {
		id := row.Scope + row.Device
		if seen[id] || (row.Scope != "url" && row.Scope != "origin") || (row.Device != "PHONE" && row.Device != "DESKTOP") {
			return f, errors.New("invalid or duplicate field profile")
		}
		seen[id] = true
		for _, v := range row.Metrics {
			if (v.P75 != nil && *v.P75 < 0) || (len(v.Shares) != 0 && len(v.Shares) != 3) {
				return f, errors.New("invalid field percentile or histogram")
			}
			for _, share := range v.Shares {
				if share < 0 || share > 1 {
					return f, errors.New("invalid field share")
				}
			}
		}
	}
	return f, nil
}
