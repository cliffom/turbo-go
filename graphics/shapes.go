package graphics

import "math"

// MaxCoordinate bounds the absolute value of line endpoints, ellipse
// centers and radii. Larger values are ignored to keep arithmetic bounded.
const MaxCoordinate = 1<<30 - 1

func validPoint(x, y int) bool {
	return x >= -MaxCoordinate && x <= MaxCoordinate && y >= -MaxCoordinate && y <= MaxCoordinate
}

// Line joins two points, including both endpoints. A zero-length line
// draws one pixel. Endpoints must be within ±MaxCoordinate.
func (c *Canvas) Line(x0, y0, x1, y1 int, ink Color) {
	if !validPoint(x0, y0) || !validPoint(x1, y1) {
		return
	}
	// Walk the longer axis, clipped before iteration. Compute each minor
	// coordinate from the original line so clipping does not change its slope.
	steep := math.Abs(float64(y1-y0)) > math.Abs(float64(x1-x0))
	limit := c.pixels.Bounds().Dx()
	if steep {
		x0, y0, x1, y1 = y0, x0, y1, x1
		limit = c.pixels.Bounds().Dy()
	}
	if x1 < x0 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	if x0 == x1 {
		c.Pixel(x0, y0, ink)
		return
	}
	// Shift the minor axis into nonnegative coordinates so integer
	// division rounds consistently on both sides of the canvas edge.
	width := int64(x1 - x0)
	base := int64(y0+MaxCoordinate)*width + width/2
	for x := max(0, x0); x <= min(limit-1, x1); x++ {
		step := int64(x-x0) * int64(y1-y0)
		y := int((base+step)/width) - MaxCoordinate
		if steep {
			c.Pixel(y, x, ink)
		} else {
			c.Pixel(x, y, ink)
		}
	}
}

// Rectangle outlines a box with two opposite corners, both inclusive.
func (c *Canvas) Rectangle(x0, y0, x1, y1 int, ink Color) {
	c.FillRectangle(x0, y0, x1, y0, ink)
	c.FillRectangle(x0, y1, x1, y1, ink)
	c.FillRectangle(x0, y0, x0, y1, ink)
	c.FillRectangle(x1, y0, x1, y1, ink)
}

// FillRectangle fills a box with two opposite corners, both inclusive.
func (c *Canvas) FillRectangle(x0, y0, x1, y1 int, ink Color) {
	size := c.pixels.Bounds().Max
	left, top := max(0, min(x0, x1)), max(0, min(y0, y1))
	right, bottom := min(size.X-1, max(x0, x1)), min(size.Y-1, max(y0, y1))
	if left > right || top > bottom {
		return
	}
	c.state.dirty = true

	// Double the filled prefix of the first row. The final copy stops
	// at the right edge even when the width isn't a power of two.
	p := c.pixels
	start := p.PixOffset(left, top)
	row := p.Pix[start : start+(right-left+1)*pixelBytes]
	v := ink.rgba()
	row[0], row[1], row[2], row[3] = v.R, v.G, v.B, v.A
	for n := pixelBytes; n < len(row); n *= 2 {
		copy(row[n:], row[:n])
	}
	for y := top + 1; y <= bottom; y++ {
		start += p.Stride
		copy(p.Pix[start:start+len(row)], row)
	}
}

// Circle outlines a circle. Radius zero draws a pixel. See Ellipse for limits.
func (c *Canvas) Circle(x, y, radius int, ink Color) {
	c.Ellipse(x, y, radius, radius, ink)
}

// FillCircle draws a solid circle with the same boundary as Circle.
func (c *Canvas) FillCircle(x, y, radius int, ink Color) {
	c.FillEllipse(x, y, radius, radius, ink)
}

// Ellipse outlines an ellipse centered at (x,y) with horizontal and vertical
// radii rx and ry. A zero radius collapses that axis. Negative radii and
// arguments outside ±MaxCoordinate are ignored.
func (c *Canvas) Ellipse(x, y, rx, ry int, ink Color) {
	c.ellipse(x, y, rx, ry, ink, false)
}

// FillEllipse draws a solid ellipse with the same boundary as Ellipse.
func (c *Canvas) FillEllipse(x, y, rx, ry int, ink Color) {
	c.ellipse(x, y, rx, ry, ink, true)
}

func (c *Canvas) ellipse(x, y, rx, ry int, ink Color, fill bool) {
	if rx < 0 || ry < 0 || !validPoint(x, y) || !validPoint(rx, ry) {
		return
	}
	if rx == 0 || ry == 0 {
		c.FillRectangle(x-rx, y-ry, x+rx, y+ry, ink)
		return
	}
	size := c.pixels.Bounds().Max
	// Sample along both axes to keep shallow and steep arcs connected.
	for row := max(0, y-ry); row <= min(size.Y-1, y+ry); row++ {
		dx := extent(row-y, ry, rx)
		if fill {
			c.FillRectangle(x-dx, row, x+dx, row, ink)
		} else {
			c.Pixel(x-dx, row, ink)
			c.Pixel(x+dx, row, ink)
		}
	}
	for col := max(0, x-rx); col <= min(size.X-1, x+rx); col++ {
		dy := extent(col-x, rx, ry)
		c.Pixel(col, y-dy, ink)
		c.Pixel(col, y+dy, ink)
	}
}

func extent(offset, radius, otherRadius int) int {
	t := float64(offset) / float64(radius)
	return int(math.Round(float64(otherRadius) * math.Sqrt(1-t*t)))
}
