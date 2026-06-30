package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
)

// printPaged prints content to stdout, piping through less when appropriate.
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

	cmd := exec.Command(lessPath, "-FRX")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	_, writeErr := io.WriteString(stdin, content)
	closeErr := stdin.Close()
	waitErr := cmd.Wait()

	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return waitErr
}
