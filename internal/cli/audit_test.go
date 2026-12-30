package cli

import (
	"testing"

	"github.com/xlsft/zinc/internal/audit"
)

func TestPageURL(t *testing.T) {
	for raw, want := range map[string]string{"localhost:3000": "http://localhost:3000", "example.com": "https://example.com", "file:///tmp/private": "", "http://u:p@example.com": "", "https://": ""} {
		got, err := audit.PageURL(raw)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%s -> %s %v", raw, got, err)
		}
	}
}

func TestAxeImpact(t *testing.T) {
	a := audit.Accessibility{Violations: []audit.Finding{{Impact: "serious"}}, Incomplete: []audit.Finding{{Impact: "critical"}}}
	if !fails(a, "serious") || !fails(a, "minor") || fails(a, "critical") || fails(a, "") {
		t.Fatal("wrong impact threshold")
	}
	if code, err := Run([]string{"a11y", "localhost", "--fail-on", "typo"}); code != 1 || err == nil {
		t.Fatal("invalid threshold accepted")
	}
}
