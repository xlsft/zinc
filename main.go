package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	if os.Args[1] == "--version" || os.Args[1] == "-v" {
		fmt.Println("zinc", appVersion)
		os.Exit(0)
	}

	switch os.Args[1] {
	case "install":
		if len(os.Args) < 3 {
			printUsage()
			os.Exit(1)
		}
		if err := cmdInstall(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	case "run":
		if len(os.Args) < 3 {
			printUsage()
			os.Exit(1)
		}
		code, err := cmdRun(os.Args[2], os.Args[3:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		os.Exit(code)
	case "list":
		prefix := ""
		if len(os.Args) >= 3 {
			prefix = os.Args[2]
		}
		if err := cmdList(prefix); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
	case "cache":
		if len(os.Args) < 3 {
			printUsage()
			os.Exit(1)
		}
		switch os.Args[2] {
		case "list":
			if err := cmdCacheList(); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
		case "prune":
			if err := cmdCachePrune(); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
		default:
			printUsage()
			os.Exit(1)
		}
	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`zinc - Chrome version manager

Usage:
  zinc install <version>   Download a Chrome version into ~/.zinc/cache
  zinc run <version> [args...]  Download if needed and run a Chrome version
  zinc list [prefix]       List installable versions (optionally filtered by prefix)
  zinc cache list          List downloaded versions
  zinc cache prune         Remove all downloaded versions

Flags:
  -v, --version            Print zinc version

Version can be:
  latest                   The newest available version
  149.0.7827.196           Exact version
  115                      Latest version starting with "115"`)
}
