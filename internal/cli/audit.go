package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"
	"unicode"

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/storage"
)

type options struct {
	audit.Options
	delayMS       int
	output        string
	json, visible bool
}

func (o *options) flags(f *flag.FlagSet) {
	f.StringVar(&o.Browser, "browser", "chrome@stable", "Browser target")
	f.BoolVar(&o.Cached, "cache", false, "Use a cached browser only")
	f.BoolVar(&o.Mobile, "mobile", false, "Emulate a phone in Chromium")
	f.BoolVar(&o.Dark, "dark", false, "Request dark mode in Chromium")
	f.IntVar(&o.Width, "width", 0, "Viewport width")
	f.IntVar(&o.Height, "height", 0, "Viewport height")
	f.StringVar(&o.Wait, "wait", "", "Wait for a matching element")
	f.IntVar(&o.delayMS, "delay", 300, "Pause before measuring")
	f.DurationVar(&o.Timeout, "timeout", 60*time.Second, "Time limit per page")
	f.BoolVar(&o.json, "json", false, "Print JSON to stdout")
	f.StringVar(&o.output, "o", "", "Write JSON to a file")
}

func (o *options) parse(f *flag.FlagSet, args []string) error {
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", f.Arg(0))
	}
	if o.delayMS < 0 || o.delayMS > 600000 {
		return fmt.Errorf("invalid viewport, timeout or delay")
	}
	o.Delay = time.Duration(o.delayMS) * time.Millisecond
	return o.Normalize()
}

func (o options) withBrowser(fn func(context.Context, *audit.Page) error) error {
	parent, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return o.Options.WithBrowser(parent, browsers(), o.visible, fn)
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
		printHelp(func(h *helpPage) { h.auditIntro(name) })
		return audits[name]("", nil)
	}
	if name == "lighthouse" && len(args) == 1 && args[0] == "install" {
		return 0, installLighthouse()
	}
	if name == "compare" {
		return compareCLI(args[0], args[1:])
	}
	target, err := audit.PageURL(args[0])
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

func outputJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if path != "" {
		return storage.WriteAtomic(path, data)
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
