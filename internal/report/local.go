package report

import (
	"fmt"
	"sort"

	"github.com/xlsft/zinc/internal/audit"
)

type Sample struct {
	Metrics  audit.Metrics
	Trace    audit.Trace
	Audit    audit.Accessibility
	Captured string
}

type comparison struct{ Label, Desktop, Mobile string }

func (r Data) localRows() []comparison {
	a, b := r.Metrics, r.Phone.Metrics
	var rows []comparison
	add := func(name, x, y string) {
		if b.Viewport == "" {
			y = "n/a"
		}
		rows = append(rows, comparison{name, x, y})
	}
	ms := func(v float64) string { return fmt.Sprintf("%.0f ms", v) }
	add("TTFB", ms(a.TTFB), ms(b.TTFB))
	add("FCP", Value(a.FCP, "ms"), Value(b.FCP, "ms"))
	add("LCP", Value(a.LCP, "ms"), Value(b.LCP, "ms"))
	add("CLS", Value(a.CLS, ""), Value(b.CLS, ""))
	add("Blocking¹", Value(a.Blocking, "ms"), Value(b.Blocking, "ms"))
	add("DOMContentLoaded", ms(a.DOM), ms(b.DOM))
	add("Load", ms(a.Load), ms(b.Load))
	add("DOM elements", fmt.Sprint(a.Nodes), fmt.Sprint(b.Nodes))
	return rows
}

func (r Data) networkRows() []comparison {
	a, b := r.Metrics, r.Phone.Metrics
	var rows []comparison
	add := func(k string, x, y any) {
		v := fmt.Sprint(y)
		if b.Viewport == "" {
			v = "n/a"
		}
		rows = append(rows, comparison{k, fmt.Sprint(x), v})
	}
	add("Requests", a.Requests, b.Requests)
	add("Transferred", kb(a.Bytes), kb(b.Bytes))
	add("JavaScript", kb(a.JS), kb(b.JS))
	add("CSS", kb(a.CSS), kb(b.CSS))
	add("Images", kb(a.Images), kb(b.Images))
	add("Fonts", kb(a.Fonts), kb(b.Fonts))
	add("Failed requests", a.Failed, b.Failed)
	add("Broken images", a.Broken, b.Broken)
	add("Console errors", a.Errors, b.Errors)
	return rows
}

func kb(n int64) string { return fmt.Sprintf("%.1f KB", float64(n)/1000) }

// Rank copies to preserve the chronological order in the HAR.
func topRequests(t audit.Trace, slow bool) []*audit.Request {
	items := append([]*audit.Request(nil), t.Network...)
	sort.SliceStable(items, func(i, j int) bool {
		if slow {
			return items[i].Duration > items[j].Duration
		}
		return items[i].Bytes > items[j].Bytes
	})
	return items[:min(len(items), 5)]
}

func Value(v *float64, unit string) string {
	if v == nil {
		return "n/a"
	}
	if unit == "ms" {
		return fmt.Sprintf("%.0f ms", *v)
	}
	return fmt.Sprintf("%.3f", *v)
}
