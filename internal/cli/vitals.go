package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/xlsft/zinc/internal/audit"
)

type vitals struct {
	Source string          `json:"source"`
	URL    string          `json:"url"`
	Device string          `json:"device,omitempty"`
	Period json.RawMessage `json:"collectionPeriod,omitempty"`
	LCP    *float64        `json:"lcp"`
	CLS    *float64        `json:"cls"`
	INP    *float64        `json:"inp"`
}

var errNoField = errors.New("no real-user data available for this selection")

type cruxResponse struct {
	Record struct {
		CollectionPeriod json.RawMessage
		Metrics          map[string]struct {
			Percentiles struct{ P75 json.Number }
			Histogram   []struct{ Density float64 }
		}
	}
}

func queryCrUX(endpoint, key, scope, value, device string) (response cruxResponse, err error) {
	ids := make([]string, 0, len(fieldMetrics))
	for _, m := range fieldMetrics {
		ids = append(ids, m.id)
	}
	body, _ := json.Marshal(obj{scope: value, "formFactor": device, "metrics": ids})
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return response, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", key)
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return response, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return response, errFieldQuota
	}
	if res.StatusCode == 404 {
		return response, errNoField
	}
	if res.StatusCode != 200 {
		return response, fmt.Errorf("CrUX returned HTTP %d", res.StatusCode)
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&response); err != nil {
		return response, err
	}
	return response, nil
}
func fieldVitals(endpoint, target, key string, mobile bool) (v vitals, err error) {
	u, err := fieldURL(target)
	if err != nil {
		return v, err
	}
	v.Source = "CrUX p75"
	if key == "" {
		v.Source = "PageSpeed Insights / CrUX p75"
	}
	v.URL = target
	v.Device = "DESKTOP"
	if mobile {
		v.Device = "PHONE"
	}
	lookup := fieldLookup{endpoint: endpoint, key: key}
	data := lookup.get("url", u.String(), v.Device)
	if lookup.err != nil {
		return v, lookup.err
	}
	v.Period = data.Period
	v.LCP = data.Metrics["LCP"].P75
	v.CLS = data.Metrics["CLS"].P75
	v.INP = data.Metrics["INP"].P75
	if v.LCP == nil && v.CLS == nil && v.INP == nil {
		return v, errNoField
	}
	return v, nil
}
func vitalsCLI(target string, args []string) (int, error) {
	var o options
	f := flags("vitals", &o)
	field := f.Bool("field", false, "Request real-user metrics for this URL")
	f.BoolVar(&o.visible, "interactive", false, "Open a browser to measure interactions")
	duration := f.Duration("duration", 20*time.Second, "Interactive observation window")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	var v vitals
	if *field {
		if o.visible {
			return 1, errors.New("choose --field or --interactive")
		}
		endpoint, key := fieldProvider()
		data, err := fieldVitals(endpoint, target, key, o.Mobile)
		if err != nil {
			if !errors.Is(err, errFieldQuota) && key != "" {
				return 1, err
			}
			fmt.Fprintf(os.Stderr, "warning: %v. Measuring a local session instead.\n", err)
		} else {
			v = data
		}
	}
	if v.Source == "" {
		if o.visible && (*duration <= 0 || *duration >= o.Timeout) {
			return 1, errors.New("use a positive --duration shorter than --timeout")
		}
		src, err := audit.Script(context.Background(), "web-vitals@6.2.3/dist/web-vitals.iife.js", "1e5e9b9af6b8d71cfef508e5a869c53b4cf2bbccad8c9b5ac664c34e93f6151a")
		if err != nil {
			return 1, err
		}
		err = o.withBrowser(func(ctx context.Context, p *audit.Page) error {
			if err := p.Preload(src + "\n" + `
 window.__zincVitals = {lcp:null,cls:null,inp:null};
 for (const key of ['LCP','CLS','INP']) webVitals['on'+key](m=>window.__zincVitals[key.toLowerCase()]=m.value,{reportAllChanges:true});
 `); err != nil {
				return err
			}
			if err := o.Load(ctx, p, target); err != nil {
				return err
			}
			if o.visible {
				fmt.Fprintf(os.Stderr, "Interact with the page for %s. Keep the window open.\n", *duration)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(*duration):
				}
			}
			return p.Eval("({...window.__zincVitals,url:location.href})", &v)
		})
		if err != nil {
			return 1, err
		}
		v.Source = "local session"
	}
	if o.json || o.output != "" {
		return 0, outputJSON(o.output, v)
	}
	fmt.Printf("%s %s · %s\nLCP %s   CLS %s   INP %s\n", v.Source, v.Device, safeText(v.URL), display(v.LCP, "ms"), display(v.CLS, ""), display(v.INP, "ms"))
	if v.INP == nil && v.Source == "local session" {
		fmt.Println("No interaction recorded. Try --interactive in a supported browser.")
	}
	return 0, nil
}
