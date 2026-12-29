package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type request struct {
	URL      string    `json:"url"`
	Method   string    `json:"method"`
	Status   int       `json:"status"`
	Mime     string    `json:"mimeType"`
	Started  time.Time `json:"started"`
	Duration float64   `json:"durationMs"`
	Bytes    int64     `json:"bytes"`
	Error    string    `json:"error,omitempty"`
	start    float64
	headers  json.RawMessage
}
type message struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}
type telemetry struct {
	Network []*request `json:"network"`
	Console []message  `json:"console"`
	current map[string]*request
}

func (t *telemetry) event(name string, raw json.RawMessage) {
	switch name {
	case "Runtime.consoleAPICalled", "Runtime.exceptionThrown", "log.entryAdded":
		var e struct {
			Type, Level, Text string
			Args              []struct {
				Value       any
				Description string
			}
			ExceptionDetails struct {
				Text      string
				Exception struct{ Description string }
			}
		}
		if json.Unmarshal(raw, &e) != nil {
			return
		}
		if name == "Runtime.exceptionThrown" {
			e.Level = "error"
			e.Text = e.ExceptionDetails.Text + " " + e.ExceptionDetails.Exception.Description
		}
		if name == "Runtime.consoleAPICalled" {
			e.Level = e.Type
			var args []string
			for _, a := range e.Args {
				v := a.Description
				if a.Value != nil {
					v = fmt.Sprint(a.Value)
				}
				args = append(args, v)
			}
			e.Text = strings.Join(args, " ")
		}
		t.Console = append(t.Console, message{e.Level, e.Text})
	case "Network.requestWillBeSent", "Network.responseReceived", "Network.loadingFinished", "Network.loadingFailed", "network.beforeRequestSent", "network.responseCompleted", "network.fetchError":
		t.track(name, raw)
	}
}

type response struct {
	Status            int
	MimeType          string
	BytesReceived     int64
	EncodedDataLength float64
	Headers           json.RawMessage
}

func (r *request) response(res response) {
	r.Status, r.Mime, r.headers = res.Status, res.MimeType, res.Headers
	r.Bytes = max(res.BytesReceived, int64(res.EncodedDataLength))
}
func (t *telemetry) track(name string, raw json.RawMessage) {
	var e struct {
		RequestID, ErrorText                   string
		Timestamp, WallTime, EncodedDataLength float64
		Request                                struct{ Request, Method, URL string }
		Response                               response
		RedirectResponse                       *response
	}
	if json.Unmarshal(raw, &e) != nil {
		return
	}
	if strings.HasPrefix(name, "network.") {
		e.RequestID = e.Request.Request
		e.Timestamp /= 1000
		e.WallTime = e.Timestamp
	}
	if t.current == nil {
		t.current = make(map[string]*request)
	}
	r := t.current[e.RequestID]
	if r != nil {
		r.Duration = max(0, (e.Timestamp-r.start)*1000)
	}
	switch name {
	case "Network.requestWillBeSent", "network.beforeRequestSent":
		if r != nil && e.RedirectResponse != nil {
			r.response(*e.RedirectResponse)
		}
		delete(t.current, e.RequestID)
		if !strings.HasPrefix(e.Request.URL, "http://") && !strings.HasPrefix(e.Request.URL, "https://") {
			return
		}
		r = &request{URL: e.Request.URL, Method: e.Request.Method, start: e.Timestamp, Started: time.UnixMilli(int64(e.WallTime * 1000)).UTC()}
		t.current[e.RequestID] = r
		t.Network = append(t.Network, r)
	case "Network.responseReceived", "network.responseCompleted":
		if r != nil {
			r.response(e.Response)
		}
	case "Network.loadingFinished":
		if r != nil {
			r.Bytes = int64(e.EncodedDataLength)
		}
	default:
		if r != nil {
			r.Error = e.ErrorText
		}
	}
}
