package report

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/xlsft/zinc/internal/audit"
)

type lhCategory struct {
	Title     string
	Score     *float64
	AuditRefs []struct{ ID, Group string }
}
type lhAudit struct {
	Title, DisplayValue, Description, ScoreDisplayMode, ErrorMessage string
	Score                                                            *float64
	Details                                                          json.RawMessage
}
type Lighthouse struct {
	LighthouseVersion, FetchTime, FinalDisplayedURL, UserAgent string
	RunWarnings                                                []string
	Categories                                                 map[string]lhCategory
	Audits                                                     map[string]lhAudit
	ConfigSettings                                             struct {
		FormFactor, ThrottlingMethod string
		ScreenEmulation              struct{ Width, Height int }
		Throttling                   struct{ RttMs, ThroughputKbps, CPUSlowdownMultiplier float64 }
	}
}

func categoryScore(c lhCategory) string {
	if c.Score == nil {
		return "n/a"
	}
	return fmt.Sprintf("%.0f / 100", *c.Score*100)
}
func (r Data) Scores() []comparison {
	var rows []comparison
	for _, id := range sortedKeys(r.Lighthouse.Categories) {
		c := r.Lighthouse.Categories[id]
		rows = append(rows, comparison{c.Title, categoryScore(c), categoryScore(r.MobileLH.Categories[id])})
	}
	return rows
}
func (r Data) LabMetrics() []comparison {
	var rows []comparison
	for _, x := range []struct{ id, label string }{
		{"first-contentful-paint", "FCP"}, {"largest-contentful-paint", "LCP"}, {"total-blocking-time", "TBT"},
		{"cumulative-layout-shift", "CLS"}, {"speed-index", "Speed Index"}, {"interactive", "Interactive"},
		{"max-potential-fid", "Max potential FID"}, {"bootup-time", "JS execution"}, {"mainthread-work-breakdown", "Main thread"},
	} {
		a, b := r.Lighthouse.Audits[x.id].DisplayValue, r.MobileLH.Audits[x.id].DisplayValue
		if a == "" && b == "" {
			continue
		}
		if a == "" {
			a = "n/a"
		}
		if b == "" {
			b = "n/a"
		}
		rows = append(rows, comparison{x.label, a, b})
	}
	return rows
}

func sortedKeys[T any](m map[string]T) []string {
	ids := make([]string, 0, len(m))
	for k := range m {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	return ids
}

type auditNote struct {
	Category, Title, Value, Reason string
	Examples                       []string
}

func (l Lighthouse) Findings() []auditNote {
	var notes []auditNote
	seen := map[string]bool{}
	for _, id := range sortedKeys(l.Categories) {
		c := l.Categories[id]
		for _, ref := range c.AuditRefs {
			a := l.Audits[ref.ID]
			if seen[ref.ID] || ref.Group == "metrics" || a.Title == "" {
				continue
			}
			failed := a.ErrorMessage != "" || a.Score != nil && *a.Score < 1
			informative := ref.ID == "lcp-breakdown-insight" || ref.ID == "third-parties-insight" || a.ScoreDisplayMode == "informative" && a.DisplayValue != ""
			if (!failed && !informative) || a.ScoreDisplayMode == "notApplicable" {
				continue
			}
			seen[ref.ID] = true
			reason := a.Description
			if a.ErrorMessage != "" {
				reason = a.ErrorMessage
			}
			notes = append(notes, auditNote{c.Title, a.Title, a.DisplayValue, reason, examples(a.Details)})
		}
	}
	return notes
}

// Lighthouse emits checklists, nested tables and DOM nodes. Keep a few concrete
// examples in the portable summary. Full details stay in the raw reports.
func examples(data json.RawMessage) []string {
	var detail struct{ Items json.RawMessage }
	if json.Unmarshal(data, &detail) != nil || len(detail.Items) == 0 {
		return nil
	}
	var rows []json.RawMessage
	var result []string
	if detail.Items[0] == '{' {
		var checks map[string]struct {
			Label string
			Value bool
		}
		if json.Unmarshal(detail.Items, &checks) != nil {
			return nil
		}
		for _, k := range sortedKeys(checks) {
			if !checks[k].Value {
				result = append(result, checks[k].Label)
			}
		}
		return result
	}
	if json.Unmarshal(detail.Items, &rows) != nil {
		return nil
	}
	for _, raw := range rows {
		var x struct {
			URL, Selector, Entity, Label                        string
			Source                                              struct{ URL string }
			Node                                                struct{ Selector string }
			Duration, WastedBytes, TransferSize, MainThreadTime float64
		}
		if err := json.Unmarshal(raw, &x); err != nil {
			continue
		}
		var parts []string
		for _, s := range []string{x.Label, x.Entity, x.Node.Selector, x.Selector} {
			if s != "" {
				parts = append(parts, s)
			}
		}
		for _, s := range []string{x.URL, x.Source.URL} {
			if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
				parts = append(parts, audit.CleanURL(s))
			}
		}
		if x.WastedBytes > 0 {
			parts = append(parts, kb(int64(x.WastedBytes))+" potential savings")
		}
		if x.TransferSize > 0 {
			parts = append(parts, kb(int64(x.TransferSize)))
		}
		if x.Duration > 0 {
			parts = append(parts, fmt.Sprintf("%.0f ms", x.Duration))
		}
		if x.MainThreadTime > 0 {
			parts = append(parts, fmt.Sprintf("%.0f ms on main thread", x.MainThreadTime))
		}
		if len(parts) > 0 {
			result = append(result, strings.Join(parts, " · "))
		} else if len(raw) > 0 && raw[0] == '{' {
			result = append(result, examples(raw)...)
		}
		if len(result) >= 5 {
			return result[:5]
		}
	}
	return result
}

// Count each audit once. Numeric scores are graded metrics, not pass/fail checks.
type auditCoverage struct {
	Total, Passed, Review, Manual, NA, Info, Errors int
	ManualChecks                                    []string
}

func (l Lighthouse) Coverage() auditCoverage {
	c := auditCoverage{Total: len(l.Audits)}
	for _, a := range l.Audits {
		switch a.ScoreDisplayMode {
		case "notApplicable":
			c.NA++
		case "manual":
			c.Manual++
			c.ManualChecks = append(c.ManualChecks, a.Title)
		case "error":
			c.Errors++
		case "numeric", "informative":
			c.Info++
		default:
			if a.Score == nil {
				c.Info++
			} else if *a.Score == 1 {
				c.Passed++
			} else {
				c.Review++
			}
		}
	}
	sort.Strings(c.ManualChecks)
	return c
}
