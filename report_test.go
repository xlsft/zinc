package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestReportSanitizesPageContent(t *testing.T) {
	r := report{Metrics: metrics{URL: "<script>fake</script>"}, Desktop: "YWJj", Mobile: "YWJj"}
	r.Trace.Console = []message{{"error", "<script>fake</script>"}}
	html, err := render(r)
	if err != nil || bytes.Contains(html, []byte("<script>")) || !bytes.Contains(html, []byte("data:image/png;base64,YWJj")) {
		t.Fatal("bad report escaping", err)
	}
}
func TestHAROmitsPrivateData(t *testing.T) {
	trace := telemetry{Network: []*request{{URL: "https://user:secret@example.com/x?token=secret#secret", headers: json.RawMessage(`{"Set-Cookie":"secret"}`)}}}
	b, err := json.Marshal(trace.har())
	if err != nil || bytes.Contains(b, []byte("secret")) || !bytes.Contains(b, []byte("https://example.com/x")) {
		t.Fatal(string(b), err)
	}
}

func TestReportLayout(t *testing.T) {
	r := report{
		Metrics: metrics{URL: "https://example.com/", Browser: "firefox@esr", Version: "153.9.0esr", Viewport: "1440x900", Failed: 1},
		Desktop: "YWJj", Mobile: "ZGVm",
	}
	body, err := render(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"Firefox ESR 153.9.0esr", "1440 × 900", "Review 1 issue", `class="jump" href="#diagnostics"`} {
		if !bytes.Contains(body, []byte(token)) {
			t.Errorf("expected %q", token)
		}
	}
	for _, source := range []string{"data:image/png;base64,YWJj", "data:image/png;base64,ZGVm"} {
		if bytes.Count(body, []byte(source)) != 1 {
			t.Errorf("expected one embedded image for %s", source)
		}
	}
	for _, absent := range []string{"#lighthouse", "<script", "ZgotmplZ", "firefox@esr"} {
		if bytes.Contains(body, []byte(absent)) {
			t.Errorf("unexpected %q", absent)
		}
	}
}

func TestReportWithUnscoredCategory(t *testing.T) {
	var r report
	err := json.Unmarshal([]byte(`{"categories":{"performance":{"title":"Performance","score":0},"seo":{"title":"SEO","score":null}}}`), &r.Lighthouse)
	if err != nil {
		t.Fatal(err)
	}
	html, err := render(r)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(html, []byte("<progress ")) != 1 || !bytes.Contains(html, []byte(`value="0"`)) || !bytes.Contains(html, []byte("SEO</dt><dd>n/a")) {
		t.Fatal("unavailable and zero scores must be distinct")
	}
}
