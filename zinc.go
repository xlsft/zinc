// Package zinc installs browser builds and tests pages in disposable profiles.
// Its functions return results to the caller without printing, handling signals
// or starting a separate Zinc process. Downloads use the shared ~/.zinc cache.
package zinc

import (
	"context"
	"time"

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/browser"
)

// Version identifies this build of Zinc.
const Version = "0.4.1"

// Build describes an installed browser and its executable path.
type Build = browser.Build

// Install resolves a managed target such as "chrome@stable" or "firefox@esr"
// and installs the build if necessary.
func Install(ctx context.Context, target string) (Build, error) {
	return (browser.Manager{}).Install(ctx, target)
}

// List returns matching versions in descending order, or local browser targets
// for a system query. Pass an empty string for the full Chrome catalog.
func List(ctx context.Context, query string) ([]string, error) {
	return (browser.Manager{}).List(ctx, query)
}

// Cached lists targets ready to run from the browser cache.
func Cached() ([]string, error) { return browser.Cached() }

// Options configures a single page visit. The zero value uses Chrome Stable
// at 1440x900 with a one-minute session timeout and a 300 ms settling delay.
type Options struct {
	Browser       string        // e.g. "chrome@system" or "firefox@esr"
	Cached        bool          // Only use a previously downloaded browser.
	Width, Height int           // CSS pixels
	Mobile        bool          // Chromium phone emulation, default viewport 390x844
	Dark          bool          // Request a dark color scheme in Chromium.
	Wait          string        // CSS selector to wait for before measuring
	Delay         time.Duration // Time to settle after the page and selector are ready.
	Timeout       time.Duration // Browser session only. Use ctx to bound downloads too.
}

func (o Options) prepare(ctx context.Context, raw string) (audit.Options, string, error) {
	var cfg audit.Options
	if err := ctx.Err(); err != nil {
		return cfg, "", err
	}
	url, err := audit.PageURL(raw)
	if err != nil {
		return cfg, "", err
	}
	if o.Browser == "" {
		o.Browser = "chrome@stable"
	}
	if o.Timeout == 0 {
		o.Timeout = time.Minute
	}
	if o.Delay == 0 {
		o.Delay = 300 * time.Millisecond
	}
	cfg = audit.Options{
		Browser: o.Browser, Cached: o.Cached, Width: o.Width, Height: o.Height,
		Mobile: o.Mobile, Dark: o.Dark, Wait: o.Wait, Delay: o.Delay, Timeout: o.Timeout,
	}
	err = cfg.Normalize()
	return cfg, url, err
}

// Metrics describes one navigation. Timings are in milliseconds, sizes are
// in bytes and CLS is unitless. Missing observations are nil.
type Metrics = audit.Metrics

// Check loads a page in a fresh profile and measures it once.
func Check(ctx context.Context, url string, opts Options) (Metrics, error) {
	cfg, target, err := opts.prepare(ctx, url)
	if err != nil {
		return Metrics{}, err
	}
	return cfg.Check(ctx, browser.Manager{}, target)
}

// ScreenshotOptions selects a viewport, the full page or one element.
type ScreenshotOptions struct {
	Options
	Full     bool
	Selector string // mutually exclusive with Full
	Freeze   bool   // Pause animations and wait for fonts.
	Format   string // png (default), jpeg, or webp where supported
}

// Screenshot returns encoded image bytes without writing an output file.
func Screenshot(ctx context.Context, url string, opts ScreenshotOptions) ([]byte, error) {
	cfg, target, err := opts.Options.prepare(ctx, url)
	if err != nil {
		return nil, err
	}
	shot := audit.Capture{Full: opts.Full, Selector: opts.Selector, Freeze: opts.Freeze, Format: opts.Format}
	if err := shot.Normalize(); err != nil {
		return nil, err
	}
	return cfg.Screenshot(ctx, browser.Manager{}, target, shot)
}

// AccessibilityResult includes axe-core violations and checks needing manual review.
type AccessibilityResult = audit.Accessibility

// Finding identifies an axe-core rule and the affected elements.
type Finding = audit.Finding

// Accessibility checks the document or a CSS selector using axe-core.
// On first use it downloads and verifies the pinned script.
func Accessibility(ctx context.Context, url string, opts Options, selector string) (AccessibilityResult, error) {
	cfg, target, err := opts.prepare(ctx, url)
	if err != nil {
		return AccessibilityResult{}, err
	}
	return cfg.Accessibility(ctx, browser.Manager{}, target, selector)
}
