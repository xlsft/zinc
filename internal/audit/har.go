package audit

import (
	"encoding/json"
	"net/url"
	"strings"
)

type obj = map[string]any

func CleanURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
func (t Trace) HAR(version string) obj {
	entries := []obj{}
	for _, r := range t.Network {
		entries = append(entries, obj{
			"startedDateTime": r.Started, "time": r.Duration,
			"request":  obj{"method": r.Method, "url": CleanURL(r.URL), "httpVersion": "", "cookies": []any{}, "headers": []any{}, "queryString": []any{}, "headersSize": -1, "bodySize": -1},
			"response": obj{"status": r.Status, "statusText": "", "httpVersion": "", "cookies": []any{}, "headers": []any{}, "content": obj{"size": -1, "mimeType": r.Mime}, "redirectURL": "", "headersSize": -1, "bodySize": -1, "_transferSize": r.Bytes, "_error": r.Error},
			"cache":    obj{}, "timings": obj{"send": 0, "wait": r.Duration, "receive": 0},
		})
	}
	return obj{"log": obj{"version": "1.2", "creator": obj{"name": "zinc", "version": version}, "entries": entries}}
}

func (r Request) PublicHeaders() map[string]string {
	h := map[string]string{}
	if len(r.headers) > 0 && r.headers[0] == '[' {
		var pairs []struct {
			Name  string
			Value struct{ Value string }
		}
		_ = json.Unmarshal(r.headers, &pairs)
		for _, p := range pairs {
			h[p.Name] = p.Value.Value
		}
	} else {
		_ = json.Unmarshal(r.headers, &h)
	}
	for k := range h {
		lower := strings.ToLower(k)
		for _, part := range []string{"cookie", "authorization", "token", "key", "secret"} {
			if strings.Contains(lower, part) {
				h[k] = "[redacted]"
			}
		}
	}
	return h
}
