// Package driver controls a single disposable browser tab over CDP or WebDriver BiDi.
package driver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type Params = map[string]any
type Session struct {
	Firefox           bool
	Port              string
	OnEvent           func(string, json.RawMessage)
	conn              *websocket.Conn
	stopInterrupt     func()
	cmd               *exec.Cmd
	done              chan struct{}
	dir, session, tab string
	id                int
}

var firefoxPort = regexp.MustCompile(`WebDriver BiDi listening on ws://(?:localhost|127\.0\.0\.1):(\d+)`)

func Start(ctx context.Context, binary string, firefox, visible bool) (*Session, error) {
	dir, err := os.MkdirTemp("", "zinc-audit-")
	if err != nil {
		return nil, err
	}
	s := &Session{dir: dir, Firefox: firefox}
	ok := false
	defer func() {
		if !ok {
			s.Close()
		}
	}()
	args := sessionArgs(dir, firefox, visible)
	s.cmd = exec.Command(binary, append(args, "about:blank")...)
	if firefox {
		s.cmd.Env = append(os.Environ(), "MOZ_DISABLE_UPDATE_PROCESSING=1")
	}
	log, err := os.Create(filepath.Join(dir, "startup.log"))
	if err != nil {
		return nil, err
	}
	s.cmd.Stderr = log
	s.cmd.Stdout = log
	err = s.cmd.Start()
	log.Close()
	if err != nil {
		return nil, err
	}
	s.done = make(chan struct{})
	go func() { _ = s.cmd.Wait(); close(s.done) }()
	addr, err := s.endpoint(ctx)
	if err != nil {
		return nil, err
	}
	conn, _, err := (&websocket.Dialer{HandshakeTimeout: 5 * time.Second}).DialContext(ctx, addr, nil)
	if err != nil {
		return nil, err
	}
	s.conn = conn
	conn.SetReadLimit(128 << 20)
	s.stopInterrupt = interruptOnCancel(ctx, conn)
	if err = s.attach(); err != nil {
		return nil, err
	}
	ok = true
	return s, nil
}

func (s *Session) endpoint(ctx context.Context) (string, error) {
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-s.done:
			return "", errors.New("browser exited before its debugging endpoint was ready")
		case <-timer.C:
			return "", errors.New("timed out starting browser")
		case <-tick.C:
			if s.Firefox {
				raw, _ := os.ReadFile(filepath.Join(s.dir, "startup.log"))
				if m := firefoxPort.FindSubmatch(raw); m != nil {
					s.Port = string(m[1])
					return "ws://127.0.0.1:" + s.Port + "/session", nil
				}
			} else {
				raw, _ := os.ReadFile(filepath.Join(s.dir, "DevToolsActivePort"))
				if port, path, ok := strings.Cut(strings.TrimSpace(string(raw)), "\n"); ok && strings.HasPrefix(path, "/devtools/browser/") {
					s.Port = strings.TrimSpace(port)
					return "ws://127.0.0.1:" + s.Port + path, nil
				}
			}
		}
	}
}

// Interrupt blocked I/O without discarding the socket needed to request
// graceful shutdown. Wait for an in-flight callback before resetting deadlines.
func interruptOnCancel(ctx context.Context, conn *websocket.Conn) func() {
	done := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		_ = conn.UnderlyingConn().SetDeadline(time.Now())
		close(done)
	})
	return func() {
		if !stop() {
			<-done
		}
	}
}

func (s *Session) Close() error {
	if s.conn != nil {
		s.stopInterrupt()
		_ = s.conn.SetWriteDeadline(time.Now().Add(time.Second))
		method := "Browser.close"
		if s.Firefox {
			method = "browser.close"
		}
		_ = s.conn.WriteJSON(Params{"id": s.id + 1, "method": method, "params": Params{}})
		s.conn.Close()
	}
	if s.done != nil {
		select {
		case <-s.done:
		case <-time.After(2 * time.Second):
			_ = s.cmd.Process.Kill()
			<-s.done
		}
	}
	// A browser child may still be releasing files as the parent exits.
	for delay := 10 * time.Millisecond; ; delay *= 2 {
		err := os.RemoveAll(s.dir)
		if err == nil {
			return nil
		}
		if delay > 250*time.Millisecond {
			return fmt.Errorf("remove browser profile: %w", err)
		}
		time.Sleep(delay)
	}
}

// Calls are serialized. Deliver notifications while waiting for each response.
func (s *Session) Call(method string, params Params, out any) error {
	s.id++
	if params == nil {
		params = Params{}
	}
	msg := Params{"id": s.id, "method": method, "params": params}
	if s.session != "" {
		msg["sessionId"] = s.session
	}
	if err := s.conn.WriteJSON(msg); err != nil {
		return err
	}
	for {
		var r struct {
			ID                    int
			Method, Message       string
			Params, Result, Error json.RawMessage
		}
		if err := s.conn.ReadJSON(&r); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		if r.ID != s.id {
			if s.OnEvent != nil && r.Method != "" {
				s.OnEvent(r.Method, r.Params)
			}
			continue
		}
		if r.Error != nil {
			return fmt.Errorf("%s: %s %s", method, r.Error, r.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(r.Result, out)
	}
}

func (s *Session) attach() error {
	if s.Firefox {
		if err := s.Call("session.new", Params{"capabilities": Params{}}, nil); err != nil {
			return err
		}
		var tree struct{ Contexts []struct{ Context string } }
		if err := s.Call("browsingContext.getTree", nil, &tree); err != nil {
			return err
		}
		if len(tree.Contexts) == 0 {
			return errors.New("no Firefox tab found")
		}
		s.tab = tree.Contexts[0].Context
		return s.Call("session.subscribe", Params{"events": []string{"log.entryAdded", "network.beforeRequestSent", "network.responseCompleted", "network.fetchError"}}, nil)
	}
	var t struct{ TargetID string }
	if err := s.Call("Target.createTarget", Params{"url": "about:blank"}, &t); err != nil {
		return err
	}
	var a struct{ SessionID string }
	if err := s.Call("Target.attachToTarget", Params{"targetId": t.TargetID, "flatten": true}, &a); err != nil {
		return err
	}
	s.session = a.SessionID
	for _, method := range []string{"Page.enable", "Runtime.enable", "Network.enable"} {
		if err := s.Call(method, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func sessionArgs(dir string, firefox, visible bool) []string {
	args := []string{"--remote-debugging-port=0", "--user-data-dir=" + dir, "--no-first-run", "--no-default-browser-check", "--disable-background-networking", "--disable-extensions"}
	// A disposable audit profile must never prompt for the user’s login keychain.
	if !firefox && runtime.GOOS == "darwin" {
		args = append(args, "--use-mock-keychain")
	}
	if firefox {
		args = []string{"--remote-debugging-port", "0", "--profile", dir, "--no-remote"}
	}
	if !visible {
		args = append(args, "--headless")
	}
	return args
}
