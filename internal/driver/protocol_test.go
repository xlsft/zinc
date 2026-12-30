package driver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Exchange real WebSocket frames so protocol tests also exercise message
// boundaries, response IDs and unsolicited events without installing browsers.
func protocol(t *testing.T, firefox bool, respond func(*websocket.Conn)) *Session {
	t.Helper()
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		respond(c)
	}))
	t.Cleanup(srv.Close)
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); <-done })
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	return &Session{conn: c, Firefox: firefox, tab: "tab"}
}

func TestEvaluateWithInterleavedEvents(t *testing.T) {
	for _, firefox := range []bool{false, true} {
		method := "Runtime.evaluate"
		if firefox {
			method = "script.evaluate"
		}
		t.Run(method, func(t *testing.T) {
			s := protocol(t, firefox, func(c *websocket.Conn) {
				var msg struct {
					ID                int
					Method, SessionID string
					Params            struct {
						Target                      struct{ Context string }
						ReturnByValue, AwaitPromise bool
					}
				}
				if err := c.ReadJSON(&msg); err != nil {
					t.Error(err)
					return
				}
				if msg.Method != method || !msg.Params.AwaitPromise {
					t.Errorf("unexpected call: %+v", msg)
				}
				var value any = Params{"count": 42}
				if firefox {
					if msg.Params.Target.Context != "tab" || msg.SessionID != "" {
						t.Errorf("BiDi target: %+v", msg)
					}
					value = `{"count":42}`
				} else if msg.SessionID != "session" || !msg.Params.ReturnByValue {
					t.Errorf("CDP target: %+v", msg)
				}
				for _, frame := range []Params{
					{"method": "test.event", "params": Params{"value": "seen"}},
					{"id": msg.ID + 1, "result": Params{}},
					{"id": msg.ID, "result": Params{"result": Params{"value": value}}},
				} {
					if err := c.WriteJSON(frame); err != nil {
						t.Error(err)
						return
					}
				}
			})
			if !firefox {
				s.session = "session"
			}
			var events []string
			s.OnEvent = func(name string, data json.RawMessage) { events = append(events, name+" "+string(data)) }
			var got struct{ Count int }
			if err := s.Eval("({count:42})", &got); err != nil || got.Count != 42 {
				t.Fatalf("evaluation: %+v %v", got, err)
			}
			if len(events) != 1 || events[0] != `test.event {"value":"seen"}` {
				t.Fatalf("events: %v", events)
			}
		})
	}
}

func TestNavigationDoesNotRetryDownloads(t *testing.T) {
	s := protocol(t, false, func(c *websocket.Conn) {
		var msg struct {
			ID     int
			Method string
		}
		if err := c.ReadJSON(&msg); err != nil {
			t.Error(err)
			return
		}
		if msg.Method != "Page.navigate" {
			t.Errorf("unexpected method %q", msg.Method)
		}
		if err := c.WriteJSON(Params{"id": msg.ID, "result": Params{"errorText": "net::ERR_ABORTED", "isDownload": true}}); err != nil {
			t.Error(err)
		}
		if err := c.ReadJSON(&msg); err == nil {
			t.Errorf("unexpected retry: %s", msg.Method)
		}
	})
	if err := s.Navigate("https://example.com/archive"); err == nil || !strings.Contains(err.Error(), "ERR_ABORTED") {
		t.Fatalf("download: %v", err)
	}
}

func TestFirefoxFailureCarriesCommandAndMessage(t *testing.T) {
	s := protocol(t, true, func(c *websocket.Conn) {
		var msg struct{ ID int }
		if err := c.ReadJSON(&msg); err != nil {
			t.Error(err)
			return
		}
		if err := c.WriteJSON(Params{"id": msg.ID, "error": "no such frame", "message": "tab closed"}); err != nil {
			t.Error(err)
		}
	})
	err := s.Viewport(640, 480, false, false)
	if err == nil || !strings.Contains(err.Error(), "browsingContext.setViewport") || !strings.Contains(err.Error(), "tab closed") {
		t.Fatalf("missing context: %v", err)
	}
}

func TestCancellationStillSendsBrowserClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := protocol(t, false, func(c *websocket.Conn) {
		var request struct{ Method string }
		if err := c.ReadJSON(&request); err != nil {
			t.Error(err)
			return
		}
		cancel()
		if err := c.ReadJSON(&request); err != nil || request.Method != "Browser.close" {
			t.Errorf("shutdown command %q, error %v", request.Method, err)
		}
	})
	s.dir = t.TempDir()
	s.stopInterrupt = interruptOnCancel(ctx, s.conn)
	if err := s.Call("Page.navigate", nil, nil); err == nil {
		t.Fatal("navigation was not interrupted")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}
