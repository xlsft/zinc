package audit

import (
	"encoding/json"
	"testing"
)

func TestCDPRedirectKeepsBothRequests(t *testing.T) {
	var tr Trace
	tr.event("Network.requestWillBeSent", json.RawMessage(`{"requestId":"1","timestamp":1,"wallTime":1700000000,"request":{"method":"GET","url":"http://example.com/"}}`))
	tr.event("Network.requestWillBeSent", json.RawMessage(`{"requestId":"1","timestamp":1.125,"wallTime":1700000000.125,"redirectResponse":{"status":301,"encodedDataLength":100},"request":{"method":"GET","url":"https://example.com/"}}`))
	tr.event("Network.responseReceived", json.RawMessage(`{"requestId":"1","timestamp":1.25,"response":{"status":200,"encodedDataLength":200,"headers":{"Set-Cookie":"private","Content-Type":"text/html"}}}`))
	tr.event("Network.loadingFinished", json.RawMessage(`{"requestId":"1","timestamp":1.5,"encodedDataLength":1200}`))
	if len(tr.Network) != 2 {
		t.Fatalf("got %d requests", len(tr.Network))
	}
	a, b := tr.Network[0], tr.Network[1]
	if a.Status != 301 || a.Bytes != 100 || a.Duration != 125 || b.Status != 200 || b.Duration != 375 || b.Bytes != 1200 {
		t.Fatalf("redirect %+v final %+v", a, b)
	}
	headers := b.PublicHeaders()
	if headers["Set-Cookie"] != "[redacted]" || headers["Content-Type"] != "text/html" {
		t.Fatal(headers)
	}
}

func TestBiDiTimingsAndFailures(t *testing.T) {
	var tr Trace
	tr.event("network.beforeRequestSent", json.RawMessage(`{"timestamp":1700000000000,"request":{"request":"doc","url":"https://example.com/"}}`))
	tr.event("network.beforeRequestSent", json.RawMessage(`{"timestamp":1700000000125,"request":{"request":"img","url":"https://example.com/logo.png"}}`))
	tr.event("network.fetchError", json.RawMessage(`{"timestamp":1700000000250,"request":{"request":"img"},"errorText":"aborted"}`))
	tr.event("network.responseCompleted", json.RawMessage(`{"timestamp":1700000000500,"request":{"request":"doc"},"response":{"status":200,"bytesReceived":1024,"headers":[{"name":"Authorization","value":{"type":"string","value":"private"}}]}}`))
	if len(tr.Network) != 2 {
		t.Fatalf("got %d requests", len(tr.Network))
	}
	doc, img := tr.Network[0], tr.Network[1]
	if doc.Started.UnixMilli() != 1700000000000 || doc.Duration != 500 || doc.Bytes != 1024 || doc.PublicHeaders()["Authorization"] != "[redacted]" || img.Error != "aborted" || img.Duration != 125 {
		t.Fatalf("document %+v image %+v", doc, img)
	}
}

func TestConsoleMessagesAcrossProtocols(t *testing.T) {
	var tr Trace
	tr.event("Runtime.consoleAPICalled", json.RawMessage(`{"type":"error","args":[{"value":"load"},{"value":404},{"description":"Error"}]}`))
	tr.event("Runtime.exceptionThrown", json.RawMessage(`{"exceptionDetails":{"text":"Uncaught","exception":{"description":"TypeError"}}}`))
	tr.event("log.entryAdded", json.RawMessage(`{"level":"warn","text":"Warning"}`))
	tr.event("log.entryAdded", json.RawMessage(`{`))
	want := []Message{{"error", "load 404 Error"}, {"error", "Uncaught TypeError"}, {"warn", "Warning"}}
	if len(tr.Console) != len(want) {
		t.Fatal(tr.Console)
	}
	for i, v := range want {
		if tr.Console[i] != v {
			t.Errorf("got %+v, want %+v", tr.Console[i], v)
		}
	}
}
