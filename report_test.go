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
