package main

import (
	"fmt"
	"os"
	"os/exec"
)

// printPaged prints content to stdout, paging through less when appropriate.
func printPaged(content string) error {
	if !isTerminal(os.Stdout.Fd()) {
		_, err := fmt.Fprint(os.Stdout, content)
		return err
	}

	lessPath, err := exec.LookPath("less")
	if err != nil {
		fmt.Fprintln(os.Stderr, "warning: 'less' not found; install it for paged output")
		_, err := fmt.Fprint(os.Stdout, content)
		return err
	}

	tmpFile, err := os.CreateTemp("", "zinc-list-*.txt")
	if err != nil {
		_, _ = fmt.Fprint(os.Stdout, content)
		return err
	}
	defer os.Remove(tmpFile.Name())

	if _, err := tmpFile.WriteString(content); err != nil {
		tmpFile.Close()
		_, _ = fmt.Fprint(os.Stdout, content)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		_, _ = fmt.Fprint(os.Stdout, content)
		return err
	}

	cmd := exec.Command(lessPath, "-FRX", tmpFile.Name())
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Run(); err != nil {
		// Fall back to plain output so the user still sees the list.
		_, _ = fmt.Fprint(os.Stdout, content)
		return err
	}
	return nil
}
