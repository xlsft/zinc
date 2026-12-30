package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/xlsft/zinc/internal/audit"
)

type limits struct {
	LCP      *float64 `json:"lcp"`
	CLS      *float64 `json:"cls"`
	JS       string   `json:"javascript"`
	Requests *int     `json:"requests"`
	Console  bool     `json:"consoleErrors"`
}
type config struct {
	Browsers  []string `json:"browsers"`
	Viewports []string `json:"viewports"`
	Budgets   limits   `json:"budgets"`
}

func bytesLimit(s string) (int64, error) {
	s = strings.ToLower(s)
	factor := 1.
	for _, u := range []struct {
		suffix     string
		multiplier float64
	}{{"mb", 1e6}, {"kb", 1e3}, {"b", 1}} {
		if strings.HasSuffix(s, u.suffix) {
			s = strings.TrimSuffix(s, u.suffix)
			factor = u.multiplier
			break
		}
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(n) || n < 0 || n*factor >= math.MaxInt64 {
		return 0, errors.New("invalid byte budget, expected 500kb or 1mb")
	}
	return int64(n * factor), nil
}

func (b limits) apply(m *audit.Metrics) {
	test := func(name string, value, limit *float64) {
		if limit == nil {
			return
		}
		if value == nil {
			m.Failures = append(m.Failures, name+" unavailable")
			return
		}
		if *value > *limit {
			m.Failures = append(m.Failures, fmt.Sprintf("%s %.3f > %g", name, *value, *limit))
		}
	}
	test("LCP (ms)", m.LCP, b.LCP)
	test("CLS", m.CLS, b.CLS)
	if b.JS != "" {
		maxBytes, _ := bytesLimit(b.JS)
		if m.JS > maxBytes {
			m.Failures = append(m.Failures, fmt.Sprintf("JavaScript %d B > %s", m.JS, b.JS))
		}
	}
	if b.Requests != nil && m.Requests > *b.Requests {
		m.Failures = append(m.Failures, fmt.Sprintf("%d requests > %d", m.Requests, *b.Requests))
	}
	if b.Console && m.Errors > 0 {
		m.Failures = append(m.Failures, fmt.Sprintf("%d console errors", m.Errors))
	}
}

func checkCLI(target string, args []string) (int, error) {
	var o options
	f := flags("check", &o)
	path := f.String("config", "", "Load browsers, viewports and budgets from JSON")
	lcp := f.Float64("max-lcp", 0, "Largest Contentful Paint")
	cls := f.Float64("max-cls", 0, "Cumulative Layout Shift")
	js := f.String("max-js", "", "JavaScript transferred")
	req := f.Int("max-requests", 0, "Total network requests")
	console := f.Bool("fail-on-console-error", false, "Fail on any console error")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	var cfg config
	if *path != "" {
		data, err := os.ReadFile(*path)
		if err != nil {
			return 1, err
		}
		dec := json.NewDecoder(strings.NewReader(string(data)))
		dec.DisallowUnknownFields()
		if !json.Valid(data) {
			return 1, errors.New("invalid JSON config")
		}
		if err = dec.Decode(&cfg); err != nil {
			return 1, err
		}
	}
	b := cfg.Budgets
	f.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "max-lcp":
			b.LCP = lcp
		case "max-cls":
			b.CLS = cls
		case "max-js":
			b.JS = *js
		case "max-requests":
			b.Requests = req
		case "fail-on-console-error":
			b.Console = *console
		case "browser":
			cfg.Browsers = nil
		case "width", "height", "mobile":
			cfg.Viewports = nil
		}
	})
	for _, v := range []*float64{b.LCP, b.CLS} {
		if v != nil && (*v < 0 || math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return 1, errors.New("expected non-negative finite budget")
		}
	}
	if b.Requests != nil && *b.Requests < 0 {
		return 1, errors.New("negative request limit")
	}
	if b.JS != "" {
		if _, err := bytesLimit(b.JS); err != nil {
			return 1, err
		}
	}
	if len(cfg.Browsers) == 0 {
		cfg.Browsers = []string{o.Browser}
	}
	if len(cfg.Viewports) == 0 {
		cfg.Viewports = []string{fmt.Sprintf("%dx%d", o.Width, o.Height)}
	}
	var results []audit.Metrics
	code := 0
	for _, browser := range cfg.Browsers {
		for _, v := range cfg.Viewports {
			sel := o
			sel.Browser = browser
			switch v {
			case "mobile":
				sel.Width, sel.Height = 390, 844
				sel.Mobile = !strings.HasPrefix(browser, "firefox@")
			case "desktop":
				sel.Width, sel.Height = 1440, 900
			default:
				w, h, err := viewportSize(v)
				if err != nil {
					return 1, err
				}
				sel.Width, sel.Height = w, h
			}
			m, err := sel.check(target)
			if err != nil {
				return 1, err
			}
			b.apply(&m)
			if len(m.Failures) > 0 {
				code = 2
			}
			results = append(results, m)
		}
	}
	if o.json || o.output != "" {
		if len(results) == 1 {
			return code, outputJSON(o.output, results[0])
		}
		return code, outputJSON(o.output, results)
	}
	for _, m := range results {
		printMetrics(m)
	}
	return code, nil
}
