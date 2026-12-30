// Package audit runs page checks in disposable browser profiles.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/xlsft/zinc/internal/browser"
	"github.com/xlsft/zinc/internal/driver"
)

type Options struct {
	Browser              string
	Width, Height        int
	Delay                time.Duration
	Timeout              time.Duration
	Wait                 string
	Mobile, Dark, Cached bool
}

func (o *Options) Normalize() error {
	w, h := 1440, 900
	if o.Mobile {
		w, h = 390, 844
	}
	if o.Width == 0 {
		o.Width = w
	}
	if o.Height == 0 {
		o.Height = h
	}
	if !ValidSize(o.Width, o.Height) || o.Timeout <= 0 || o.Delay < 0 || o.Delay > 10*time.Minute {
		return errors.New("invalid viewport, timeout or delay")
	}
	return nil
}

func ValidSize(w, h int) bool { return w > 0 && h > 0 && w <= 16384 && h <= 16384 && w*h <= 40000000 }

func PageURL(s string) (string, error) {
	// Only a scheme before the path, query or fragment belongs to this URL.
	prefix, _, explicit := strings.Cut(s, "://")
	explicit = explicit && !strings.ContainsAny(prefix, "/?#")
	if !explicit {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("expected an HTTP(S) URL without credentials")
	}
	if !explicit {
		host := u.Hostname()
		ip, _ := netip.ParseAddr(host)
		if strings.EqualFold(host, "localhost") || ip.IsLoopback() {
			u.Scheme = "http"
		}
	}
	return u.String(), nil
}

type Page struct {
	*driver.Session
	Target, Version string
}

func (o Options) WithBrowser(parent context.Context, manager browser.Manager, visible bool, fn func(context.Context, *Page) error) error {
	return manager.WithBuild(parent, o.Browser, o.Cached, func(build browser.Build) (result error) {
		ctx, cancel := context.WithTimeout(parent, o.Timeout)
		defer cancel()
		session, err := driver.Start(ctx, build.Path, build.Name == "firefox", visible)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("browser session ended: %w", ctx.Err())
			}
			return err
		}
		defer func() {
			if closeErr := session.Close(); closeErr != nil {
				result = errors.Join(result, closeErr)
			}
		}()
		p := &Page{Session: session, Target: o.Browser, Version: build.Version}
		err = fn(ctx, p)
		if ctx.Err() != nil {
			return fmt.Errorf("browser session ended: %w", ctx.Err())
		}
		return err
	})
}

func (o Options) Load(ctx context.Context, p *Page, target string) error {
	if err := p.Viewport(o.Width, o.Height, o.Mobile, o.Dark); err != nil {
		return err
	}
	if err := p.Navigate(target); err != nil {
		return err
	}
	if o.Wait != "" {
		for {
			var found bool
			if err := p.Eval("!!document.querySelector("+JSString(o.Wait)+")", &found); err != nil {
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
	case <-time.After(o.Delay):
		return nil
	}
}

func JSString(v string) string { b, _ := json.Marshal(v); return string(b) }
