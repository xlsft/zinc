package report

import (
	"bytes"
	"encoding/base64"
	"html/template"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"strings"

	"golang.org/x/image/draw"

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/field"
)

type Data struct {
	Field                field.Snapshot
	Metrics              audit.Metrics
	Audit                audit.Accessibility
	Trace                audit.Trace
	Desktop, Mobile      preview
	Lighthouse, MobileLH Lighthouse
	Phone                Sample
	Captured             string
}

type preview struct {
	JPEG bool
	Data string
}

// Preserve the lossless files on disk. Bound each inline copy by its display
// size and keep the original PNG if it compresses better than the thumbnail.
func Thumbnail(data []byte, width int) preview {
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || !audit.ValidSize(cfg.Width, cfg.Height) || len(data) <= 8<<10 {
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

func Render(r Data) ([]byte, error) {
	t, err := template.New("report").Funcs(template.FuncMap{
		"browser":    browserLabel,
		"dimensions": func(s string) string { return strings.Replace(s, "x", " × ", 1) },
		"value":      Value,

		"font":        func() string { return base64.StdEncoding.EncodeToString(font) },
		"kb":          kb,
		"top":         topRequests,
		"localRows":   Data.localRows,
		"networkRows": Data.networkRows,
		"urlLabel":    audit.CleanURL,
	}).Parse(dashboard)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = t.Execute(&buf, r)
	return buf.Bytes(), err
}
