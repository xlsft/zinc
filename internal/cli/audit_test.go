package cli

import (
	"testing"

	"github.com/xlsft/zinc/internal/audit"
)

func TestAxeImpact(t *testing.T) {
	a := audit.Accessibility{Violations: []audit.Finding{{Impact: "serious"}}, Incomplete: []audit.Finding{{Impact: "critical"}}}
	if !fails(a, "serious") || !fails(a, "minor") || fails(a, "critical") || fails(a, "") {
		t.Fatal("wrong impact threshold")
	}
	if code, err := Run([]string{"a11y", "localhost", "--fail-on", "typo"}); code != 1 || err == nil {
		t.Fatal("invalid threshold accepted")
	}
}
