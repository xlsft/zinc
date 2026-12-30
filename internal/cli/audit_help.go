package cli

import (
	"flag"
	"strings"
)

func (h *helpPage) auditIntro(name string) {
	args := " <url> [options]"
	if name == "compare" {
		args = " <a> <b> [options]"
	}
	h.line(h.cmd("zinc "+name) + h.dim(args))
	examples := func(summary string, commands ...string) {
		h.line(summary)
		h.section("Examples", "")
		for _, args := range commands {
			h.example(name, args)
		}
	}
	switch name {
	case "check":
		examples("Measure load times, page size and errors.",
			"example.com --mobile",
			"localhost:3000 --max-lcp 2500 --max-js 500kb",
			"example.com --browser firefox@esr -o results.json")
	case "a11y":
		examples("Find accessibility issues with axe-core.",
			"example.com --selector body",
			"localhost:3000 --fail-on serious -o issues.json")
	case "snap", "screenshot":
		examples("Save a screenshot of the viewport, the full page or one element.",
			"example.com --full -o home.png",
			"example.com --selector body --clipboard",
			"example.com --sizes 390x844,1440x900 -o shots")
	case "vitals":
		examples("Measure LCP, CLS and INP locally or with real-user data.",
			"localhost:3000 --interactive --duration 30s",
			"example.com --field --mobile --json")
	case "inspect":
		examples("Export console messages, network requests and SEO metadata by default.",
			"example.com --network --console",
			"example.com --dom -o page.html",
			"example.com --har -o requests.har")
	case "compare":
		examples("Compare two URLs, one URL in two browsers or two local images.",
			"example.com localhost:3000",
			"example.com --browsers chrome@stable,firefox@esr",
			"before.png after.png --diff changes.png")
	case "lighthouse":
		h.line("Audit performance, accessibility, best practices and SEO in Chromium.")
		h.section("Setup", "requires Node.js 22.19+ and npm")
		h.example(name+" install", "")
		h.section("Examples", "")
		h.example(name, "example.com --mobile --runs 3 --open")
		h.example(name, "example.com --json -o audit.json")
	case "report":
		examples("Save an offline HTML report for desktop and mobile with screenshots.",
			"localhost:3000 --open",
			"example.com --field -o results",
			"example.com --lighthouse --runs 3 -o full-report")
	}
}

func showFlags(f *flag.FlagSet) (int, error) {
	printHelp(func(h *helpPage) { h.auditOptions(f) })
	return 0, nil
}

func (h *helpPage) auditOptions(f *flag.FlagSet) {
	// Keep descriptions and defaults on the registered flags. Each group
	// supplies their display order and the names of required values.
	seen := make(map[string]bool)
	options := func(specs ...string) {
		for _, spec := range specs {
			name, arg, _ := strings.Cut(spec, " ")
			fl := f.Lookup(name)
			if fl == nil || seen[name] {
				continue
			}
			seen[name] = true
			h.auditOption(f.Name(), fl, arg)
		}
	}

	if f.Name() == "lighthouse" {
		h.section("Audit", "")
		options("browser target", "cache", "mobile", "runs count", "timeout duration")
		h.section("Output", "")
		options("format type", "json", "o file", "open")
	} else {
		h.section("Browser and viewport", "")
		options("browser target", "cache", "mobile", "dark", "width px", "height px")
		h.section("Timing", "")
		options("wait selector", "delay ms", "timeout duration")

		switch f.Name() {
		case "check":
			h.section("Budgets", "exit 2 if a budget is exceeded")
			options("max-lcp ms", "max-cls score", "max-js size", "max-requests count", "fail-on-console-error")
		case "a11y":
			h.section("Accessibility", "exit 2 at or above the selected impact")
			options("selector css", "fail-on impact")
		case "snap":
			h.section("Capture", "choose either a full page or an element")
			options("full", "selector css", "no-animations", "format type", "clipboard")
			h.section("Batch capture", "one image per browser and viewport")
			options("browsers list", "sizes list")
		case "vitals":
			h.section("Measurement", "choose interactive or field mode")
			options("interactive", "duration time", "field")
			h.line("  " + h.dim("Field data uses CrUX with CRUX_API_KEY or public PageSpeed without a key."))
		case "inspect":
			h.section("Page data", "")
			options("console", "network", "headers", "cookies", "dom", "seo", "images", "fonts", "coverage")
			h.section("Standalone exports", "use one at a time")
			options("har", "pdf")
		case "compare":
			h.section("Comparison", "image inputs must be equal-size PNG or JPEG files")
			options("browsers a,b", "diff file")
		case "report":
			h.section("Additional data", "")
			options("field", "field-file file", "lighthouse", "runs count")
			h.line("  " + h.dim("Field data uses CrUX with CRUX_API_KEY or public PageSpeed without a key."))
			h.line("  Install Lighthouse first with " + h.cmd("zinc lighthouse install") + ".")
		}
		if f.Name() == "check" {
			h.section("Configuration and output", "")
			options("config file")
		} else {
			h.section("Output", "")
		}
		switch f.Name() {
		case "snap":
			options("json", "o path")
		case "report":
			options("json", "o dir", "open")
		default:
			options("json", "o file")
		}
	}

	other := false
	f.VisitAll(func(fl *flag.Flag) {
		if !seen[fl.Name] {
			if !other {
				h.section("Other options", "")
				other = true
			}
			options(fl.Name)
		}
	})
}

func (h *helpPage) auditOption(command string, fl *flag.Flag, arg string) {
	label := "--" + fl.Name
	if fl.Name == "o" {
		label = "-o"
	}
	if arg != "" {
		arg = " <" + arg + ">"
	}
	desc, def := fl.Usage, fl.DefValue
	switch def {
	case "false", "0":
		def = ""
	}
	// The viewport defaults depend on the device, not the flag's zero value.
	switch fl.Name {
	case "width":
		def = "1440 on desktop"
	case "height":
		def = "900 on desktop"
	case "mobile":
		if command == "report" {
			desc = "Use mobile for the main Lighthouse files"
		} else if command != "lighthouse" {
			def = "390 × 844"
		}
	case "max-js":
		desc += " " + h.dim("(e.g. 500kb)")
	case "timeout":
		if strings.HasSuffix(def, "m0s") {
			def = strings.TrimSuffix(def, "0s")
		}
	case "json":
		switch command {
		case "snap":
			desc = "Print file paths and clipboard status as JSON"
		case "report":
			desc = "Print the report path and summary as JSON"
		case "inspect":
			desc = "Wrap DOM content or the PDF path in JSON"
		}
	case "o":
		switch command {
		case "snap":
			desc = "Image file or directory for batch capture"
		case "report":
			desc, def = "New directory", "zinc-report"
		case "inspect":
			desc = "Write the selected export to a file"
		}
	}
	if command == "lighthouse" && desc != "" {
		// Keep flag's original parse-error messages unchanged.
		switch fl.Name {
		case "runs":
			desc = "Odd run count, 1 to 15 (median score)"
		case "format":
			desc = "Choose json or html"
		default:
			desc = strings.ToUpper(desc[:1]) + desc[1:]
		}
	}
	if def != "" {
		desc += h.dim(" [" + def + "]")
	}
	h.row(label, arg, desc)
}
