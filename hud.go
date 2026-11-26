package main

import (
	"image"
	"image/color"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// HUD layout constants in logical pixels
const (
	hudWidth    = 120
	hudHeight   = 48
	hudScale    = 2
	hudMarginY  = 24
	hudRadius   = 12
	hudTitleMul = 2
)

// HUD colors, Catppuccin Macchiato
var (
	hudBg    = color.NRGBA{R: 36, G: 39, B: 58, A: 224}
	hudTitle = color.NRGBA{R: 138, G: 173, B: 244, A: 255}
)

// hudTitleText is the title of the capsule
const hudTitleText = "ptr"

// drawHUD renders the status capsule into an NRGBA image hudScale times the
// logical size at the given logical position
func drawHUD(img *image.NRGBA, ox int, oy int) {
	drawCapsule(img, ox, oy)
	face := basicfont.Face7x13
	glyphs := image.NewNRGBA(image.Rect(0, 0, len(hudTitleText)*face.Width, face.Height))
	d := &font.Drawer{
		Dst:  glyphs,
		Src:  image.NewUniform(hudTitle),
		Face: face,
		Dot:  fixed.P(0, face.Ascent),
	}
	d.DrawString(hudTitleText)
	minY, maxY := inkBoundsY(glyphs)
	scale := hudScale * hudTitleMul
	x := ox*hudScale + (hudWidth*hudScale-glyphs.Bounds().Dx()*scale)/2
	y := oy*hudScale + (hudHeight*hudScale-(maxY-minY)*scale)/2 - minY*scale
	blitScaled(img, glyphs, x, y, scale)
}

// inkBoundsY returns the top and the bottom rows containing ink
func inkBoundsY(img *image.NRGBA) (int, int) {
	minY := -1
	maxY := -1
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.NRGBAAt(x, y).A > 0 {
				if minY < 0 {
					minY = y
				}
				maxY = y
				break
			}
		}
	}
	if minY < 0 {
		return 0, 0
	}
	return minY, maxY + 1
}

// drawCapsule fills the rounded translucent background
func drawCapsule(img *image.NRGBA, ox int, oy int) {
	x0 := ox * hudScale
	y0 := oy * hudScale
	w := hudWidth * hudScale
	h := hudHeight * hudScale
	r := hudRadius * hudScale
	for y := y0; y < y0+h; y++ {
		for x := x0; x < x0+w; x++ {
			if insideRoundedRect(x-x0, y-y0, w, h, r) {
				img.SetNRGBA(x, y, hudBg)
			}
		}
	}
}

// insideRoundedRect reports whether a pixel lies within a rounded rectangle
func insideRoundedRect(x int, y int, w int, h int, r int) bool {
	cx := x
	if cx >= w/2 {
		cx = w - 1 - cx
	}
	cy := y
	if cy >= h/2 {
		cy = h - 1 - cy
	}
	if cx >= r || cy >= r {
		return true
	}
	ox := r - cx
	oy := r - cy
	return ox*ox+oy*oy <= r*r
}

// blitScaled alpha-blends a glyph image into dst at an integer scale
func blitScaled(dst *image.NRGBA, src *image.NRGBA, x int, y int, scale int) {
	for sy := 0; sy < src.Bounds().Dy(); sy++ {
		for sx := 0; sx < src.Bounds().Dx(); sx++ {
			fg := src.NRGBAAt(sx, sy)
			if fg.A == 0 {
				continue
			}
			for oy := range scale {
				for ox := range scale {
					px := x + sx*scale + ox
					py := y + sy*scale + oy
					dst.SetNRGBA(px, py, over(dst.NRGBAAt(px, py), fg))
				}
			}
		}
	}
}

// over composites a foreground pixel over a background pixel
func over(bg color.NRGBA, fg color.NRGBA) color.NRGBA {
	a := uint32(fg.A)
	ia := 255 - a
	return color.NRGBA{
		R: uint8((uint32(fg.R)*a + uint32(bg.R)*ia) / 255),
		G: uint8((uint32(fg.G)*a + uint32(bg.G)*ia) / 255),
		B: uint8((uint32(fg.B)*a + uint32(bg.B)*ia) / 255),
		A: uint8(a + uint32(bg.A)*ia/255),
	}
}
