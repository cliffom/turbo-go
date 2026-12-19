package graphics

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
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
	if s == nil || s.width == 0 {
		return
	}
	c.drawPixels(x, y, s.width, s.height, s.pixels, s.width*pixelBytes, scale, FlipNone)
}

// Flip selects the axes to mirror when drawing a sprite. Combine flags with
// | for both axes. Zero keeps the original orientation.
type Flip uint8

// Sprite reflections include transparent margins.
const (
	FlipHorizontal Flip = 1 << iota // Exchange left and right.
	FlipVertical                    // Exchange top and bottom.
	FlipNone       Flip = 0         // Keep the original orientation.
)

// DrawSpriteFlipped works like [Canvas.DrawSprite] but mirrors the artwork
// within the same destination bounds, leaving s unchanged.
func (c *Canvas) DrawSpriteFlipped(x, y int, s *Sprite, scale int, flip Flip) {
	if s == nil || s.width == 0 {
		return
	}
	c.drawPixels(x, y, s.width, s.height, s.pixels, s.width*pixelBytes, scale, flip)
}

// DrawSpriteRegion draws only the rectangle src of s, without copying it.
// Min is inclusive and Max exclusive, in unscaled sprite pixels. Flips
// apply within src before scaling and clipping. The top left stays at (x,y).
// Empty or partially out-of-bounds rectangles draw nothing, as do a nil
// sprite and a nonpositive scale. Transparent pixels leave the canvas intact.
func (c *Canvas) DrawSpriteRegion(x, y int, s *Sprite, src image.Rectangle, scale int, flip Flip) {
	if s == nil || src.Empty() || !src.In(image.Rect(0, 0, s.width, s.height)) {
		return
	}
	start := (src.Min.Y*s.width + src.Min.X) * pixelBytes
	c.drawPixels(x, y, src.Dx(), src.Dy(), s.pixels[start:], s.width*pixelBytes, scale, flip)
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
	c.drawPixels(x, y, size.X, size.Y, source.pixels.Pix, source.pixels.Stride, scale, FlipNone)
}

// On sparse artwork, setting up two rows can outweigh the savings
// from processing fewer than two groups of four pixels.
const minWidth2x = 8

func (c *Canvas) drawPixels(x, y, width, height int, src []byte, srcStride, scale int, flip Flip) {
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
		if scale == 2 && width >= minWidth2x && flip == FlipNone {
			c.drawPixels2x(x, y, width, height, src, srcStride)
			return
		}
		c.drawPixelsInBounds(x, y, width, height, src, srcStride, scale, flip)
		return
	}
	col, left := spriteStart(x, scale, width)
	row, top := spriteStart(y, scale, height)
	if col == width || row == height || left >= size.X || top >= size.Y {
		return
	}
	// At 1× there are no partial cells. Clip a scrolling strip once
	// and draw the visible rectangle as a region of the original sheet.
	if scale == 1 {
		w, h := min(width-col, size.X-left), min(height-row, size.Y-top)
		if flip&FlipHorizontal != 0 {
			col = width - col - w
		}
		if flip&FlipVertical != 0 {
			row = height - row - h
		}
		c.drawPixelsInBounds(left, top, w, h, src[row*srcStride+col*pixelBytes:], srcStride, scale, flip)
		return
	}
	// Walk the visible cells in destination order. Reverse the source
	// steps after skipping clipped cells, even for extreme origins.
	step := pixelBytes
	if flip&FlipHorizontal != 0 {
		col = width - 1 - col
		step = -step
	}
	srcStart := row * srcStride
	if flip&FlipVertical != 0 {
		srcStart = (height - 1 - row) * srcStride
		srcStride = -srcStride
	}
	for ; row < height && top < size.Y; row++ {
		bottom := spriteEnd(top, scale, size.Y)
		line := src[srcStart : srcStart+width*pixelBytes]
		srcStart += srcStride
		x0 := left
		for i := col * pixelBytes; uint(i) < uint(len(line)) && x0 < size.X; i += step {
			x1 := spriteEnd(x0, scale, size.X)
			if line[i+alphaOffset] != 0 {
				pixel := binary.LittleEndian.Uint32(line[i:])
				c.state.dirty = true
				start := dst.PixOffset(max(0, x0), max(0, top))
				span := (x1 - max(0, x0)) * pixelBytes
				for py := max(0, top); py < bottom; py++ {
					p := dst.Pix[start : start+span]
					start += dst.Stride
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
func (c *Canvas) drawPixels2x(x, y, width, height int, src []byte, srcStride int) {
	const groupBytes = 4 * pixelBytes
	const pairBytes = 2 * pixelBytes
	// In each little-endian RGBA pair, alpha occupies bytes 3 and 7.
	const alphaMask = 0xff000000ff000000
	dst, stride := c.pixels.Pix, c.pixels.Stride
	start := c.pixels.PixOffset(x, y)
	rowBytes := width * pixelBytes
	for rowIndex := range height {
		offset := rowIndex * srcStride
		line := src[offset : offset+rowBytes]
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
func (c *Canvas) drawPixelsInBounds(x, y, width, height int, src []byte, srcStride, scale int, flip Flip) {
	dst, stride := c.pixels.Pix, c.pixels.Stride
	start := c.pixels.PixOffset(x, y)
	xScale, rowStep := scale, stride*scale
	// Read the sheet forwards and reverse the destination cell order.
	if flip&FlipHorizontal != 0 {
		start += (width - 1) * scale * pixelBytes
		xScale = -scale
	}
	if flip&FlipVertical != 0 {
		start += (height - 1) * rowStep
		rowStep = -rowStep
	}
	rowBytes := width * pixelBytes
	for rowIndex := range height {
		offset := rowIndex * srcStride
		line := src[offset : offset+rowBytes]
		if scale == 1 {
			pos := start
			for j := 0; j <= len(line)-pixelBytes; j, pos = j+pixelBytes, pos+xScale*pixelBytes {
				if line[j+alphaOffset] == 0 {
					continue
				}
				c.state.dirty = true
				binary.LittleEndian.PutUint32(dst[pos:], binary.LittleEndian.Uint32(line[j:]))
			}
			start += rowStep
			continue
		}
		for j := 0; j <= len(line)-pixelBytes; j += pixelBytes {
			if line[j+alphaOffset] == 0 {
				continue
			}
			c.state.dirty = true
			pixel := binary.LittleEndian.Uint32(line[j:])
			pos := start + j*xScale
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
		start += rowStep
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
