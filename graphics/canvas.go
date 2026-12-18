// Package graphics draws on a canvas with opaque colors. The origin is the top
// left, x increases to the right and y increases downward. Draw from one
// goroutine. Call Show from main for a picture or Animate for a moving scene.
package graphics

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// Color is an opaque RGB color in 0xRRGGBB order.
type Color uint32

// The 16 classic VGA colors.
const (
	Black        Color = 0x000000
	Blue         Color = 0x0000aa
	Green        Color = 0x00aa00
	Cyan         Color = 0x00aaaa
	Red          Color = 0xaa0000
	Magenta      Color = 0xaa00aa
	Brown        Color = 0xaa5500
	LightGray    Color = 0xaaaaaa
	DarkGray     Color = 0x555555
	LightBlue    Color = 0x5555ff
	LightGreen   Color = 0x55ff55
	LightCyan    Color = 0x55ffff
	LightRed     Color = 0xff5555
	LightMagenta Color = 0xff55ff
	Yellow       Color = 0xffff55
	White        Color = 0xffffff
)

// RGB combines three intensities from 0 to 255.
func RGB(r, g, b uint8) Color {
	return Color(r)<<16 | Color(g)<<8 | Color(b)
}

func (ink Color) rgba() color.RGBA {
	return color.RGBA{R: byte(ink >> 16), G: byte(ink >> 8), B: byte(ink), A: 255}
}

// MaxDimension bounds each side so a canvas uses at most 64 MiB of pixels.
const MaxDimension = 4096

// Canvas retains its pixels until they are overwritten. Create one with New.
type Canvas struct {
	pixels *image.RGBA
	state  *canvasState
}

// Shallow copies share the pixels, pending writes and reusable fill source.
// draw.Draw consumes the uniform synchronously before the ink changes again.
type canvasState struct {
	ink     color.RGBA
	dirty   bool
	uniform image.Uniform
}

// New returns an opaque black canvas or an error if either dimension is outside
// [1, MaxDimension]. Valid coordinates run from (0, 0) to (width-1, height-1).
func New(width, height int) (*Canvas, error) {
	if width < 1 || height < 1 || width > MaxDimension || height > MaxDimension {
		return nil, fmt.Errorf("graphics: dimensions must be 1 to %d, got %d×%d", MaxDimension, width, height)
	}
	c := &Canvas{
		pixels: image.NewRGBA(image.Rect(0, 0, width, height)),
		state:  &canvasState{},
	}
	c.state.uniform.C = &c.state.ink
	c.Clear(Black)
	return c, nil
}

// Clear replaces every pixel with opaque ink, even for Black.
func (c *Canvas) Clear(ink Color) {
	c.state.dirty = true
	draw.Draw(c.pixels, c.pixels.Bounds(), image.NewUniform(ink.rgba()), image.Point{}, draw.Src)
}

// ClearTransparent makes every pixel transparent. Draw on the cleared
// canvas and call Sprite to preserve gaps in the artwork. Transparent
// pixels appear black in Show and Animate.
func (c *Canvas) ClearTransparent() {
	c.state.dirty = true
	clear(c.pixels.Pix)
}

// Pixel sets one pixel. Writes outside the canvas are ignored.
func (c *Canvas) Pixel(x, y int, ink Color) {
	p := c.pixels
	if !image.Pt(x, y).In(p.Rect) {
		return
	}
	// Check clipping once for both the dirty flag and the RGBA write.
	c.state.dirty = true
	i := p.PixOffset(x, y)
	dst := p.Pix[i : i+4 : i+4]
	v := ink.rgba()
	dst[0], dst[1], dst[2], dst[3] = v.R, v.G, v.B, v.A
}

// GetPixel returns the RGB color at (x, y). Transparent pixels and
// coordinates outside the canvas both return Black.
func (c *Canvas) GetPixel(x, y int) Color {
	p := c.pixels.RGBAAt(x, y)
	return RGB(p.R, p.G, p.B)
}

// FloodFill replaces pixels connected to the seed by horizontal and
// vertical steps of the same color. Transparent pixels form a separate
// region from opaque black. An off-canvas seed has no effect.
func (c *Canvas) FloodFill(x, y int, ink Color) {
	bounds := c.pixels.Bounds()
	seed := image.Pt(x, y)
	from, to := c.pixels.RGBAAt(x, y), ink.rgba()
	if !seed.In(bounds) || from == to {
		return
	}
	c.state.dirty = true
	// Mark on enqueue so each pixel is queued at most once. Check bounds
	// because RGBAAt also returns transparent black outside the canvas.
	c.pixels.SetRGBA(x, y, to)
	front := []image.Point{seed}
	var next []image.Point
	for len(front) > 0 {
		for _, p := range front {
			for _, q := range [...]image.Point{{p.X - 1, p.Y}, {p.X + 1, p.Y}, {p.X, p.Y - 1}, {p.X, p.Y + 1}} {
				if q.In(bounds) && c.pixels.RGBAAt(q.X, q.Y) == from {
					c.pixels.SetRGBA(q.X, q.Y, to)
					next = append(next, q)
				}
			}
		}
		front, next = next, front[:0]
	}
}

// Text draws one line of 7×13 cells with the top left at (x,y). Non-printable
// and non-ASCII runes use a replacement glyph. The background is untouched.
// Face7x13 is Go's basicfont adaptation of the public domain X11 misc-fixed font.
func (c *Canvas) Text(x, y int, text string, ink Color) {
	face := basicfont.Face7x13
	size := c.pixels.Bounds().Max
	if y <= -face.Height || y >= size.Y {
		return
	}
	d := font.Drawer{Dst: c.pixels, Src: image.NewUniform(ink.rgba()), Face: face}
	for _, r := range text {
		if x >= size.X {
			return
		}
		// Only convert visible glyph positions to fixed-point coordinates.
		if x > -face.Width {
			d.Dot = fixed.P(x, y+face.Ascent)
			c.state.dirty = true
			d.DrawString(string(r))
		}
		x += face.Advance
	}
}
