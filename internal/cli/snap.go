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

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/storage"
)

func viewportSize(v string) (int, int, error) {
	x, y, _ := strings.Cut(v, "x")
	w, e := strconv.Atoi(x)
	h, f := strconv.Atoi(y)
	if e != nil || f != nil || !audit.ValidSize(w, h) {
		return 0, 0, fmt.Errorf("invalid size %q, expected 1440x900", v)
	}
	return w, h, nil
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
	var s audit.Capture
	var clipboard bool
	f := flags("snap", &o)
	f.BoolVar(&s.Full, "full", false, "Capture the entire page")
	f.BoolVar(&s.Freeze, "no-animations", false, "Pause animations before capture")
	f.BoolVar(&clipboard, "clipboard", false, "Copy a single PNG to the clipboard")
	f.StringVar(&s.Selector, "selector", "", "Capture one matching element")
	f.StringVar(&s.Format, "format", "", "Choose png, jpeg or webp")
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
		*browsers = o.Browser
	}
	if *sizes == "" {
		*sizes = fmt.Sprintf("%dx%d", o.Width, o.Height)
	}
	if s.Format == "" && !matrix {
		s.Format = strings.ToLower(strings.TrimPrefix(filepath.Ext(o.output), "."))
	}
	if s.Format == "" {
		s.Format = "png"
	}
	if s.Format == "jpg" {
		s.Format = "jpeg"
	}
	if s.Format != "jpeg" && s.Format != "webp" && s.Format != "png" {
		return 1, errors.New("expected png, jpeg or webp")
	}
	if clipboard && (matrix || s.Format != "png") {
		return 1, errors.New("--clipboard requires one PNG")
	}
	if s.Selector != "" && s.Full {
		return 1, errors.New("choose --full or --selector")
	}
	if matrix {
		if o.output == "" {
			o.output = "screenshots"
		}
		if err := os.MkdirAll(o.output, 0755); err != nil {
			return 1, err
		}
	} else if o.output == "" && !clipboard {
		o.output = "screenshot." + s.Format
	}
	var paths []string
	for _, b := range strings.Split(*browsers, ",") {
		if strings.ContainsAny(b, `/\:`) || b == "" {
			return 1, errors.New("invalid browser name")
		}
		o.Browser = b
		for _, size := range strings.Split(*sizes, ",") {
			w, h, err := viewportSize(size)
			if err != nil {
				return 1, err
			}
			o.Width, o.Height = w, h
			path := o.output
			if matrix {
				path = filepath.Join(path, b+"-"+size+"."+s.Format)
			}
			err = o.withBrowser(func(ctx context.Context, p *audit.Page) error {
				if err := o.Load(ctx, p, target); err != nil {
					return err
				}
				data, err := s.Screenshot(p)
				if err != nil {
					return err
				}
				if path != "" {
					if err = storage.WriteAtomic(path, data); err != nil {
						return err
					}
					paths = append(paths, path)
				}
				if clipboard {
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
		return 0, outputJSON("", map[string]any{"files": paths, "clipboard": clipboard})
	}
	for _, path := range paths {
		fmt.Println(path)
	}
	return 0, nil
}
