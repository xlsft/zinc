package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"
	"unicode"
	"zinc/internal/driver"
)

type options struct {
	browser, output, wait               string
	width, height, delay                int
	mobile, dark, cached, json, visible bool
	timeout                             time.Duration
}

func (o *options) flags(f *flag.FlagSet) {
	f.StringVar(&o.browser, "browser", "chrome@stable", "Chrome or Firefox target, chromium@system or edge@system")
	f.BoolVar(&o.cached, "cache", false, "require a cached browser")
	f.BoolVar(&o.mobile, "mobile", false, "emulate a mobile viewport in Chromium")
	f.BoolVar(&o.dark, "dark", false, "prefer dark colors in Chromium")
	f.IntVar(&o.width, "width", 0, "viewport width in CSS pixels")
	f.IntVar(&o.height, "height", 0, "viewport height in CSS pixels")
	f.StringVar(&o.wait, "wait", "", "wait for a CSS selector")
	f.IntVar(&o.delay, "delay", 300, "settle time after load in milliseconds")
	f.DurationVar(&o.timeout, "timeout", 60*time.Second, "time limit per page, e.g. 30s")
	f.BoolVar(&o.json, "json", false, "write machine-readable JSON")
	f.StringVar(&o.output, "o", "", "output path")
}

func (o *options) parse(f *flag.FlagSet, args []string) error {
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", f.Arg(0))
	}
	w, h := 1440, 900
	if o.mobile {
		w, h = 390, 844
	}
	if o.width == 0 {
		o.width = w
	}
	if o.height == 0 {
		o.height = h
	}
	if !validSize(o.width, o.height) || o.timeout <= 0 || o.delay < 0 || o.delay > 600000 {
		return errors.New("invalid viewport, timeout or delay")
	}
	return nil
}

func validSize(w, h int) bool { return w > 0 && h > 0 && w <= 16384 && h <= 16384 && w*h <= 40000000 }

func pageURL(s string) (string, error) {
	if !strings.Contains(s, "://") {
		prefix := "https://"
		host := strings.SplitN(s, "/", 2)[0]
		if strings.HasPrefix(host, "localhost:") || host == "localhost" || strings.HasPrefix(host, "127.0.0.1:") || host == "127.0.0.1" || strings.HasPrefix(host, "[::1]") {
			prefix = "http://"
		}
		s = prefix + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("expected an HTTP(S) URL without credentials")
	}
	return u.String(), nil
}

type auditCommand func(string, []string) (int, error)

var audits = map[string]auditCommand{
	"a11y":       a11yCLI,
	"check":      checkCLI,
	"compare":    compareCLI,
	"inspect":    inspectCLI,
	"lighthouse": lighthouseCLI,
	"report":     reportCLI,
	"screenshot": snapCLI,
	"snap":       snapCLI,
	"vitals":     vitalsCLI,
}

func auditCLI(name string, args []string) (int, error) {
	if len(args) == 0 {
		return 1, fmt.Errorf("missing URL, see zinc %s --help", name)
	}
	if help(args[0]) || help(args[len(args)-1]) {
		switch name {
		case "compare":
			fmt.Println("Usage: zinc compare <a> <b> [options]")
		case "lighthouse":
			fmt.Println("Setup: zinc lighthouse install\nUsage: zinc lighthouse <url> [options]")
		default:
			fmt.Printf("Usage: zinc %s <url> [options]\n", name)
		}
		return audits[name]("", nil)
	}
	if name == "lighthouse" && len(args) == 1 && args[0] == "install" {
		return 0, installLighthouse()
	}
	if name == "compare" {
		return compareCLI(args[0], args[1:])
	}
	target, err := pageURL(args[0])
	if err != nil {
		return 1, err
	}
	return audits[name](target, args[1:])
}

func flags(name string, o *options) *flag.FlagSet {
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(io.Discard)
	o.flags(f)
	return f
}
func showFlags(f *flag.FlagSet) (int, error) {
	f.SetOutput(os.Stdout)
	f.PrintDefaults()
	return 0, nil
}

type page struct {
	*driver.Session
	Target, Version string
}

func (o options) withBrowser(fn func(context.Context, *page) error) error {
	var binary, version string
	var firefox bool
	if b, ok := localBrowsers[o.browser]; ok {
		if b.safari || o.cached {
			return errors.New("audits require Chrome, Firefox, or a local Edge or Chromium without --cache")
		}
		path, err := b.locate()
		if err != nil {
			return err
		}
		binary, version = path, "system"
	} else {
		b, q, err := selector(o.browser, false)
		if err != nil {
			return err
		}
		lock, err := cacheLock(false)
		if err != nil {
			return err
		}
		defer lock.Close()
		build, err := b.ensure(q, o.cached)
		if err != nil {
			return err
		}
		binary, version, firefox = build.binary, build.version, b.name == "firefox"
	}
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(parent, o.timeout)
	defer cancel()
	session, err := driver.Start(ctx, binary, firefox, o.visible)
	if err != nil {
		return err
	}
	defer session.Close()
	p := &page{Session: session, Target: o.browser, Version: version}
	err = fn(ctx, p)
	if ctx.Err() != nil {
		return fmt.Errorf("browser session ended: %w", ctx.Err())
	}
	return err
}

func (o options) load(ctx context.Context, p *page, target string) error {
	if err := p.Viewport(o.width, o.height, o.mobile, o.dark); err != nil {
		return err
	}
	if err := p.Navigate(target); err != nil {
		return err
	}
	if o.wait != "" {
		for {
			var found bool
			if err := p.Eval("!!document.querySelector("+jsString(o.wait)+")", &found); err != nil {
				return err
			}
			if found {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(o.delay) * time.Millisecond):
		return nil
	}
}

func jsString(v string) string { b, _ := json.Marshal(v); return string(b) }
func outputJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if path != "" {
		return writeAtomic(path, data)
	}
	_, err = os.Stdout.Write(data)
	return err
}
func safeText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}
