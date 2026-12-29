package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"testing"
)

func TestReportSanitizesPageContent(t *testing.T) {
	r := report{Metrics: metrics{URL: "<script>fake</script>"}, Desktop: preview{Data: "YWJj"}, Mobile: preview{Data: "YWJj"}}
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
		Desktop: preview{Data: "YWJj"}, Mobile: preview{Data: "ZGVm"},
	}
	body, err := render(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"Firefox ESR 153.9.0esr", "1440 × 900", "<caption>Performance</caption>", "data:font/woff2;base64,"} {
		if !bytes.Contains(body, []byte(token)) {
			t.Errorf("expected %q", token)
		}
	}
	for _, source := range []string{"data:image/png;base64,YWJj", "data:image/png;base64,ZGVm"} {
		if bytes.Count(body, []byte(source)) != 1 {
			t.Errorf("expected one embedded image for %s", source)
		}
	}
	for _, absent := range []string{"<caption>Lighthouse</caption>", "<script", "<button", "<input", "popover", "ZgotmplZ", "firefox@esr"} {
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
	if !bytes.Contains(html, []byte("Performance</th><td>0 / 100")) || !bytes.Contains(html, []byte("SEO</th><td>n/a")) {
		t.Fatal("unavailable and zero scores must be distinct")
	}
}

func TestReportPreview(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 640, 400))
	for i := range img.Pix {
		img.Pix[i] = byte(i * i >> 8)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	small := thumbnail(buf.Bytes(), 240)
	b, err := base64.StdEncoding.DecodeString(small.Data)
	if err != nil || !small.JPEG || len(b) >= buf.Len() {
		t.Fatalf("thumbnail = %d bytes, original = %d bytes, err = %v", len(b), buf.Len(), err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width != 240 || cfg.Height != 150 {
		t.Fatal(cfg, err)
	}
	buf.Reset()
	if err = png.Encode(&buf, image.NewGray(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	tiny := thumbnail(buf.Bytes(), 240)
	if tiny.JPEG || tiny.Data != base64.StdEncoding.EncodeToString(buf.Bytes()) {
		t.Fatal("small PNG was re-encoded")
	}
}

func TestReportProfiles(t *testing.T) {
	r := report{Metrics: metrics{Viewport: "1440x900", Requests: 42}, Phone: pageSample{Metrics: metrics{Viewport: "390x844", Requests: 17}}}
	r.Trace.Network = []*request{{URL: "https://example.com/first?token=secret", Duration: 10}, {URL: "https://example.com/second", Bytes: 300}}
	if topRequests(r.Trace, false)[0].Bytes != 300 || topRequests(r.Trace, true)[0].Duration != 10 || r.Trace.Network[0].Duration != 10 {
		t.Fatal("ranking mutated HAR order")
	}
	body, err := render(r)
	if err != nil || !bytes.Contains(body, []byte("Requests</th><td>42</td><td>17")) || bytes.Contains(body, []byte("secret")) {
		t.Fatal("missing comparison or exposed query", err)
	}
}
