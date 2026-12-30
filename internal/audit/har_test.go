package audit

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestHAROmitsPrivateData(t *testing.T) {
	trace := Trace{Network: []*Request{{URL: "https://user:secret@example.com/x?token=secret#secret", headers: json.RawMessage(`{"Set-Cookie":"secret"}`)}}}
	b, err := json.Marshal(trace.HAR("test"))
	if err != nil || bytes.Contains(b, []byte("secret")) || !bytes.Contains(b, []byte("https://example.com/x")) {
		t.Fatal(string(b), err)
	}
}
