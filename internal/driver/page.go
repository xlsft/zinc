package driver

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (s *Session) Viewport(w, h int, mobile, dark bool) error {
	if s.Firefox {
		if mobile || dark {
			return errors.New("mobile emulation and dark mode require Chromium, use --width and --height for Firefox")
		}
		return s.Call("browsingContext.setViewport", Params{"context": s.tab, "viewport": Params{"width": w, "height": h}}, nil)
	}
	if err := s.Call("Emulation.setDeviceMetricsOverride", Params{"width": w, "height": h, "deviceScaleFactor": 1, "mobile": mobile}, nil); err != nil {
		return err
	}
	if dark {
		return s.Call("Emulation.setEmulatedMedia", Params{"features": []Params{{"name": "prefers-color-scheme", "value": "dark"}}}, nil)
	}
	return nil
}

func (s *Session) Preload(script string) error {
	if s.Firefox {
		return s.Call("script.addPreloadScript", Params{"functionDeclaration": "()=>{" + script + "\n}"}, nil)
	}
	return s.Call("Page.addScriptToEvaluateOnNewDocument", Params{"source": script}, nil)
}

func (s *Session) Navigate(url string) error {
	if s.Firefox {
		return s.Call("browsingContext.navigate", Params{"context": s.tab, "url": url, "wait": "complete"}, nil)
	}
	var nav struct {
		ErrorText  string
		IsDownload bool
	}
	// A newly created tab on Windows may still be committing about:blank.
	// Only retry an aborted navigation when the browser never left the blank tab.
	for attempt := 0; attempt < 2; attempt++ {
		nav.ErrorText = ""
		if err := s.Call("Page.navigate", Params{"url": url}, &nav); err != nil {
			return err
		}
		if nav.ErrorText != "net::ERR_ABORTED" || nav.IsDownload || attempt > 0 {
			break
		}
		var blank bool
		if err := s.Eval("location.href === 'about:blank'", &blank); err != nil || !blank {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if nav.ErrorText != "" {
		return errors.New(nav.ErrorText)
	}
	if nav.IsDownload {
		return errors.New("URL returned a download")
	}
	for {
		var ready bool
		err := s.Eval("location.href !== 'about:blank' && document.readyState === 'complete'", &ready)
		if err == nil && ready {
			return nil
		}
		if err != nil && !transient(err) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (s *Session) Eval(expr string, out any) error {
	var result struct {
		Type             string
		ExceptionDetails json.RawMessage
		Result           struct{ Value json.RawMessage }
	}
	method := "Runtime.evaluate"
	p := Params{"expression": expr, "awaitPromise": true, "returnByValue": true}
	if s.Firefox {
		method = "script.evaluate"
		p = Params{"target": Params{"context": s.tab}, "expression": "(async()=>JSON.stringify(await (" + expr + "\n)))()", "awaitPromise": true}
	}
	if err := s.Call(method, p, &result); err != nil {
		return err
	}
	if result.Type == "exception" || len(result.ExceptionDetails) > 0 {
		return fmt.Errorf("page evaluation failed: %.600s", result.ExceptionDetails)
	}
	if out == nil {
		return nil
	}
	raw := result.Result.Value
	if s.Firefox {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
		raw = []byte(text)
	}
	return json.Unmarshal(raw, out)
}

type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func (s *Session) Screenshot(format string, full bool, clip *Rect) ([]byte, error) {
	var result struct{ Data string }
	p := Params{"format": format}
	method := "Page.captureScreenshot"
	if s.Firefox {
		method = "browsingContext.captureScreenshot"
		p = Params{"context": s.tab, "format": Params{"type": "image/" + format}}
		if full || clip != nil {
			p["origin"] = "document"
		}
		if clip != nil {
			p["clip"] = Params{"type": "box", "x": clip.X, "y": clip.Y, "width": clip.Width, "height": clip.Height}
		}
	} else {
		p["captureBeyondViewport"] = full || clip != nil
		if clip != nil {
			p["clip"] = Params{"x": clip.X, "y": clip.Y, "width": clip.Width, "height": clip.Height, "scale": 1}
		}
	}
	if err := s.Call(method, p, &result); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(result.Data)
}

func transient(err error) bool {
	return strings.Contains(err.Error(), "context was destroyed") || strings.Contains(err.Error(), "Cannot find context")
}
