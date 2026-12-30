// Package audit runs page checks in disposable browser profiles.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/xlsft/zinc/internal/browser"
	"github.com/xlsft/zinc/internal/driver"
)

type Options struct {
	Browser              string
	Width, Height        int
	DelayMS              int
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
	if !ValidSize(o.Width, o.Height) || o.Timeout <= 0 || o.DelayMS < 0 || o.DelayMS > 600000 {
		return errors.New("invalid viewport, timeout or delay")
	}
	return nil
}

func ValidSize(w, h int) bool { return w > 0 && h > 0 && w <= 16384 && h <= 16384 && w*h <= 40000000 }

func PageURL(s string) (string, error) {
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

type Page struct {
	*driver.Session
	Target, Version string
}

func (o Options) WithBrowser(parent context.Context, manager browser.Manager, visible bool, fn func(context.Context, *Page) error) error {
	return manager.WithBuild(parent, o.Browser, o.Cached, func(build browser.Build) error {
		ctx, cancel := context.WithTimeout(parent, o.Timeout)
		defer cancel()
		session, err := driver.Start(ctx, build.Path, build.Name == "firefox", visible)
		if err != nil {
			if ctx.Err() != nil {
				return fmt.Errorf("browser session ended: %w", ctx.Err())
			}
			return err
		}
		defer session.Close()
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
	case <-time.After(time.Duration(o.DelayMS) * time.Millisecond):
		return nil
	}
}

func JSString(v string) string { b, _ := json.Marshal(v); return string(b) }
