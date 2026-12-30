package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestDiffImage(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 2, 2))
	b := image.NewRGBA(a.Bounds())
	b.Set(0, 1, color.White)
	_, n, err := diffImage(a, b)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if _, _, err = diffImage(a, image.NewRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Error("accepted distinct sizes")
	}
}

func TestDiffOutputsNeverReplaceInputs(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")
	var src bytes.Buffer
	if err := png.Encode(&src, image.NewRGBA(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{a, b} {
		if err := os.WriteFile(path, src.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	diff := filepath.Join(dir, "diff.png")
	alias := dir + string(os.PathSeparator) + "." + string(os.PathSeparator)
	for _, args := range [][]string{
		{"--diff", alias + "a.png"},
		{"--diff", diff, "-o", b},
		{"--diff", diff, "-o", alias + "diff.png"},
	} {
		if _, err := compareCLI(a, append([]string{b}, args...)); err == nil {
			t.Fatalf("accepted %v", args)
		}
		for _, path := range []string{a, b} {
			if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, src.Bytes()) {
				t.Fatalf("modified input %s", path)
			}
		}
		if _, err := os.Stat(diff); !os.IsNotExist(err) {
			t.Fatal("wrote partial output")
		}
	}
	if _, err := compareCLI(a, []string{b, "--diff", diff, "-o", filepath.Join(dir, "stats.json")}); err != nil {
		t.Fatal(err)
	}
	if _, err := readImage(diff); err != nil {
		t.Fatal(err)
	}
}
