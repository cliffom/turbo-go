package graphics

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"unicode/utf8"
)

// Sprite is an immutable pixel image. Its zero value is empty.
type Sprite struct {
	width, height int
	pixels        []color.RGBA
}

const transparentCell = ' '

// NewSprite copies rectangular artwork with one cell per rune. Spaces are
// transparent and must not appear in palette. Every other rune must map to
// an opaque color. Both dimensions must be in [1, MaxDimension]. Errors
// count rows and columns from one.
func NewSprite(rows []string, palette map[rune]Color) (*Sprite, error) {
	if _, ok := palette[transparentCell]; ok {
		return nil, fmt.Errorf("graphics: space is reserved for transparency")
	}
	if len(rows) < 1 || len(rows) > MaxDimension {
		return nil, fmt.Errorf("graphics: sprite height must be 1 to %d, got %d", MaxDimension, len(rows))
	}
	width := utf8.RuneCountInString(rows[0])
	if width < 1 || width > MaxDimension {
		return nil, fmt.Errorf("graphics: sprite row 1 width must be 1 to %d, got %d", MaxDimension, width)
	}
	for i, row := range rows[1:] {
		if n := utf8.RuneCountInString(row); n != width {
			return nil, fmt.Errorf("graphics: sprite row %d, column %d: got %d cells, want %d", i+2, min(n, width)+1, n, width)
		}
	}
	s := &Sprite{width: width, height: len(rows), pixels: make([]color.RGBA, width*len(rows))}
	for y, row := range rows {
		x := 0
		for _, r := range row {
			if r != transparentCell {
				ink, ok := palette[r]
				if !ok {
					return nil, fmt.Errorf("graphics: no color for %q at row %d, column %d", r, y+1, x+1)
				}
				s.pixels[y*width+x] = ink.rgba()
			}
			x++
		}
	}
	return s, nil
}

// Sprite copies the entire canvas at its original size, including transparent
// margins and gaps. Later drawing and clearing leave the snapshot unchanged.
// Each snapshot stores four bytes per pixel. Keep it for repeated draws.
func (c *Canvas) Sprite() *Sprite {
	size := c.pixels.Bounds().Size()
	pixels := make([]color.RGBA, size.X*size.Y)
	// New owns a tightly packed RGBA image. Copy its channels in byte order.
	src := c.pixels.Pix
	for i := range pixels {
		p := src[4*i : 4*i+4]
		pixels[i] = color.RGBA{R: p[0], G: p[1], B: p[2], A: p[3]}
	}
	return &Sprite{width: size.X, height: size.Y, pixels: pixels}
}

// Width returns the unscaled width including transparent columns.
func (s *Sprite) Width() int { return s.width }

// Height returns the unscaled height including transparent rows.
func (s *Sprite) Height() int { return s.height }

// DrawSprite places the top left of s, including transparent margins, at
// (x,y). Each opaque cell covers a scale by scale square clipped to the
// canvas. Transparent cells leave earlier drawing intact. A nil or empty
// sprite or a nonpositive scale draws nothing.
func (c *Canvas) DrawSprite(x, y int, s *Sprite, scale int) {
	if s == nil || scale <= 0 {
		return
	}
	dst := c.pixels
	size := dst.Rect.Max
	// Two pixel pairs cover at most four pixels. Bound scale before
	// multiplying, and compare remaining space without adding to x or y.
	const maxPairScale = 4
	if scale <= maxPairScale && x >= 0 && y >= 0 &&
		x <= size.X-s.width*scale && y <= size.Y-s.height*scale {
		c.drawSpriteInBounds(x, y, s, scale)
		return
	}
	col, left := spriteStart(x, scale, s.width)
	row, top := spriteStart(y, scale, s.height)
	if col == s.width || left >= size.X {
		return
	}
	for ; row < s.height && top < size.Y; row++ {
		bottom := spriteEnd(top, scale, size.Y)
		line := s.pixels[row*s.width : (row+1)*s.width]
		x0 := left
		for i := col; i < s.width && x0 < size.X; i++ {
			x1 := spriteEnd(x0, scale, size.X)
			if ink := line[i]; ink.A != 0 {
				c.state.dirty = true
				for py := max(0, top); py < bottom; py++ {
					start := dst.PixOffset(max(0, x0), py)
					end := dst.PixOffset(x1, py)
					p := dst.Pix[start:end]
					for len(p) >= 4 {
						p[0], p[1], p[2], p[3] = ink.R, ink.G, ink.B, ink.A
						p = p[4:]
					}
				}
			}
			x0 = x1
		}
		top = bottom
	}
}

// drawSpriteInBounds writes small, fully visible cells directly into RGBA
// rows. Explicit byte order keeps the pixel layout independent of the CPU.
func (c *Canvas) drawSpriteInBounds(x, y int, s *Sprite, scale int) {
	dst := c.pixels
	const pixelBytes = 4
	for i := range s.height {
		start := dst.PixOffset(x, y+i*scale)
		for j, ink := range s.pixels[i*s.width : (i+1)*s.width] {
			if ink.A == 0 {
				continue
			}
			c.state.dirty = true
			pos := start + j*scale*pixelBytes
			pixel := uint32(ink.R) | uint32(ink.G)<<8 | uint32(ink.B)<<16 | uint32(ink.A)<<24
			if scale == 1 {
				binary.LittleEndian.PutUint32(dst.Pix[pos:], pixel)
				continue
			}
			pair := uint64(pixel) | uint64(pixel)<<32
			if scale == 2 {
				binary.LittleEndian.PutUint64(dst.Pix[pos:], pair)
				binary.LittleEndian.PutUint64(dst.Pix[pos+dst.Stride:], pair)
				continue
			}
			// At 3× the pairs overlap on the middle pixel. At 4× they abut.
			for range scale {
				binary.LittleEndian.PutUint64(dst.Pix[pos:], pair)
				binary.LittleEndian.PutUint64(dst.Pix[pos+(scale-2)*pixelBytes:], pair)
				pos += dst.Stride
			}
		}
	}
}

// Skip whole cells before the canvas. Unsigned distance also covers MinInt.
// The first remaining cell may straddle zero, so retain its signed offset.
func spriteStart(origin, scale, cells int) (int, int) {
	if origin >= 0 {
		return 0, origin
	}
	skip := -uint(origin) / uint(scale)
	return int(min(skip, uint(cells))), origin % scale
}

// A negative start can safely advance by any positive scale. For positive
// starts, bound the step before adding to avoid overflowing at MaxInt.
func spriteEnd(start, scale, limit int) int {
	if start >= 0 && scale >= limit-start {
		return limit
	}
	return min(start+scale, limit)
}
