package cli

import (
	"context"
	"path/filepath"
	"time"

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/report"
)

func (o options) sample(ctx context.Context, p *audit.Page, target, axe string) (report.Sample, []byte, error) {
	var s report.Sample
	s.Captured = time.Now().UTC().Format(time.RFC3339)
	m, t, err := o.Measure(ctx, p, target)
	if err != nil {
		return s, nil, err
	}
	s.Metrics, s.Trace = m, t
	buf, err := p.Screenshot("png", false, nil)
	if err != nil {
		return s, nil, err
	}
	s.Audit, err = audit.ScanAxe(p, axe, "")
	return s, buf, err
}

func saveSample(s report.Sample, dir, suffix string) error {
	for name, val := range map[string]any{"metrics" + suffix + ".json": s.Metrics, "network" + suffix + ".har": s.Trace.HAR(appVersion), "console" + suffix + ".json": s.Trace.Console, "a11y" + suffix + ".json": s.Audit} {
		if err := outputJSON(filepath.Join(dir, name), val); err != nil {
			return err
		}
	}
	return nil
}
