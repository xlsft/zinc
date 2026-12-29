package main

import (
	"fmt"
	"os"
	"strings"
)

// Keep styling local to help. In particular, a usage hint on an error is plain.
type helpPage struct {
	strings.Builder
	color bool
}

func printHelp(render func(*helpPage)) {
	var h helpPage
	if os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" {
		var restore func()
		h.color, restore = helpColor(os.Stdout.Fd())
		defer restore()
	}
	render(&h)
	fmt.Print(h.String())
}

func (h *helpPage) style(code, text string) string {
	if !h.color || text == "" {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

func (h *helpPage) cmd(s string) string  { return h.style("1;92", s) }
func (h *helpPage) flag(s string) string { return h.style("1;94", s) }
func (h *helpPage) dim(s string) string  { return h.style("90", s) }

func (h *helpPage) line(text string) {
	h.WriteString(text)
	h.WriteByte('\n')
}

func (h *helpPage) section(title string, note string) {
	if note != "" {
		note = h.dim("  ·  " + note)
	}
	h.line("\n" + h.style("1", title) + note)
}

func (h *helpPage) example(command, args string) {
	words := strings.Fields(args)
	for i, word := range words {
		if strings.HasPrefix(word, "-") {
			words[i] = h.flag(word)
		}
	}
	h.line("  " + strings.TrimSpace(h.cmd("zinc "+command)+" "+strings.Join(words, " ")))
}

// Pad the plain label before applying ANSI styles.
func (h *helpPage) row(name, arg, description string) {
	pad := strings.Repeat(" ", max(2, 28-len(name)-len(arg)))
	switch {
	case strings.HasPrefix(name, "-"):
		flags := strings.Split(name, ", ")
		for i, flag := range flags {
			flags[i] = h.flag(flag)
		}
		name = strings.Join(flags, ", ")
	case name != "" && name[0] >= 'a' && name[0] <= 'z':
		name = h.cmd(name)
	}
	h.line("  " + name + h.dim(arg) + pad + description)
}

func (h *helpPage) overview() {
	h.line(h.cmd("zinc") + " " + h.dim(appVersion) + "  Test websites across browser versions")
	h.section("Quick start", "")
	h.example("check", "example.com")
	h.example("run", "firefox@esr example.com")
	h.example("report", "example.com --open")

	h.section("Page diagnostics", "options go after the URL")
	h.row("check", " <url>", "Measure load times, page size and errors")
	h.row("vitals", " <url>", "Get local or real-user Web Vitals")
	h.row("a11y", " <url>", "Find accessibility issues with axe-core")
	h.row("snap", " <url>", "Take a screenshot "+h.dim("(alias: screenshot)"))
	h.row("inspect", " <url>", "Inspect requests, console logs and the DOM")
	h.row("compare", " <a> <b>", "Compare pages, browsers or screenshots")
	h.row("lighthouse", " <url>", "Run an audit "+h.dim("·")+" setup: "+h.cmd("zinc lighthouse install"))
	h.row("report", " <url>", "Save an offline HTML report")

	h.section("Browsers", "")
	h.row("run", " <target> [args...]", "Launch a browser with optional arguments")
	h.row("install", " <target>", "Download a browser to ~/.zinc/cache")
	h.row("list", " [browser@prefix]", "List available versions")
	h.row("cache list", "", "Show downloaded browsers")
	h.row("cache prune", "", "Delete cached browsers and field data")

	h.section("Targets", "")
	h.row("Chrome", " (default)", "latest, 115, chrome@stable, chrome@canary")
	h.row("Firefox", "", "firefox@stable, firefox@esr, firefox@140")
	h.row("Installed", "", "chrome@system, chromium@system, edge@system")
	h.row("", "", "safari@system, safari@preview "+h.dim("(launch only)"))

	h.section("Options", "")
	h.row("-c, --cache", "", "Use a cached build "+h.dim("·")+" "+h.cmd("zinc run")+" "+h.flag("-c")+h.dim(" <target>"))
	h.row("-v, --version", "", "Print the version")
	h.row("-h, --help", "", "Show help "+h.dim("·")+" "+h.cmd("zinc check")+" "+h.flag("--help"))
}
