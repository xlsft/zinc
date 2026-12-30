package cli

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"

	"github.com/xlsft/zinc/internal/storage"
)

func execBrowser(binary string, args, env []string) (int, error) {
	cmd := exec.Command(binary, args...)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	defer close(sigCh)
	defer signal.Stop(sigCh)

	if err := cmd.Start(); err != nil {
		return 1, fmt.Errorf("failed to start browser: %w", err)
	}

	go func() {
		for sig := range sigCh {
			if runtime.GOOS == "windows" {
				_ = cmd.Process.Kill()
			} else {
				_ = cmd.Process.Signal(sig)
			}
		}
	}()

	if err := cmd.Wait(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode(), nil
		}
		return 1, err
	}
	return 0, nil
}

func profileArgs(name, version string, profile func([]string, string) []string, args []string) ([]string, error) {
	root, err := storage.Dir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(root, "profiles", name, version)
	withProfile := profile(args, path)
	if len(withProfile) != len(args) {
		if err := os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
	}
	return withProfile, nil
}
