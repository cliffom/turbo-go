package graphics

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

// Sprite is an immutable pixel image. Its zero value is empty.
type Sprite struct {
	width, height int
	pixels        []byte // tightly packed RGBA, like a canvas from New
}

const (
	transparentCell = ' '
	pixelBytes      = 4
	alphaOffset     = 3
)

// NewSprite copies rectangular artwork with one cell per rune. Spaces are
// transparent and must not appear in palette. Every other rune must map to
// an opaque color. Both dimensions must be in [1, MaxDimension]. Errors
// count rows and columns from one. For built-in artwork that must be
// valid at startup, see [MustNewSprite].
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
	s := &Sprite{width: width, height: len(rows), pixels: make([]byte, width*len(rows)*pixelBytes)}
	offset := 0
	for y, row := range rows {
		x := 0
		for _, r := range row {
			if r != transparentCell {
				ink, ok := palette[r]
				if !ok {
					return nil, fmt.Errorf("graphics: no color for %q at row %d, column %d", r, y+1, x+1)
				}
				p := s.pixels[offset : offset+pixelBytes]
				v := ink.rgba()
				p[0], p[1], p[2], p[3] = v.R, v.G, v.B, v.A
			}
			offset += pixelBytes
			x++
		}
	}
	return s, nil
}

// MustNewSprite calls [NewSprite] and panics with the returned error if
// the artwork or palette is invalid. Use it for built-in artwork where a
// mistake is a programming error. For artwork supplied at runtime, use
// [NewSprite] so you can handle the error.
func MustNewSprite(rows []string, palette map[rune]Color) *Sprite {
	s, err := NewSprite(rows, palette)
	if err != nil {
		panic(err)
	}
	return s
}

// Sprite copies the entire canvas at its original size, including transparent
// margins and gaps. Later drawing and clearing leave the snapshot unchanged.
// Each snapshot stores four bytes per pixel. Keep it for repeated draws.
func (c *Canvas) Sprite() *Sprite {
	size := c.pixels.Bounds().Size()
	return &Sprite{width: size.X, height: size.Y, pixels: bytes.Clone(c.pixels.Pix)}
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
	if s == nil {
		return
	}
	c.drawPixels(x, y, s.width, s.height, s.pixels, scale)
}

// DrawCanvas draws the current pixels of source with its top left at (x,y).
// As with DrawSprite, each opaque pixel fills a clipped scale by scale square.
// Transparent pixels leave the destination unchanged. Drawing neither changes
// nor retains source. Later edits affect only future draws.
//
// A nil source, a nonpositive scale or a source sharing the destination's
// pixels (including a shallow copy) draws nothing. To draw a canvas onto
// itself, take a snapshot with Sprite and use DrawSprite.
func (c *Canvas) DrawCanvas(x, y int, source *Canvas, scale int) {
	if source == nil || source.pixels == nil || source.pixels == c.pixels {
		return
	}
	size := source.pixels.Rect.Max
	c.drawPixels(x, y, size.X, size.Y, source.pixels.Pix, scale)
}

// On sparse artwork, setting up two rows can outweigh the savings
// from processing fewer than two groups of four pixels.
const minWidth2x = 8

func (c *Canvas) drawPixels(x, y, width, height int, src []byte, scale int) {
	if scale <= 0 {
		return
	}
	dst := c.pixels
	size := dst.Rect.Max
	// Two pixel pairs cover at most four pixels. Bound scale before
	// multiplying, and compare remaining space without adding to x or y.
	const maxPairScale = 4
	if scale <= maxPairScale && x >= 0 && y >= 0 &&
		x <= size.X-width*scale && y <= size.Y-height*scale {
		if scale == 2 && width >= minWidth2x {
			c.drawPixels2x(x, y, width, height, src)
			return
		}
		c.drawPixelsInBounds(x, y, width, height, src, scale)
		return
	}
	col, left := spriteStart(x, scale, width)
	row, top := spriteStart(y, scale, height)
	if col == width || left >= size.X {
		return
	}
	for ; row < height && top < size.Y; row++ {
		bottom := spriteEnd(top, scale, size.Y)
		line := src[row*width*pixelBytes : (row+1)*width*pixelBytes]
		x0 := left
		for i := col * pixelBytes; i <= len(line)-pixelBytes && x0 < size.X; i += pixelBytes {
			x1 := spriteEnd(x0, scale, size.X)
			if line[i+alphaOffset] != 0 {
				pixel := binary.LittleEndian.Uint32(line[i:])
				c.state.dirty = true
				for py := max(0, top); py < bottom; py++ {
					start := dst.PixOffset(max(0, x0), py)
					end := dst.PixOffset(x1, py)
					p := dst.Pix[start:end]
					for len(p) >= pixelBytes {
						binary.LittleEndian.PutUint32(p, pixel)
						p = p[pixelBytes:]
					}
				}
			}
			x0 = x1
		}
		top = bottom
	}
}

