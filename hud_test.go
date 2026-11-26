package main

import (
	"image"
	"testing"
)

func TestHudCenter(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, hudWidth*hudScale, hudHeight*hudScale))
	drawHUD(img, 0, 0)
	minY := -1
	maxY := -1
	minX := -1
	maxX := -1
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.NRGBAAt(x, y) == hudTitle {
				if minY < 0 {
					minY = y
				}
				maxY = y
				if minX < 0 || x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
			}
		}
	}
	center := float64(minY+maxY) / 2
	want := float64(hudHeight*hudScale) / 2
	t.Logf("ink y=[%d,%d] x=[%d,%d] centerY=%.1f capsuleCenter=%.1f", minY, maxY, minX, maxX, center, want)
	if center < want-1 || center > want+1 {
		t.Fatalf("ink not vertically centered")
	}
}
