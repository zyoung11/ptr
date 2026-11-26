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
	hudWidth    = 360
	hudHeight   = 64
	hudScale    = 2
	hudMarginY  = 24
	hudRadius   = 12
	hudPad      = 10
	hudLineGap  = 4
	hudTitleMul = 2
)

// HUD colors, Catppuccin Macchiato
var (
	hudBg    = color.NRGBA{R: 36, G: 39, B: 58, A: 224}
	hudTitle = color.NRGBA{R: 138, G: 173, B: 244, A: 255}
	hudHint  = color.NRGBA{R: 202, G: 211, B: 245, A: 255}
)

// hudTitleText is the large first line of the capsule
const hudTitleText = "ptr"

// hudHintText is the small second line listing the key bindings
const hudHintText = "wasd slow  hjkl fast  space click  esc quit"

// drawHUD renders the status capsule into an NRGBA image hudScale times the
// logical size at the given logical position
func drawHUD(img *image.NRGBA, ox int, oy int) {
	drawCapsule(img, ox, oy)
	face := basicfont.Face7x13
	titleW := len(hudTitleText) * face.Width * hudTitleMul
	titleH := face.Height * hudTitleMul
	hintW := len(hudHintText) * face.Width
	contentH := titleH + hudLineGap + face.Height
	top := (hudHeight - contentH) / 2
	drawLine(img, hudTitleText, hudTitle, ox+(hudWidth-titleW)/2, oy+top, hudTitleMul)
	drawLine(img, hudHintText, hudHint, ox+(hudWidth-hintW)/2, oy+top+titleH+hudLineGap, 1)
}

// drawLine renders one text line at a logical position with an integer scale
func drawLine(img *image.NRGBA, text string, ink color.NRGBA, x int, y int, scale int) {
	face := basicfont.Face7x13
	glyphs := image.NewNRGBA(image.Rect(0, 0, len(text)*face.Width, face.Height))
	d := &font.Drawer{
		Dst:  glyphs,
		Src:  image.NewUniform(ink),
		Face: face,
		Dot:  fixed.P(0, face.Height),
	}
	d.DrawString(text)
	blitScaled(img, glyphs, x*hudScale, y*hudScale, hudScale*scale)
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
