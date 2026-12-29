package main

import (
	"fmt"
	"os"
)

func main() {
	code, err := runCLI(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	os.Exit(code)
}

func help(arg string) bool { return arg == "--help" || arg == "-h" }

func runCLI(args []string) (int, error) {
	if len(args) == 0 {
		printUsage()
		return 1, nil
	}
	command, args := args[0], args[1:]
	if audits[command] != nil {
		return auditCLI(command, args)
	}
	if help(command) || (len(args) > 0 && help(args[0])) {
		printUsage()
		return 0, nil
	}
	switch command {
	case "--version", "-v":
		fmt.Println("zinc", appVersion)
		return 0, nil
	case "install":
		if len(args) == 1 {
			return 0, cmdInstall(args[0])
		}
	case "run":
		cacheOnly := false
		for len(args) > 0 && (args[0] == "--cache" || args[0] == "-c") {
			cacheOnly = true
			args = args[1:]
		}
		if len(args) > 0 {
			if help(args[0]) {
				printUsage()
				return 0, nil
			}
			return cmdRun(args[0], args[1:], cacheOnly)
		}
	case "list":
		if len(args) == 0 {
			return 0, cmdList("")
		}
		if len(args) == 1 {
			return 0, cmdList(args[0])
		}
	case "cache":
		if len(args) == 2 && help(args[1]) {
			printUsage()
			return 0, nil
		}
		if len(args) == 1 {
			switch args[0] {
			case "list":
				return 0, cmdCacheList()
			case "prune":
				return 0, cmdCachePrune()
			}
		}
	}
	printUsage()
	return 1, fmt.Errorf("invalid arguments for %q", command)
}

func printUsage() {
	fmt.Println(`zinc - browser version manager and page diagnostics

Usage:
  zinc install <target>                 Download a browser into ~/.zinc/cache
  zinc run [-c | --cache] <target> [args...]  Launch a browser
  zinc list [prefix | browser[@prefix]]       List available builds
  zinc cache list                       List downloaded versions
  zinc cache prune                      Remove downloaded builds and cached field data
  zinc a11y <url> [options]             Check accessibility with axe-core
  zinc snap <url> [options]             Capture a screenshot (alias: screenshot)
  zinc check <url> [options]            Measure loading, transfers and page errors
  zinc inspect <url> [options]          Inspect network, console, DOM and resources
  zinc lighthouse <url> [options]       Run Lighthouse (setup: zinc lighthouse install)
  zinc vitals <url> [options]           Measure local or real-user Web Vitals
  zinc compare <a> <b> [options]        Compare URLs, browsers or screenshots
  zinc report <url> [options]           Save an offline dashboard and audit files
  zinc -v, --version                    Print Zinc version
  zinc -h, --help                       Print usage

Targets:
  Chrome (default)    latest, 115, 115.0.5790, 155.0.8059.84
  chrome@<version>    Also stable, beta, dev, canary
  firefox@<version>   Release or ESR, e.g. latest, 140, 140.0, stable, esr
  Local only          chrome@system, chromium@system, edge@system, safari@system, safari@preview

Use zinc <command> --help for options. Page commands take the URL first.
Use zinc run -c or --cache before the target to run a cached build without downloading.
Arguments after the target go to the browser. Safari accepts URLs or --version.`)
}
