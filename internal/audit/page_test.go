package audit

import "testing"

func TestPageURL(t *testing.T) {
	for raw, want := range map[string]string{
		"localhost:3000":    "http://localhost:3000",
		"localhost?debug=1": "http://localhost?debug=1",
		"127.0.0.1#top":     "http://127.0.0.1#top",
		"[::1]:3000":        "http://[::1]:3000",
		"localhost:3000/?next=https://example.com": "http://localhost:3000/?next=https://example.com",
		"https://localhost:3000":                   "https://localhost:3000",
		"example.com":                              "https://example.com",
		"example.com/?url=http://localhost":        "https://example.com/?url=http://localhost",
		"localhost.example.com":                    "https://localhost.example.com",
		"file:///tmp/private":                      "", "http://u:p@example.com": "", "https://": "",
	} {
		got, err := PageURL(raw)
		if got != want || (err != nil) != (want == "") {
			t.Errorf("%s -> %q, %v; want %q", raw, got, err, want)
		}
	}
}
