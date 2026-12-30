package main

import (
	"fmt"
	"os"

	"github.com/xlsft/zinc/internal/cli"
)

func main() {
	code, err := cli.Run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	os.Exit(code)
}
