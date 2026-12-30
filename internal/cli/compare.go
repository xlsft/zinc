package cli

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/xlsft/zinc/internal/audit"
	"github.com/xlsft/zinc/internal/report"
	"github.com/xlsft/zinc/internal/storage"
)

func readImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if !audit.ValidSize(c.Width, c.Height) {
		return nil, errors.New("image too large")
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	return img, err
}

func diffImage(a, b image.Image) (*image.RGBA, int, error) {
	if a.Bounds() != b.Bounds() {
		return nil, 0, errors.New("images must have identical dimensions")
	}
	img := image.NewRGBA(a.Bounds())
	count := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			c := a.At(x, y)
			if color.RGBAModel.Convert(c) != color.RGBAModel.Convert(b.At(x, y)) {
				img.SetRGBA(x, y, color.RGBA{255, 25, 75, 255})
				count++
			} else {
				img.Set(x, y, color.GrayModel.Convert(c))
			}
		}
	}
	return img, count, nil
}

// Compare file identity for existing inputs and resolve parent directories
// for output paths that may not exist yet.
func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if x, err := os.Stat(a); err == nil {
		if y, err := os.Stat(b); err == nil {
			return os.SameFile(x, y)
		}
	}
	resolve := func(path string) string {
		dir, base := filepath.Split(path)
		if dir == "" {
			dir = "."
		}
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		abs, err := filepath.Abs(filepath.Join(dir, base))
		if err != nil {
			return filepath.Clean(path)
		}
		return abs
	}
	a, b = resolve(a), resolve(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func compareCLI(first string, args []string) (int, error) {
	var o options
	f := flags("compare", &o)
	browsers := f.String("browsers", "", "Two comma-separated targets for one URL")
	diff := f.String("diff", "", "Save differences between two images as PNG")
	if first == "" {
		return showFlags(f)
	}
	second := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		second = args[0]
		args = args[1:]
	}
	if err := o.parse(f, args); err != nil {
		return 1, err
	}
	if *diff != "" {
		if samePath(*diff, first) || samePath(*diff, second) {
			return 1, errors.New("use a separate output image")
		}
		if samePath(o.output, first) || samePath(o.output, second) || samePath(o.output, *diff) {
			return 1, errors.New("use a separate JSON output file")
		}
		a, err := readImage(first)
		if err != nil {
			return 1, err
		}
		b, err := readImage(second)
		if err != nil {
			return 1, err
		}
		img, n, err := diffImage(a, b)
		if err != nil {
			return 1, err
		}
		var buf bytes.Buffer
		if err = png.Encode(&buf, img); err != nil {
			return 1, err
		}
		if err = storage.WriteAtomic(*diff, buf.Bytes()); err != nil {
			return 1, err
		}
		pct := float64(n) * 100 / float64(img.Bounds().Dx()*img.Bounds().Dy())
		if o.json || o.output != "" {
			return 0, outputJSON(o.output, obj{"changedPixels": n, "changedPercent": pct, "diff": *diff})
		}
		fmt.Printf("%d changed pixels (%.3f%%) · %s\n", n, pct, *diff)
		return 0, nil
	}
	other := o
	if *browsers != "" {
		pair := strings.Split(*browsers, ",")
		if len(pair) != 2 || second != "" {
			return 1, errors.New("pass one URL and two --browsers")
		}
		second = first
		o.Browser, other.Browser = pair[0], pair[1]
	}
	if second == "" {
		return 1, errors.New("expected a second URL or --browsers")
	}
	u, err := audit.PageURL(first)
	if err != nil {
		return 1, err
	}
	v, err := audit.PageURL(second)
	if err != nil {
		return 1, err
	}
	a, err := o.check(u)
	if err != nil {
		return 1, err
	}
	b, err := other.check(v)
	if err != nil {
		return 1, err
	}
	deltas := map[string]float64{}
	printTable := !o.json && o.output == ""
	if printTable {
		fmt.Printf("A  %s · %s\nB  %s · %s\n%-18s %12s %12s %12s\n", safeText(a.URL), safeText(a.Browser), safeText(b.URL), safeText(b.Browser), "Metric", "A", "B", "B - A")
	}
	row := func(name string, x, y *float64) {
		if x == nil || y == nil {
			if printTable {
				fmt.Printf("%-18s %12s %12s %12s\n", name, report.Value(x, ""), report.Value(y, ""), "n/a")
			}
			return
		}
		deltas[name] = *y - *x
		if printTable {
			fmt.Printf("%-18s %12.3f %12.3f %+12.3f\n", name, *x, *y, *y-*x)
		}
	}
	row("TTFB (ms)", &a.TTFB, &b.TTFB)
	row("FCP (ms)", a.FCP, b.FCP)
	row("LCP (ms)", a.LCP, b.LCP)
	row("CLS", a.CLS, b.CLS)
	row("Load (ms)", &a.Load, &b.Load)
	number := func(n int64) *float64 { v := float64(n); return &v }
	row("JavaScript (B)", number(a.JS), number(b.JS))
	row("Transfer (B)", number(a.Bytes), number(b.Bytes))
	row("Requests", number(int64(a.Requests)), number(int64(b.Requests)))
	if !printTable {
		return 0, outputJSON(o.output, obj{"a": a, "b": b, "delta": deltas})
	}
	return 0, nil
}
