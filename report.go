package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

//go:embed report.html
var dashboard string

// Cascadia Code, Latin subset from Fontsource 5.3.1. See internal/report/OFL.txt.
//
//go:embed internal/report/report.woff2
var reportFont []byte

type report struct {
	Field                fieldSnapshot
	Metrics              metrics
	Audit                accessibility
	Trace                telemetry
	Desktop, Mobile      preview
	Lighthouse, MobileLH lhResult
	Phone                pageSample
	Captured             string
}

type preview struct {
	JPEG bool
	Data string
}

// Preserve the lossless files on disk. Bound each inline copy by its display
// size and keep the original PNG if it compresses better than the thumbnail.
func thumbnail(data []byte, width int) preview {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || !validSize(cfg.Width, cfg.Height) || len(data) <= 8<<10 {
		return preview{Data: base64.StdEncoding.EncodeToString(data)}
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err == nil {
		scale := min(1.0, float64(width)/float64(cfg.Width), 960.0/float64(cfg.Height))
		w, h := max(1, int(math.Round(float64(cfg.Width)*scale))), max(1, int(math.Round(float64(cfg.Height)*scale)))
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
		var out bytes.Buffer
		if jpeg.Encode(&out, dst, &jpeg.Options{Quality: 80}) == nil && out.Len() < len(data) {
			return preview{JPEG: true, Data: base64.StdEncoding.EncodeToString(out.Bytes())}
		}
	}
	return preview{Data: base64.StdEncoding.EncodeToString(data)}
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

		"font":        func() string { return base64.StdEncoding.EncodeToString(reportFont) },
		"kb":          kb,
		"top":         topRequests,
		"localRows":   report.localRows,
		"networkRows": report.networkRows,
		"urlLabel":    cleanURL,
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
	lh := f.Bool("lighthouse", false, "include both desktop and mobile Lighthouse profiles")
	field := f.Bool("field", false, "use CrUX with CRUX_API_KEY or public PageSpeed without a key")
	fieldFile := f.String("field-file", "", "include an existing field.json snapshot for this URL")
	runs := f.Int("runs", 1, "odd Lighthouse run count per device (1–15)")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	if *runs < 1 || *runs > 15 || *runs%2 == 0 || (*runs != 1 && !*lh) {
		return 1, errors.New("use --lighthouse with an odd run count from 1 to 15")
	}
	if o.mobile {
		w, h := 1440, 900
		f.Visit(func(fl *flag.Flag) {
			switch fl.Name {
			case "width":
				w = o.width
			case "height":
				h = o.height
			}
		})
		o.width, o.height = w, h
		if !validSize(w, h) {
			return 1, errors.New("invalid desktop viewport")
		}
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
	var r report
	if *field && *fieldFile != "" {
		return 1, errors.New("choose --field or --field-file")
	}
	if *field || *fieldFile != "" {
		if *field {
			endpoint, key := fieldProvider()
			r.Field, err = collectField(endpoint, target, key)
			if err != nil && (key == "" || errors.Is(err, errFieldQuota) || errors.Is(err, errNoField)) {
				fmt.Fprintf(os.Stderr, "warning: %v. Continuing with available measurements.\n", err)
				err = nil
			}
		} else {
			r.Field, err = readField(*fieldFile, target)
		}
		if err != nil {
			return 1, err
		}
		if len(r.Field.Records) > 0 {
			if err = outputJSON(filepath.Join(tmp, "field.json"), r.Field); err != nil {
				return 1, err
			}
		}
	}
	src, err := axeSource()
	if err != nil {
		return 1, err
	}
	for _, device := range []string{"desktop", "mobile"} {
		sel := o
		sel.mobile = device == "mobile"
		if sel.mobile {
			sel.width, sel.height = 390, 844
		}
		err = sel.withBrowser(func(ctx context.Context, p *page) error {
			if p.Firefox {
				sel.mobile = false
			}
			s, buf, err := sel.sample(ctx, p, target, src)
			if err != nil {
				return fmt.Errorf("%s: %w", device, err)
			}
			if err = write("screenshots/"+device+".png", buf); err != nil {
				return err
			}
			if device == "mobile" {
				r.Phone = s
				r.Mobile = thumbnail(buf, 240)
				return s.save(tmp, "-mobile")
			}
			r.Metrics, r.Trace, r.Audit, r.Captured = s.Metrics, s.Trace, s.Audit, s.Captured
			r.Desktop = thumbnail(buf, 820)
			return s.save(tmp, "")
		})
		if err != nil {
			return 1, err
		}
	}
	if *lh {
		o.timeout = max(o.timeout, 3*time.Minute)
		for _, mobile := range []bool{false, true} {
			sel := o
			sel.mobile = mobile
			data, html, parsed, err := lighthouse(sel, target, *runs)
			if err != nil {
				return 1, err
			}
			// Preserve the requested profile at the original file paths.
			name := "lighthouse"
			if mobile != o.mobile {
				if mobile {
					name += "-mobile"
				} else {
					name += "-desktop"
				}
			}
			if err = write(name+".json", data); err != nil {
				return 1, err
			}
			if err = write(name+".html", html); err != nil {
				return 1, err
			}
			if mobile {
				r.MobileLH = parsed
			} else {
				r.Lighthouse = parsed
			}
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
		return 0, outputJSON("", obj{"file": path, "metrics": r.Metrics, "violations": len(r.Audit.Violations), "mobileMetrics": r.Phone.Metrics, "mobileViolations": len(r.Phone.Audit.Violations)})
	}
	fmt.Println(path)
	return 0, nil
}
