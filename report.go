package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed report.html
var dashboard string

type report struct {
	Metrics         metrics
	Audit           accessibility
	Trace           telemetry
	Desktop, Mobile string
	Lighthouse      lhResult
}

func (r report) IssueCount() int {
	return len(r.Audit.Violations) + r.Metrics.Failed + r.Metrics.Errors + r.Metrics.Broken
}

func browserLabel(target string) string {
	name, channel, explicit := strings.Cut(target, "@")
	if !explicit {
		name, channel = "chrome", target
	}
	label := map[string]string{"chrome": "Chrome", "firefox": "Firefox", "edge": "Edge", "chromium": "Chromium"}[name]
	if label == "" {
		return target
	}
	if c := map[string]string{"stable": "Stable", "beta": "Beta", "esr": "ESR", "canary": "Canary", "dev": "Dev", "system": "(installed)"}[channel]; c != "" {
		return label + " " + c
	}
	return label
}

func render(r report) ([]byte, error) {
	t, err := template.New("report").Funcs(template.FuncMap{
		"browser":    browserLabel,
		"dimensions": func(s string) string { return strings.Replace(s, "x", " × ", 1) },
		"value":      display,
		"score":      func(n *float64) string { return fmt.Sprintf("%.0f", *n*100) },
		"rating": func(n *float64) string {
			if *n >= 0.9 {
				return "good"
			}
			if *n >= 0.5 {
				return "fair"
			}
			return "poor"
		},
		"kb":       func(n int64) string { return fmt.Sprintf("%.1f", float64(n)/1000) },
		"urlLabel": cleanURL,
	}).Parse(dashboard)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = t.Execute(&buf, r)
	return buf.Bytes(), err
}
func reportCLI(target string, args []string) (int, error) {
	var o options
	f := flags("report", &o)
	open := f.Bool("open", false, "open the finished dashboard")
	lh := f.Bool("lighthouse", false, "also run Lighthouse and include its raw reports")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	if o.output == "" {
		o.output = "zinc-report"
	}
	dir := filepath.Clean(o.output)
	if _, err := os.Lstat(dir); err == nil {
		return 1, errors.New("report path exists, use -o with a new directory")
	} else if !os.IsNotExist(err) {
		return 1, err
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		return 1, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".zinc-report-")
	if err != nil {
		return 1, err
	}
	defer os.RemoveAll(tmp)
	write := func(name string, data []byte) error { return os.WriteFile(filepath.Join(tmp, name), data, 0600) }
	if err = os.Mkdir(filepath.Join(tmp, "screenshots"), 0700); err != nil {
		return 1, err
	}
	src, err := axeSource()
	if err != nil {
		return 1, err
	}
	var r report
	for _, device := range []string{"desktop", "mobile"} {
		sel := o
		if device == "mobile" {
			sel.width, sel.height = 390, 844
			sel.mobile = true
		} else {
			sel.mobile = false
		}
		err = sel.withBrowser(func(ctx context.Context, p *page) error {
			if device == "desktop" {
				m, t, err := sel.measure(ctx, p, target)
				if err != nil {
					return err
				}
				r.Metrics, r.Trace = m, t
			} else {
				if p.Firefox {
					sel.mobile = false
				}
				if err := sel.load(ctx, p, target); err != nil {
					return err
				}
			}
			buf, err := p.Screenshot("png", false, nil)
			if err != nil {
				return err
			}
			if err = write("screenshots/"+device+".png", buf); err != nil {
				return err
			}
			encoded := base64.StdEncoding.EncodeToString(buf)
			if device == "desktop" {
				r.Desktop = encoded
				r.Audit, err = scanAxe(p, src, "")
			} else {
				r.Mobile = encoded
			}
			return err
		})
		if err != nil {
			return 1, err
		}
	}
	if *lh {
		o.timeout = max(o.timeout, 3*time.Minute)
		data, html, parsed, err := lighthouse(o, target, 1)
		if err != nil {
			return 1, err
		}
		if err = write("lighthouse.json", data); err != nil {
			return 1, err
		}
		if err = write("lighthouse.html", html); err != nil {
			return 1, err
		}
		r.Lighthouse = parsed
	}
	for name, val := range map[string]any{"metrics.json": r.Metrics, "network.har": r.Trace.har(), "console.json": r.Trace.Console, "a11y.json": r.Audit} {
		if err = outputJSON(filepath.Join(tmp, name), val); err != nil {
			return 1, err
		}
	}
	body, err := render(r)
	if err != nil {
		return 1, err
	}
	if err = write("index.html", body); err != nil {
		return 1, err
	}
	if err = os.Rename(tmp, dir); err != nil {
		return 1, err
	}
	path := filepath.Join(dir, "index.html")
	if *open {
		if err = openFile(path); err != nil {
			return 1, err
		}
	}
	if o.json {
		return 0, outputJSON("", obj{"file": path, "metrics": r.Metrics, "violations": len(r.Audit.Violations)})
	}
	fmt.Println(path)
	return 0, nil
}
