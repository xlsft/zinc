package audit

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/xlsft/zinc/internal/browser"
	"github.com/xlsft/zinc/internal/storage"
)

// Pin both the package version and the content. Never evaluate an unchecked cache entry.
func Script(ctx context.Context, module, digest string) (string, error) {
	dir, err := storage.Dir()
	if err != nil {
		return "", err
	}
	file := filepath.Join(dir, digest+".js")
	data, err := os.ReadFile(file)
	matches := func(b []byte) bool { return fmt.Sprintf("%x", sha256.Sum256(b)) == digest }
	if err == nil && matches(data) {
		return string(data), nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://cdn.jsdelivr.net/npm/"+module, nil)
	if err != nil {
		return "", err
	}
	res, err := (&http.Client{Timeout: 45 * time.Second}).Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	data, err = io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return "", err
	}
	if res.StatusCode != 200 || !matches(data) {
		return "", fmt.Errorf("failed to verify %s (HTTP %d)", module, res.StatusCode)
	}
	if err = storage.WriteAtomic(file, data); err != nil {
		return "", err
	}
	return string(data), nil
}

func AxeSource(ctx context.Context) (string, error) {
	return Script(ctx, "axe-core@4.14.1/axe.min.js", "29348999450cdf2849a8e70b7912fc2da85a849da39c0d0d5394f51d4a9ed95c")
}

type Finding struct {
	ID      string `json:"id"`
	Impact  string `json:"impact"`
	Help    string `json:"help"`
	HelpURL string `json:"helpUrl"`
	Nodes   []struct {
		Target  []any  `json:"target"`
		Failure string `json:"failureSummary"`
	} `json:"nodes"`
}

type Accessibility struct {
	URL        string    `json:"url"`
	Violations []Finding `json:"violations"`
	Incomplete []Finding `json:"incomplete"`
	Passed     int       `json:"passed"`
}

func ScanAxe(p *Page, src, selector string) (Accessibility, error) {
	var a Accessibility
	err := p.Eval(`(async()=>{`+src+"\n"+`
 const el=`+JSString(selector)+`;
 const root=el?document.querySelector(el):document;
 if(!root)throw new Error("No matching element");
 const r=await window.axe.run(root);
 return {url:r.url, violations:r.violations, incomplete:r.incomplete, passed:r.passes.length}
 })()`, &a)
	return a, err
}

func (o Options) Accessibility(ctx context.Context, manager browser.Manager, target, selector string) (Accessibility, error) {
	src, err := AxeSource(ctx)
	if err != nil {
		return Accessibility{}, err
	}
	var result Accessibility
	err = o.WithBrowser(ctx, manager, false, func(ctx context.Context, p *Page) error {
		if err := o.Load(ctx, p, target); err != nil {
			return err
		}
		var err error
		result, err = ScanAxe(p, src, selector)
		return err
	})
	return result, err
}
