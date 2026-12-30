package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/xlsft/zinc/internal/driver"
	"github.com/xlsft/zinc/internal/storage"
)

func viewportSize(v string) (int, int, error) {
	x, y, _ := strings.Cut(v, "x")
	w, e := strconv.Atoi(x)
	h, f := strconv.Atoi(y)
	if e != nil || f != nil || !validSize(w, h) {
		return 0, 0, fmt.Errorf("invalid size %q, expected 1440x900", v)
	}
	return w, h, nil
}

type shot struct {
	full, freeze, clipboard bool
	selector, format        string
}

func (s shot) capture(p *page) ([]byte, error) {
	if s.freeze {
		if err := p.Eval(`(async()=>{for(const a of document.getAnimations()) a.pause();await document.fonts.ready;return true})()`, nil); err != nil {
			return nil, err
		}
	}
	var clip *driver.Rect
	if s.selector != "" || s.full {
		var rect driver.Rect
		err := p.Eval(`(()=>{const q=`+jsString(s.selector)+`;if(!q)return {x:0,y:0,width:document.documentElement.scrollWidth,height:document.documentElement.scrollHeight};const el=document.querySelector(q); if(!el)return {};const r=el.getBoundingClientRect();return {x:r.x+scrollX,y:r.y+scrollY,width:r.width,height:r.height}})()`, &rect)
		if err != nil {
			return nil, err
		}
		if !validSize(int(rect.Width), int(rect.Height)) {
			return nil, errors.New("empty or oversized capture area, check the selector or page dimensions")
		}
		if s.selector != "" || !p.Firefox {
			clip = &rect
		}
	}
	return p.Screenshot(s.format, s.full, clip)
}

func copyPNG(data []byte) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		dir, err := os.MkdirTemp("", "zinc-copy-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "image.png")
		if err := os.WriteFile(path, data, 0600); err != nil {
			return err
		}
		cmd = exec.Command("osascript", "-e", "on run argv", "-e", "set the clipboard to (read (POSIX file (item 1 of argv)) as «class PNGf»)", "-e", "end run", path)
	case "windows":
		cmd = exec.Command("powershell.exe", "-NoProfile", "-STA", "-Command", `Add-Type -AssemblyName System.Windows.Forms; $s = [IO.MemoryStream]::new(); [Console]::OpenStandardInput().CopyTo($s); $s.Position=0; [Windows.Forms.Clipboard]::SetImage([Drawing.Image]::FromStream($s))`)
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			cmd = exec.Command("wl-copy", "--type", "image/png")
		} else {
			cmd = exec.Command("xclip", "-selection", "clipboard", "-t", "image/png", "-i")
		}
	}
	cmd.Stdin = bytes.NewReader(data)
	return cmd.Run()
}

func snapCLI(target string, args []string) (int, error) {
	var o options
	var s shot
	f := flags("snap", &o)
	f.BoolVar(&s.full, "full", false, "Capture the entire page")
	f.BoolVar(&s.freeze, "no-animations", false, "Pause animations before capture")
	f.BoolVar(&s.clipboard, "clipboard", false, "Copy a single PNG to the clipboard")
	f.StringVar(&s.selector, "selector", "", "Capture one matching element")
	f.StringVar(&s.format, "format", "", "Choose png, jpeg or webp")
	browsers := f.String("browsers", "", "Comma-separated browser targets")
	sizes := f.String("sizes", "", "Viewport sizes, e.g. 390x844,1440x900")
	if target == "" {
		return showFlags(f)
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	matrix := *browsers != "" || *sizes != ""
	if *browsers == "" {
		*browsers = o.browser
	}
	if *sizes == "" {
		*sizes = fmt.Sprintf("%dx%d", o.width, o.height)
	}
	if s.format == "" && !matrix {
		s.format = strings.ToLower(strings.TrimPrefix(filepath.Ext(o.output), "."))
	}
	if s.format == "" {
		s.format = "png"
	}
	if s.format == "jpg" {
		s.format = "jpeg"
	}
	if s.format != "jpeg" && s.format != "webp" && s.format != "png" {
		return 1, errors.New("expected png, jpeg or webp")
	}
	if s.clipboard && (matrix || s.format != "png") {
		return 1, errors.New("--clipboard requires one PNG")
	}
	if s.selector != "" && s.full {
		return 1, errors.New("choose --full or --selector")
	}
	if matrix {
		if o.output == "" {
			o.output = "screenshots"
		}
		if err := os.MkdirAll(o.output, 0755); err != nil {
			return 1, err
		}
	} else if o.output == "" && !s.clipboard {
		o.output = "screenshot." + s.format
	}
	var paths []string
	for _, b := range strings.Split(*browsers, ",") {
		if strings.ContainsAny(b, `/\:`) || b == "" {
			return 1, errors.New("invalid browser name")
		}
		o.browser = b
		for _, size := range strings.Split(*sizes, ",") {
			w, h, err := viewportSize(size)
			if err != nil {
				return 1, err
			}
			o.width, o.height = w, h
			path := o.output
			if matrix {
				path = filepath.Join(path, b+"-"+size+"."+s.format)
			}
			err = o.withBrowser(func(ctx context.Context, p *page) error {
				if err := o.load(ctx, p, target); err != nil {
					return err
				}
				data, err := s.capture(p)
				if err != nil {
					return err
				}
				if path != "" {
					if err = storage.WriteAtomic(path, data); err != nil {
						return err
					}
					paths = append(paths, path)
				}
				if s.clipboard {
					return copyPNG(data)
				}
				return nil
			})
			if err != nil {
				return 1, err
			}
		}
	}
	if o.json {
		return 0, outputJSON("", map[string]any{"files": paths, "clipboard": s.clipboard})
	}
	for _, path := range paths {
		fmt.Println(path)
	}
	return 0, nil
}
