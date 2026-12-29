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
		printHelp((*helpPage).overview)
		return 1, nil
	}
	command, args := args[0], args[1:]
	if audits[command] != nil {
		return auditCLI(command, args)
	}
	if len(args) > 0 && help(args[0]) {
		printBrowserHelp(command)
		return 0, nil
	}
	if help(command) {
		printHelp((*helpPage).overview)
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
				printBrowserHelp("run")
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
			printBrowserHelp("cache " + args[0])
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
	var usage helpPage
	usage.overview()
	fmt.Print(usage.String())
	return 1, fmt.Errorf("invalid arguments for %q", command)
}
