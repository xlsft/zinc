package cli

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/xlsft/zinc/internal/browser"
)

func browsers() browser.Manager {
	return browser.Manager{Log: os.Stderr, Progress: isTerminal(os.Stderr.Fd())}
}

func cmdInstall(target string) error {
	b, err := browsers().Install(context.Background(), target)
	if err != nil {
		return err
	}
	fmt.Printf("%s %s installed in %s\n", b.Name, b.Version, b.Path)
	return nil
}

func cmdRun(target string, args []string, cached bool) (int, error) {
	return browsers().Run(context.Background(), target, args, cached, execBrowser)
}

func cmdList(target string) error {
	versions, err := browsers().List(context.Background(), target)
	if err != nil {
		return err
	}
	if len(versions) == 0 {
		if browser.IsLocalQuery(target) {
			return printPaged("No local installation found\n")
		}
		return printPaged("No installable versions found\n")
	}
	return printPaged(strings.Join(versions, "\n") + "\n")
}

func cmdCachePrune() error {
	return browser.Prune(func(name string) { fmt.Println("removed", name) })
}

func cmdCacheList() error {
	versions, err := browser.Cached()
	if err != nil {
		return err
	}
	if len(versions) == 0 {
		fmt.Println("Cache is empty")
	}
	for _, v := range versions {
		fmt.Println(v)
	}
	return nil
}
