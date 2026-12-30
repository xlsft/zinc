package report

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestReportLabProfiles(t *testing.T) {
	var r Data
	data := `{"categories":{"performance":{"title":"Performance","score":0.91,"auditRefs":[{"id":"unused-css-rules"},{"id":"speed-index","group":"metrics"}]}},"audits":{"speed-index":{"displayValue":"1.5 s","score":0.8,"title":"Speed Index"},"unused-css-rules":{"title":"Reduce CSS","score":0,"details":{"items":[{"url":"https://a.test/file?secret=yes","wastedBytes":30000}]}}},"runWarnings":["<script>alert(1)</script>"]}`
	if err := json.Unmarshal([]byte(data), &r.Lighthouse); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"categories":{"performance":{"title":"Performance","score":0.75}},"audits":{"speed-index":{"displayValue":"3.4 s"}}}`), &r.MobileLH); err != nil {
		t.Fatal(err)
	}
	html, err := Render(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"91 / 100", "75 / 100", "1.5 s", "3.4 s", "30.0 KB potential savings", "https://a.test/file", "&lt;script&gt;"} {
		if !bytes.Contains(html, []byte(want)) {
			t.Errorf("missing %s", want)
		}
	}
	if bytes.Contains(html, []byte("secret")) || bytes.Contains(html, []byte("<script>")) {
		t.Fatal("unsafe audit detail")
	}
	if len(r.Lighthouse.Findings()) != 1 {
		t.Fatal("unexpected findings")
	}
}
func TestLabExamples(t *testing.T) {
	tests := []struct{ input, want string }{
		{`{"items":{"slow":{"value":false,"label":"Slow server"},"ok":{"value":true}}}`, "Slow server"},
		{`{"items":[{"items":[{"label":"Render delay","duration":105}]}]}`, "Render delay · 105 ms"},
		{`{"items":[{"node":{"selector":"main > a"}}]}`, "main > a"},
	}
	for _, tt := range tests {
		got := examples([]byte(tt.input))
		if len(got) != 1 || got[0] != tt.want {
			t.Error(got)
		}
	}
}

func TestAuditCoverage(t *testing.T) {
	var lab Lighthouse
	if err := json.Unmarshal([]byte(`{"audits":{"a":{"score":1},"b":{"score":0.4},"c":{"scoreDisplayMode":"manual","title":"Check keyboard"},"d":{"scoreDisplayMode":"numeric","score":0.5},"e":{"scoreDisplayMode":"notApplicable"},"f":{"scoreDisplayMode":"error"}}}`), &lab); err != nil {
		t.Fatal(err)
	}
	c := lab.Coverage()
	if c.Total != 6 || c.Passed != 1 || c.Review != 1 || c.Info != 1 || c.Manual != 1 || c.NA != 1 || c.Errors != 1 || c.ManualChecks[0] != "Check keyboard" {
		t.Fatal(c)
	}
}
