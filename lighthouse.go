package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

const lhVersion = "13.9.1"

func lighthouseDir() (string, error) {
	root, err := zincDir()
	return filepath.Join(root, "lighthouse-"+lhVersion), err
}
func installLighthouse() error {
	dir, err := lighthouseDir()
	if err != nil {
		return err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	args := []string{"install", "--prefix", ".", "--ignore-scripts", "--no-fund", "--no-audit", "--save-exact", "lighthouse@" + lhVersion}
	cmd := exec.Command("npm", args...)
	if runtime.GOOS == "windows" {
		cmd = exec.Command("cmd.exe", append([]string{"/d", "/c", "npm.cmd"}, args...)...)
	}
	cmd.Dir = dir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

const lhRunner = `
import lighthouse from 'lighthouse';
import desktop from 'lighthouse/core/config/desktop-config.js';
import {writeFileSync} from 'node:fs';
const [url,port,mobile,count,out]=process.argv.slice(1);
for (let i=0;i<Number(count);i++) {
  const run=await lighthouse(url,{port:Number(port),output:['json','html'],logLevel:'error'},mobile==='true'?undefined:desktop);
  if (!run || run.lhr.runtimeError) throw Error(run?.lhr.runtimeError?.message || 'Lighthouse failed');
  writeFileSync(out+'/'+i+'.json',run.report[0]);
  writeFileSync(out+'/'+i+'.html',run.report[1]);
}
`

type lhResult struct {
	Categories map[string]struct {
		Title string
		Score *float64
	}
	Audits map[string]struct {
		Title        string
		Score        *float64
		DisplayValue string
	}
}

func lighthouse(o options, target string, runs int) ([]byte, []byte, lhResult, error) {
	var parsed lhResult
	dir, err := lighthouseDir()
	if err != nil {
		return nil, nil, parsed, err
	}
	if _, err = os.Stat(filepath.Join(dir, "node_modules", "lighthouse", "package.json")); err != nil {
		return nil, nil, parsed, errors.New("run zinc lighthouse install first (requires Node.js 22.19+ and npm)")
	}
	tmp, err := os.MkdirTemp("", "zinc-lh-")
	if err != nil {
		return nil, nil, parsed, err
	}
	defer os.RemoveAll(tmp)
	err = o.withBrowser(func(ctx context.Context, p *page) error {
		if p.Firefox {
			return errors.New("use a Chromium target with Lighthouse")
		}
		cmd := exec.CommandContext(ctx, "node", "--input-type=module", "-e", lhRunner, "--", target, p.Port, fmt.Sprint(o.mobile), fmt.Sprint(runs), tmp)
		cmd.Dir = dir
		cmd.Stderr = os.Stderr
		return cmd.Run()
	})
	if err != nil {
		return nil, nil, parsed, err
	}
	type run struct {
		index int
		score float64
	}
	var reports []run
	for i := 0; i < runs; i++ {
		data, err := os.ReadFile(filepath.Join(tmp, fmt.Sprintf("%d.json", i)))
		if err != nil {
			return nil, nil, parsed, err
		}
		var result lhResult
		if err = json.Unmarshal(data, &result); err != nil {
			return nil, nil, parsed, err
		}
		score := result.Categories["performance"].Score
		if score == nil {
			return nil, nil, parsed, errors.New("missing performance score in Lighthouse report")
		}
		reports = append(reports, run{i, *score})
	}
	slices.SortStableFunc(reports, func(a, b run) int {
		if a.score < b.score {
			return -1
		}
		if a.score > b.score {
			return 1
		}
		return 0
	})
	base := filepath.Join(tmp, fmt.Sprint(reports[len(reports)/2].index))
	data, err := os.ReadFile(base + ".json")
	if err != nil {
		return nil, nil, parsed, err
	}
	if err = json.Unmarshal(data, &parsed); err != nil {
		return nil, nil, parsed, err
	}
	html, err := os.ReadFile(base + ".html")
	return data, html, parsed, err
}

func openFile(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	tool := map[string]string{"darwin": "open", "linux": "xdg-open", "windows": "explorer.exe"}[runtime.GOOS]
	cmd := exec.Command(tool, abs)
	if err = cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
func lighthouseCLI(target string, args []string) (int, error) {
	var o options
	f := flag.NewFlagSet("lighthouse", flag.ContinueOnError)
	f.StringVar(&o.browser, "browser", "chrome@stable", "Chromium target")
	f.BoolVar(&o.mobile, "mobile", false, "use the Lighthouse mobile preset")
	f.BoolVar(&o.json, "json", false, "export a full Lighthouse JSON report")
	f.BoolVar(&o.cached, "cache", false, "require a cached browser")
	f.StringVar(&o.output, "o", "", "output file")
	f.DurationVar(&o.timeout, "timeout", 5*time.Minute, "time limit for all runs")
	runs := f.Int("runs", 1, "select the run with the median performance score")
	format := f.String("format", "", "json or html")
	open := f.Bool("open", false, "open the HTML report")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	if *runs < 1 || *runs > 15 || *runs%2 == 0 {
		return 1, errors.New("use an odd run count from 1 to 15")
	}
	if *format == "" {
		if *open || filepath.Ext(o.output) == ".html" {
			*format = "html"
		} else if o.json || o.output != "" {
			*format = "json"
		}
	}
	if (*format != "" && *format != "html" && *format != "json") || (*open && *format != "html") || (o.json && *format != "json") {
		return 1, errors.New("choose JSON or HTML (--open requires HTML)")
	}
	data, html, result, err := lighthouse(o, target, *runs)
	if err != nil {
		return 1, err
	}
	switch *format {
	case "json":
		if o.output != "" {
			return 0, writeAtomic(o.output, data)
		}
		_, err = os.Stdout.Write(data)
		return 0, err
	case "html":
		if o.output == "" {
			o.output = "lighthouse.html"
		}
		if err = writeAtomic(o.output, html); err != nil {
			return 1, err
		}
		fmt.Println(o.output)
		if *open {
			return 0, openFile(o.output)
		}
	default:
		for _, name := range []string{"performance", "accessibility", "best-practices", "seo"} {
			c := result.Categories[name]
			if c.Score != nil {
				fmt.Printf("%-20s %3.0f\n", safeText(c.Title), *c.Score*100)
			}
		}
		for _, name := range []string{"largest-contentful-paint", "cumulative-layout-shift", "total-blocking-time", "first-contentful-paint", "speed-index"} {
			a := result.Audits[name]
			if a.DisplayValue != "" {
				fmt.Println(safeText(a.Title), safeText(a.DisplayValue))
			}
		}
	}
	return 0, nil
}
