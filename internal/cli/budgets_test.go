package cli

import (
	"testing"

	"github.com/xlsft/zinc/internal/audit"
)

func TestBudget(t *testing.T) {
	zero := 0.
	m := audit.Metrics{Errors: 1, JS: 500001, CLS: &zero}
	limits{LCP: &zero, CLS: &zero, JS: "500kb", Console: true}.apply(&m)
	if len(m.Failures) != 3 {
		t.Fatal(m.Failures)
	}
	for _, bad := range []string{"-5", "NaN", "inf", "1gb", "1.2mbb"} {
		if _, err := bytesLimit(bad); err == nil {
			t.Error(bad)
		}
	}
}
