package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/xlsft/zinc/internal/driver"
	"github.com/xlsft/zinc/internal/storage"
)

type obj = map[string]any

func cleanURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
func (t telemetry) har() obj {
	entries := []obj{}
	for _, r := range t.Network {
		entries = append(entries, obj{
			"startedDateTime": r.Started, "time": r.Duration,
			"request":  obj{"method": r.Method, "url": cleanURL(r.URL), "httpVersion": "", "cookies": []any{}, "headers": []any{}, "queryString": []any{}, "headersSize": -1, "bodySize": -1},
			"response": obj{"status": r.Status, "statusText": "", "httpVersion": "", "cookies": []any{}, "headers": []any{}, "content": obj{"size": -1, "mimeType": r.Mime}, "redirectURL": "", "headersSize": -1, "bodySize": -1, "_transferSize": r.Bytes, "_error": r.Error},
			"cache":    obj{}, "timings": obj{"send": 0, "wait": r.Duration, "receive": 0},
		})
	}
	return obj{"log": obj{"version": "1.2", "creator": obj{"name": "zinc", "version": appVersion}, "entries": entries}}
}

func (r request) publicHeaders() map[string]string {
	h := map[string]string{}
	if len(r.headers) > 0 && r.headers[0] == '[' {
		var pairs []struct {
			Name  string
			Value struct{ Value string }
		}
		_ = json.Unmarshal(r.headers, &pairs)
		for _, p := range pairs {
			h[p.Name] = p.Value.Value
		}
	} else {
		_ = json.Unmarshal(r.headers, &h)
	}
	for k := range h {
		lower := strings.ToLower(k)
		for _, part := range []string{"cookie", "authorization", "token", "key", "secret"} {
			if strings.Contains(lower, part) {
				h[k] = "[redacted]"
			}
		}
	}
	return h
}

var inspection = map[string]string{
	"dom":     "document.documentElement.outerHTML",
	"seo":     `({title:document.title,lang:document.documentElement.lang,canonical:document.querySelector('link[rel=canonical]')?.href,meta:[...document.querySelectorAll('meta[name],meta[property]')].map(m=>[m.name||m.getAttribute('property'),m.content])})`,
	"images":  `Array.from(document.images,i=>({url:i.currentSrc,alt:i.getAttribute('alt'),width:i.naturalWidth,height:i.naturalHeight,renderedWidth:i.width,renderedHeight:i.height}))`,
	"fonts":   `Array.from(document.fonts,f=>({family:f.family,weight:f.weight,status:f.status,style:f.style}))`,
	"cookies": `document.cookie.split(';').filter(Boolean).map(c=>c.trim().split('=')[0])`,
}

func inspectCLI(target string, args []string) (int, error) {
	var o options
	f := flags("inspect", &o)
	choices := map[string]*bool{}
	for k, description := range map[string]string{
		"console":  "Console messages and errors",
		"network":  "Network requests, status codes and sizes",
		"headers":  "Response headers with sensitive fields masked",
		"cookies":  "Names of cookies visible to the page",
		"dom":      "Rendered HTML when used alone",
		"seo":      "Page title, canonical URL and metadata",
		"images":   "Image URLs, alt text and dimensions",
		"fonts":    "Font families, styles and load status",
		"coverage": "JavaScript and CSS coverage (Chromium)",
		"har":      "Export requests as a HAR file",
		"pdf":      "Print to PDF in Chromium [page.pdf]",
	} {
		choices[k] = f.Bool(k, false, description)
	}
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	var selected []string
	for k, enabled := range choices {
		if *enabled {
			selected = append(selected, k)
		}
	}
	if len(selected) == 0 {
		selected = []string{"console", "network", "seo"}
	}
	if len(selected) > 1 && (*choices["har"] || *choices["pdf"]) {
		return 1, errors.New("export HAR or PDF separately")
	}
	data := obj{}
	err := o.withBrowser(func(ctx context.Context, p *page) error {
		if p.Firefox && (*choices["coverage"] || *choices["pdf"]) {
			return errors.New("coverage and PDF require Chromium")
		}
		if *choices["coverage"] {
			for _, name := range []string{"Profiler.enable", "Profiler.startPreciseCoverage", "DOM.enable", "CSS.enable", "CSS.startRuleUsageTracking"} {
				var params obj
				if name == "Profiler.startPreciseCoverage" {
					params = obj{"detailed": true, "callCount": true}
				}
				if err := p.Call(name, params, nil); err != nil {
					return err
				}
			}
		}
		_, t, err := o.measure(ctx, p, target)
		if err != nil {
			return err
		}
		for _, key := range selected {
			switch key {
			case "console":
				data[key] = t.Console
			case "network":
				data[key] = t.Network
			case "headers":
				headers := []obj{}
				for _, r := range t.Network {
					headers = append(headers, obj{"url": cleanURL(r.URL), "headers": r.publicHeaders()})
				}
				data[key] = headers
			case "har":
				data = t.har()
			case "coverage":
				for k, action := range map[string]string{"javascript": "Profiler.takePreciseCoverage", "css": "CSS.stopRuleUsageTracking"} {
					var raw json.RawMessage
					if err := p.Call(action, nil, &raw); err != nil {
						return err
					}
					data[k] = raw
				}
			case "pdf":
				var pdf struct{ Data string }
				if err := p.Call("Page.printToPDF", driver.Params{"printBackground": true}, &pdf); err != nil {
					return err
				}
				buf, err := base64.StdEncoding.DecodeString(pdf.Data)
				if err != nil {
					return err
				}
				if o.output == "" {
					o.output = "page.pdf"
				}
				return storage.WriteAtomic(o.output, buf)
			default:
				var raw json.RawMessage
				if err := p.Eval(inspection[key], &raw); err != nil {
					return err
				}
				data[key] = raw
			}
		}
		return nil
	})
	if err != nil {
		return 1, err
	}
	if *choices["pdf"] {
		if o.json {
			return 0, outputJSON("", obj{"file": o.output})
		}
		fmt.Println(o.output)
		return 0, nil
	}
	if len(selected) == 1 && selected[0] == "dom" && !o.json {
		var text string
		if err := json.Unmarshal(data["dom"].(json.RawMessage), &text); err != nil {
			return 1, err
		}
		if o.output != "" {
			return 0, storage.WriteAtomic(o.output, []byte(text))
		}
		fmt.Println(text)
		return 0, nil
	}
	return 0, outputJSON(o.output, data)
}
