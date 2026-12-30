package cli

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/storage"
)

// Pin both the package version and the content. Never evaluate an unchecked cache entry.
func auditScript(module, digest string) (string, error) {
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
	res, err := (&http.Client{Timeout: 45 * time.Second}).Get("https://cdn.jsdelivr.net/npm/" + module)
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

func axeSource() (string, error) {
	return auditScript("axe-core@4.14.1/axe.min.js", "29348999450cdf2849a8e70b7912fc2da85a849da39c0d0d5394f51d4a9ed95c")
}

type finding struct {
	ID      string `json:"id"`
	Impact  string `json:"impact"`
	Help    string `json:"help"`
	HelpURL string `json:"helpUrl"`
	Nodes   []struct {
		Target  []any  `json:"target"`
		Failure string `json:"failureSummary"`
	} `json:"nodes"`
}

type accessibility struct {
	URL        string    `json:"url"`
	Violations []finding `json:"violations"`
	Incomplete []finding `json:"incomplete"`
	Passed     int       `json:"passed"`
}

func scanAxe(p *audit.Page, src, selector string) (accessibility, error) {
	var a accessibility
	err := p.Eval(`(async()=>{`+src+"\n"+`
 const el=`+audit.JSString(selector)+`;
 const root=el?document.querySelector(el):document;
 if(!root)throw new Error("No matching element");
 const r=await window.axe.run(root);
 return {url:r.url, violations:r.violations, incomplete:r.incomplete, passed:r.passes.length}
 })()`, &a)
	return a, err
}

var severity = map[string]int{"minor": 1, "moderate": 2, "serious": 3, "critical": 4}

func (a accessibility) fails(threshold string) bool {
	for _, v := range a.Violations {
		if threshold != "" && severity[v.Impact] >= severity[threshold] {
			return true
		}
	}
	return false
}

func (a accessibility) print() {
	fmt.Printf("Accessibility  %d rules passed · %d violated · %d need review\n", a.Passed, len(a.Violations), len(a.Incomplete))
	for _, v := range a.Violations {
		fmt.Printf("\n[%s] %s · %s\n", safeText(v.Impact), safeText(v.ID), safeText(v.Help))
		for _, n := range v.Nodes {
			fmt.Printf("  %s  %s\n", safeText(fmt.Sprint(n.Target)), safeText(strings.Join(strings.Fields(n.Failure), " ")))
		}
		fmt.Println(" ", safeText(v.HelpURL))
	}
	for _, v := range a.Incomplete {
		fmt.Printf("Review  %s · %s\n", safeText(v.ID), safeText(v.Help))
	}
}

func a11yCLI(target string, args []string) (int, error) {
	var o options
	f := flags("a11y", &o)
	threshold := f.String("fail-on", "", "Choose minor, moderate, serious or critical")
	scope := f.String("selector", "", "Limit checks to matching elements")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	if *threshold != "" && severity[*threshold] == 0 {
		return 1, fmt.Errorf("unknown impact %q", *threshold)
	}
	src, err := axeSource()
	if err != nil {
		return 1, err
	}
	var a accessibility
	err = o.withBrowser(func(ctx context.Context, p *audit.Page) error {
		if err := o.Load(ctx, p, target); err != nil {
			return err
		}
		var e error
		a, e = scanAxe(p, src, *scope)
		return e
	})
	if err != nil {
		return 1, err
	}
	if o.json || o.output != "" {
		if err = outputJSON(o.output, a); err != nil {
			return 1, err
		}
	} else {
		a.print()
	}
	if a.fails(*threshold) {
		return 2, nil
	}
	return 0, nil
}
