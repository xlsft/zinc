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
	fmt.Println(`zinc - Chrome version manager

Usage:
  zinc install <version>   Download a Chrome version into ~/.zinc/cache
  zinc run [--cache] <version> [args...]  Download if needed and run a Chrome version
  zinc list [prefix]       List installable versions (optionally filtered by prefix)
  zinc cache list          List downloaded versions
  zinc cache prune         Remove all downloaded versions

Flags:
  -h, --help               Print usage
  -c, --cache              run: only use a version already in the cache; never download
  -v, --version            Print zinc version

Version can be:
  latest                   The newest available version
  149.0.7827.196           Exact version
  115                      Latest version starting with "115"`)
}
