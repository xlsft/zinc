package main

import (
	"image"
	"image/color"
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
