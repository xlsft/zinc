package main

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed metrics.js
var observeMetrics string

const readMetrics = `(()=>{
 const n=performance.getEntriesByType('navigation')[0];
 return {...window.__zincMetrics,url:location.href,ttfb:n.responseStart,
 fcp:performance.getEntriesByName('first-contentful-paint')[0]?.startTime??null,
 domContentLoaded:n.domContentLoadedEventEnd,load:n.loadEventEnd,
 nodes:document.querySelectorAll('*').length,
 brokenImages:[...document.images].filter(i=>i.complete && !i.naturalWidth && i.currentSrc).length}
})()`

type metrics struct {
	URL      string   `json:"url"`
	Browser  string   `json:"browser"`
	Version  string   `json:"version"`
	TTFB     float64  `json:"ttfb"`
	FCP      *float64 `json:"fcp"`
	LCP      *float64 `json:"lcp"`
	CLS      *float64 `json:"cls"`
	Blocking *float64 `json:"blocking"`
	DOM      float64  `json:"domContentLoaded"`
	Load     float64  `json:"load"`
	Nodes    int      `json:"nodes"`
	Broken   int      `json:"brokenImages"`
	Requests int      `json:"requests"`
	Bytes    int64    `json:"bytes"`
	JS       int64    `json:"javascript"`
	CSS      int64    `json:"css"`
	Images   int64    `json:"images"`
	Fonts    int64    `json:"fonts"`
	Errors   int      `json:"consoleErrors"`
	Failed   int      `json:"failedRequests"`
	Failures []string `json:"budgetFailures,omitempty"`
}

func (o options) measure(ctx context.Context, p *page, target string) (metrics, telemetry, error) {
	var t telemetry
	var m metrics
	p.OnEvent = t.event
	defer func() { p.OnEvent = nil }()
	if err := p.Preload(observeMetrics); err != nil {
		return m, t, err
	}
	if err := o.load(ctx, p, target); err != nil {
		return m, t, err
	}
	if err := p.Eval(readMetrics, &m); err != nil {
		return m, t, err
	}
	m.Browser, m.Version = p.Target, p.Version
	m.Requests = len(t.Network)
	for _, r := range t.Network {
		if r.Error != "" || r.Status >= 400 {
			m.Failed++
		}
		m.Bytes += r.Bytes
		switch {
		case strings.Contains(r.Mime, "javascript") || strings.Contains(r.Mime, "ecmascript"):
			m.JS += r.Bytes
		case strings.Contains(r.Mime, "css"):
			m.CSS += r.Bytes
		case strings.HasPrefix(r.Mime, "image/"):
			m.Images += r.Bytes
		case strings.Contains(r.Mime, "font"):
			m.Fonts += r.Bytes
		}
	}
	for _, v := range t.Console {
		if v.Level == "error" || v.Level == "assert" {
			m.Errors++
		}
	}
	return m, t, nil
}
func (o options) check(target string) (metrics, error) {
	var m metrics
	err := o.withBrowser(func(ctx context.Context, p *page) error {
		var e error
		m, _, e = o.measure(ctx, p, target)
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
func (m metrics) print() {
	fmt.Printf("%s · %s (%s)\n", safeText(m.URL), safeText(m.Browser), m.Version)
	fmt.Printf("TTFB %.0f ms   FCP %s   LCP %s   CLS %s\n", m.TTFB, display(m.FCP, "ms"), display(m.LCP, "ms"), display(m.CLS, ""))
	fmt.Printf("DOMContentLoaded %.0f ms   Load %.0f ms   Observed blocking %s\n", m.DOM, m.Load, display(m.Blocking, "ms"))
	fmt.Printf("%d requests · %.1f KB transferred · JS %.1f KB · CSS %.1f KB · images %.1f KB · fonts %.1f KB\n", m.Requests, float64(m.Bytes)/1000, float64(m.JS)/1000, float64(m.CSS)/1000, float64(m.Images)/1000, float64(m.Fonts)/1000)
	fmt.Printf("%d console errors · %d failed requests · %d broken images · %d elements\n", m.Errors, m.Failed, m.Broken, m.Nodes)
	for _, v := range m.Failures {
		fmt.Println("Over budget:", v)
	}
}
func checkCLI(target string, args []string) (int, error) {
	var o options
	f := flags("check", &o)
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	m, err := o.check(target)
	if err != nil {
		return 1, err
	}
	if o.json || o.output != "" {
		return 0, outputJSON(o.output, m)
	}
	m.print()
	return 0, nil
}
