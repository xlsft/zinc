package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/field"
	"github.com/xlsft/zinc/internal/report"
)

func vitalsCLI(target string, args []string) (int, error) {
	var o options
	f := flags("vitals", &o)
	includeField := f.Bool("field", false, "Request real-user metrics for this URL")
	f.BoolVar(&o.visible, "interactive", false, "Open a browser to measure interactions")
	duration := f.Duration("duration", 20*time.Second, "Interactive observation window")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	var v field.Vitals
	if *includeField {
		if o.visible {
			return 1, errors.New("choose --field or --interactive")
		}
		endpoint, key := field.Provider()
		data, err := field.FetchVitals(endpoint, target, key, o.Mobile)
		if err != nil {
			if !errors.Is(err, field.ErrQuota) && key != "" {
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
	fmt.Printf("%s %s · %s\nLCP %s   CLS %s   INP %s\n", v.Source, v.Device, safeText(v.URL), report.Value(v.LCP, "ms"), report.Value(v.CLS, ""), report.Value(v.INP, "ms"))
	if v.INP == nil && v.Source == "local session" {
		fmt.Println("No interaction recorded. Try --interactive in a supported browser.")
	}
	return 0, nil
}
