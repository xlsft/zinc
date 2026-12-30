package field

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
type Record struct {
	Scope   string                  `json:"scope"`
	Device  string                  `json:"device"`
	Period  string                  `json:"period"`
	Metrics map[string]distribution `json:"metrics"`
}
type Snapshot struct {
	URL     string   `json:"url"`
	Source  string   `json:"source"`
	Records []Record `json:"records"`
}
type fieldRow struct{ Metric, Value, Good, Improve, Poor string }

func (f Record) Rows() []fieldRow {
	rows := make([]fieldRow, 0, len(fieldMetrics))
	for _, metric := range fieldMetrics {
		m := f.Metrics[metric.name]
		value := "n/a"
		if m.P75 != nil {
			value = fmt.Sprintf("%.0f ms", *m.P75)
			if metric.name == "CLS" {
				value = fmt.Sprintf("%.3f", *m.P75)
			}
		}
		row := fieldRow{metric.name, value, "—", "—", "—"}
		if len(m.Shares) == 3 {
			pct := func(v float64) string { return fmt.Sprintf("%.1f%%", 100*v) }
			row.Good, row.Improve, row.Poor = pct(m.Shares[0]), pct(m.Shares[1]), pct(m.Shares[2])
		}
		rows = append(rows, row)
	}
	return rows
}

// PSI can assess a page without INP only if LCP and CLS are both available.
func (f Record) Assessment() string {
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

func Collect(endpoint, target, key string) (Snapshot, error) {
	u, err := fieldURL(target)
	if err != nil {
		return Snapshot{}, err
	}
	source := "Google CrUX API"
	if key == "" {
		source = "PageSpeed Insights / CrUX"
	}
	out := Snapshot{URL: u.String(), Source: source}
	var origins []Record
	lookup := fieldLookup{endpoint: endpoint, key: key}
	for _, device := range []string{"DESKTOP", "PHONE"} {
		page := lookup.get("url", out.URL, device)
		if len(page.Metrics) > 0 || lookup.err == nil {
			out.Records = append(out.Records, Record{Scope: "url", Device: device, Period: page.periodLabel(), Metrics: page.Metrics})
		}
		origin := Record{Scope: "origin", Device: device, Metrics: page.Origin}
		if key != "" {
			data := lookup.get("origin", u.Scheme+"://"+u.Host, device)
			origin.Metrics = data.Metrics
			origin.Period = data.periodLabel()
		}
		if len(origin.Metrics) > 0 || lookup.err == nil {
			origins = append(origins, origin)
		}
	}
	out.Records = append(out.Records, origins...)
	for _, r := range out.Records {
		if len(r.Metrics) > 0 {
			return out, lookup.err
		}
	}
	if lookup.err != nil {
		return Snapshot{}, lookup.err
	}
	return Snapshot{}, ErrNoData
}

func Read(path, target string) (Snapshot, error) {
	var f Snapshot
	file, err := os.Open(path)
	if err != nil {
		return f, err
	}
	defer file.Close()
	const maxSnapshot = 1 << 20
	data, err := io.ReadAll(io.LimitReader(file, maxSnapshot+1))
	if err != nil {
		return f, err
	}
	if len(data) > maxSnapshot {
		return f, errors.New("field snapshot exceeds 1 MiB")
	}
	if err = json.Unmarshal(data, &f); err != nil {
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
