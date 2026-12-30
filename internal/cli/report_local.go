package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/xlsft/zinc/internal/audit"
)

type pageSample struct {
	Metrics  audit.Metrics
	Trace    audit.Trace
	Audit    audit.Accessibility
	Captured string
}

func (o options) sample(ctx context.Context, p *audit.Page, target, axe string) (pageSample, []byte, error) {
	var s pageSample
	s.Captured = time.Now().UTC().Format(time.RFC3339)
	m, t, err := o.Measure(ctx, p, target)
	if err != nil {
		return s, nil, err
	}
	s.Metrics, s.Trace = m, t
	buf, err := p.Screenshot("png", false, nil)
	if err != nil {
		return s, nil, err
	}
	s.Audit, err = audit.ScanAxe(p, axe, "")
	return s, buf, err
}

func (s pageSample) save(dir, suffix string) error {
	for name, val := range map[string]any{"metrics" + suffix + ".json": s.Metrics, "network" + suffix + ".har": s.Trace.HAR(appVersion), "console" + suffix + ".json": s.Trace.Console, "a11y" + suffix + ".json": s.Audit} {
		if err := outputJSON(filepath.Join(dir, name), val); err != nil {
			return err
		}
	}
	return nil
}

type comparison struct{ Label, Desktop, Mobile string }

func (r report) localRows() []comparison {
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
	add("FCP", display(a.FCP, "ms"), display(b.FCP, "ms"))
	add("LCP", display(a.LCP, "ms"), display(b.LCP, "ms"))
	add("CLS", display(a.CLS, ""), display(b.CLS, ""))
	add("Blocking¹", display(a.Blocking, "ms"), display(b.Blocking, "ms"))
	add("DOMContentLoaded", ms(a.DOM), ms(b.DOM))
	add("Load", ms(a.Load), ms(b.Load))
	add("DOM elements", fmt.Sprint(a.Nodes), fmt.Sprint(b.Nodes))
	return rows
}

func (r report) networkRows() []comparison {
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