// drawPixels2x expands four fully visible source pixels at a time.
func (c *Canvas) drawPixels2x(x, y, width, height int, src []byte) {
	const groupBytes = 4 * pixelBytes
	const pairBytes = 2 * pixelBytes
	// In each little-endian RGBA pair, alpha occupies bytes 3 and 7.
	const alphaMask = 0xff000000ff000000
	dst, stride := c.pixels.Pix, c.pixels.Stride
	start := c.pixels.PixOffset(x, y)
	rowBytes := width * pixelBytes
	for range height {
		line := src[:rowBytes]
		src = src[rowBytes:]
		row := dst[start : start+2*rowBytes]
		next := dst[start+stride : start+stride+2*rowBytes]
		i := 0
		for ; i <= len(line)-groupBytes; i += groupBytes {
			a := binary.LittleEndian.Uint64(line[i:])
			b := binary.LittleEndian.Uint64(line[i+pairBytes:])
			if (a|b)&alphaMask == 0 {
				continue
			}
			c.state.dirty = true
			pos := 2 * i
			// Bound both spans once for all four potential writes.
			end := pos + 2*groupBytes
			top := row[pos:end:end]
			bottom := next[pos:end:end]
			putPixel2x(top, bottom, 0, uint32(a))
			putPixel2x(top, bottom, pairBytes, uint32(a>>32))
			putPixel2x(top, bottom, 2*pairBytes, uint32(b))
			putPixel2x(top, bottom, 3*pairBytes, uint32(b>>32))
		}
		for ; i <= len(line)-pixelBytes; i += pixelBytes {
			if putPixel2x(row, next, 2*i, binary.LittleEndian.Uint32(line[i:])) {
				c.state.dirty = true
			}
		}
		start += 2 * stride
	}
}

// putPixel2x duplicates a nontransparent RGBA pixel across both rows and
// reports whether it wrote anything.
func putPixel2x(top, bottom []byte, offset int, pixel uint32) bool {
	if pixel>>(8*alphaOffset) == 0 {
		return false
	}
	pair := pixelPair(pixel)
	binary.LittleEndian.PutUint64(top[offset:], pair)
	binary.LittleEndian.PutUint64(bottom[offset:], pair)
	return true
}

func pixelPair(pixel uint32) uint64 {
	return uint64(pixel) | uint64(pixel)<<32
}

// drawPixelsInBounds writes small, fully visible cells directly into RGBA
// rows. Explicit byte order keeps the pixel layout independent of the CPU.
func (c *Canvas) drawPixelsInBounds(x, y, width, height int, src []byte, scale int) {
	dst, stride := c.pixels.Pix, c.pixels.Stride
	start := c.pixels.PixOffset(x, y)
	rowBytes := width * pixelBytes
	for range height {
		line := src[:rowBytes]
		src = src[rowBytes:]
		for j := 0; j <= len(line)-pixelBytes; j += pixelBytes {
			if line[j+alphaOffset] == 0 {
				continue
			}
			c.state.dirty = true
			pixel := binary.LittleEndian.Uint32(line[j:])
			pos := start + j*scale
			if scale == 1 {
				binary.LittleEndian.PutUint32(dst[pos:], pixel)
				continue
			}
			pair := pixelPair(pixel)
			if scale == 2 {
				binary.LittleEndian.PutUint64(dst[pos:], pair)
				binary.LittleEndian.PutUint64(dst[pos+stride:], pair)
				continue
			}
			// At 3× the pairs overlap on the middle pixel. At 4× they abut.
			for range scale {
				binary.LittleEndian.PutUint64(dst[pos:], pair)
				binary.LittleEndian.PutUint64(dst[pos+(scale-2)*pixelBytes:], pair)
				pos += stride
			}
		}
		start += stride * scale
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
