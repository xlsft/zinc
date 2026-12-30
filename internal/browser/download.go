package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/xlsft/zinc/internal/storage"
)

const (
	maxIndex    = 16 << 20
	maxDownload = 1 << 30
)

func trustedSource(u *url.URL) bool {
	if u.Scheme != "https" || u.User != nil {
		return false
	}
	switch u.Host {
	case "googlechromelabs.github.io", "storage.googleapis.com", "product-details.mozilla.org", "archive.mozilla.org":
		return true
	}
	return false
}

func fetch(ctx context.Context, source string, timeout time.Duration, limit int64) (io.ReadCloser, error) {
	u, err := url.Parse(source)
	if err != nil || !trustedSource(u) {
		return nil, fmt.Errorf("unsupported download source %q", source)
	}
	client := http.Client{Timeout: timeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || !trustedSource(r.URL) {
			return errors.New("unexpected download redirect")
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("%s: %s", source, resp.Status)
	}
	if resp.ContentLength > limit {
		resp.Body.Close()
		return nil, errors.New("download exceeds size limit")
	}
	return resp.Body, nil
}

func fetchIndex(ctx context.Context, source string) ([]byte, error) {
	body, err := fetch(ctx, source, time.Minute, maxIndex)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxIndex+1))
	if len(data) > maxIndex {
		return nil, errors.New("catalog exceeds size limit")
	}
	return data, err
}

func catalog[T any](ctx context.Context, m Manager, name, source string) (T, error) {
	var data T
	dir, err := storage.Dir()
	if err != nil {
		return data, err
	}
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && info.Size() <= maxIndex && time.Since(info.ModTime()) < time.Hour {
		var cached T
		if raw, err := os.ReadFile(path); err == nil && json.Unmarshal(raw, &cached) == nil {
			return cached, nil
		}
	}
	raw, err := fetchIndex(ctx, source)
	if err != nil {
		return data, err
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		return data, fmt.Errorf("parse %s: %w", name, err)
	}
	if err := storage.WriteAtomic(path, raw); err != nil {
		fmt.Fprintln(m.log(), "warning: cannot cache catalog:", err)
	}
	return data, nil
}

type progress struct {
	written int64
	log     io.Writer
}

func (p *progress) Write(b []byte) (int, error) {
	const step = 1 << 20
	prev := p.written
	p.written += int64(len(b))
	if prev/step != p.written/step {
		fmt.Fprintf(p.log, "\r  %d MiB", p.written/step)
	}
	return len(b), nil
}

func downloadFile(ctx context.Context, m Manager, source, dst string) error {
	body, err := fetch(ctx, source, 30*time.Minute, maxDownload)
	if err != nil {
		return err
	}
	defer body.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	var w io.Writer = out
	if m.Progress {
		w = io.MultiWriter(out, &progress{log: m.log()})
		defer fmt.Fprintln(m.log())
	}
	n, err := io.Copy(w, io.LimitReader(body, maxDownload+1))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if n > maxDownload {
		return errors.New("archive exceeds size limit")
	}
	return closeErr
}
