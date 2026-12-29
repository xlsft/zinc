package main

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

var errNoField = errors.New("CrUX has insufficient data for this page and device")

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
	if key == "" {
		return v, errors.New("set CRUX_API_KEY to request field data")
	}
	v.Source = "CrUX p75"
	v.URL = target
	v.Device = "DESKTOP"
	if mobile {
		v.Device = "PHONE"
	}
	response, err := queryCrUX(endpoint, key, "url", target, v.Device)
	if err != nil {
		return v, err
	}
	v.Period = response.Record.CollectionPeriod
	for key, dest := range map[string]**float64{"largest_contentful_paint": &v.LCP, "interaction_to_next_paint": &v.INP, "cumulative_layout_shift": &v.CLS} {
		n := response.Record.Metrics[key].Percentiles.P75
		if n != "" {
			value, e := n.Float64()
			if e != nil {
				return v, e
			}
			*dest = &value
		}
	}
	if v.LCP == nil && v.CLS == nil && v.INP == nil {
		return v, errors.New("no CrUX percentiles returned")
	}
	return v, nil
}
func vitalsCLI(target string, args []string) (int, error) {
	var o options
	f := flags("vitals", &o)
	field := f.Bool("field", false, "query Google CrUX for this URL (requires CRUX_API_KEY)")
	f.BoolVar(&o.visible, "interactive", false, "open a browser to measure interactions")
	duration := f.Duration("duration", 20*time.Second, "interactive observation window")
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
		data, err := fieldVitals(cruxEndpoint, target, os.Getenv("CRUX_API_KEY"), o.mobile)
		if err != nil {
			return 1, err
		}
		v = data
	} else {
		if o.visible && (*duration <= 0 || *duration >= o.timeout) {
			return 1, errors.New("use a positive --duration shorter than --timeout")
		}
		src, err := auditScript("web-vitals@6.2.3/dist/web-vitals.iife.js", "1e5e9b9af6b8d71cfef508e5a869c53b4cf2bbccad8c9b5ac664c34e93f6151a")
		if err != nil {
			return 1, err
		}
		err = o.withBrowser(func(ctx context.Context, p *page) error {
			if err := p.Preload(src + "\n" + `
 window.__zincVitals = {lcp:null,cls:null,inp:null};
 for (const key of ['LCP','CLS','INP']) webVitals['on'+key](m=>window.__zincVitals[key.toLowerCase()]=m.value,{reportAllChanges:true});
 `); err != nil {
				return err
			}
			if err := o.load(ctx, p, target); err != nil {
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
	if v.INP == nil && !*field {
		fmt.Println("No interaction recorded. Try --interactive in a supported browser.")
	}
	return 0, nil
}
