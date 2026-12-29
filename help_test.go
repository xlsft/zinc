package main

import (
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func captureHelp(t *testing.T, wantCode int, args ...string) string {
	t.Helper()
	out, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	prev := os.Stdout
	os.Stdout = out
	defer func() { os.Stdout = prev }()
	code, err := runCLI(args)
	if code != wantCode || err != nil {
		t.Fatalf("%v returned %d, %v", args, code, err)
	}
	if _, err = out.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(out)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "\033") || !strings.HasSuffix(text, "\n") {
		t.Fatalf("unexpected redirected help for %v: %q", args, text)
	}
	for _, line := range strings.Split(text, "\n") {
		if utf8.RuneCountInString(line) > 80 || strings.TrimRight(line, " \t") != line {
			t.Errorf("%v: check line width or trailing spaces: %q", args, line)
		}
	}
	return text
}

func TestOverview(t *testing.T) {
	plain := captureHelp(t, 0, "--help")
	if plain != captureHelp(t, 0, "-h") || plain != captureHelp(t, 1) {
		t.Fatal("expected the same overview with no arguments, -h and --help")
	}
	colored := helpPage{color: true}
	colored.overview()
	for _, want := range []string{"\033[1mQuick start", "\033[1;92mzinc check", "\033[1;94m--open", "\033[90m <url>"} {
		if !strings.Contains(colored.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
	if regexp.MustCompile(`\x1b\[[0-9;]+m`).ReplaceAllString(colored.String(), "") != plain {
		t.Error("color changed the help layout")
	}
}

func TestBrowserHelp(t *testing.T) {
	testHome(t)
	for _, cmd := range []string{"install", "run", "list", "cache", "cache list", "cache prune"} {
		args := strings.Fields(cmd)
		got := captureHelp(t, 0, append(args, "--help")...)
		if !strings.HasPrefix(got, "zinc "+cmd) || got != captureHelp(t, 0, append(args, "-h")...) {
			t.Errorf("wrong help for %s", cmd)
		}
	}
	if captureHelp(t, 0, "run", "-c", "--help") != captureHelp(t, 0, "run", "-h") {
		t.Error("cached run should show run options")
	}
}

func TestAuditHelp(t *testing.T) {
	testHome(t)
	for name := range audits {
		t.Run(name, func(t *testing.T) {
			got := captureHelp(t, 0, name, "--help")
			if !strings.HasPrefix(got, "zinc "+name+" ") || !strings.Contains(got, "\nExamples\n  zinc "+name+" ") {
				t.Error("missing usage or examples")
			}
			if got != captureHelp(t, 0, name, "-h") || got != captureHelp(t, 0, name, "example.com", "--help") {
				t.Error("help depends on argument position or spelling")
			}
			if strings.Contains(got, "Other options") {
				t.Error("assign new flags to a help section")
			}
			for _, want := range []string{"--browser <target>", "[chrome@stable]", "--timeout <duration>", "--json", "-o <"} {
				if !strings.Contains(got, want) {
					t.Errorf("missing %s", want)
				}
			}
		})
	}
	if captureHelp(t, 0, "lighthouse", "install", "--help") != captureHelp(t, 0, "lighthouse", "-h") {
		t.Error("missing Lighthouse setup help")
	}
}
