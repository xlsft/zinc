package audit

import (
	"context"
	_ "embed"
	"fmt"
	"strings"

	"github.com/xlsft/zinc/internal/browser"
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

type Metrics struct {
	Viewport string   `json:"viewport"`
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

func (o Options) Measure(ctx context.Context, p *Page, target string) (Metrics, Trace, error) {
	var t Trace
	var m Metrics
	p.OnEvent = t.event
	defer func() { p.OnEvent = nil }()
	if err := p.Preload(observeMetrics); err != nil {
		return m, t, err
	}
	if err := o.Load(ctx, p, target); err != nil {
		return m, t, err
	}
	if err := p.Eval(readMetrics, &m); err != nil {
		return m, t, err
	}
	m.Browser, m.Version = p.Target, p.Version
	m.Viewport = fmt.Sprintf("%dx%d", o.Width, o.Height)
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
func (o Options) Check(ctx context.Context, manager browser.Manager, target string) (Metrics, error) {
	var m Metrics
	err := o.WithBrowser(ctx, manager, false, func(ctx context.Context, p *Page) error {
		var e error
		m, _, e = o.Measure(ctx, p, target)
		return e
	})
	return m, err
}
