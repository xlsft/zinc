package cli

import (
	"context"
	"fmt"

	"github.com/xlsft/zinc/internal/audit"
)

func (o options) check(target string) (audit.Metrics, error) {
	var m audit.Metrics
	err := o.withBrowser(func(ctx context.Context, p *audit.Page) error {
		var e error
		m, _, e = o.Measure(ctx, p, target)
		return e
	})
	return m, err
}
func display(v *float64, unit string) string {
	if v == nil {
		return "n/a"
	}
	if unit == "ms" {
		return fmt.Sprintf("%.0f ms", *v)
	}
	return fmt.Sprintf("%.3f", *v)
}
func printMetrics(m audit.Metrics) {
	fmt.Printf("%s · %s (%s) · %s\n", safeText(m.URL), safeText(m.Browser), m.Version, m.Viewport)
	fmt.Printf("TTFB %.0f ms   FCP %s   LCP %s   CLS %s\n", m.TTFB, display(m.FCP, "ms"), display(m.LCP, "ms"), display(m.CLS, ""))
	fmt.Printf("DOMContentLoaded %.0f ms   Load %.0f ms   Observed blocking %s\n", m.DOM, m.Load, display(m.Blocking, "ms"))
	fmt.Printf("%d requests · %.1f KB transferred · JS %.1f KB · CSS %.1f KB · images %.1f KB · fonts %.1f KB\n", m.Requests, float64(m.Bytes)/1000, float64(m.JS)/1000, float64(m.CSS)/1000, float64(m.Images)/1000, float64(m.Fonts)/1000)
	fmt.Printf("%d console errors · %d failed requests · %d broken images · %d elements\n", m.Errors, m.Failed, m.Broken, m.Nodes)
	for _, v := range m.Failures {
		fmt.Println("Over budget:", v)
	}
}
