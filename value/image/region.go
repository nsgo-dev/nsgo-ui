package image

import (
	"errors"
	"fmt"
	stdimage "image"
	"math"
)

// ErrRegion is the error for a region CropImage cannot crop: an empty
// rectangle, a rotation other than a quarter turn, or no source pixels.
var ErrRegion = errors.New("image: invalid crop region")

// Rect is a rectangle in pixels, which may have fractional edges.
type Rect struct {
	X, Y, Width, Height float64
}

// Region is the part of an image to crop. X, Y, Width and Height are in
// pixels of the oriented image (see the package doc), whose size is
// OrientedSize of the source's. Parts outside the image crop to
// transparent pixels.
type Region struct {
	X, Y, Width, Height float64
	// Rotation turns the source clockwise, in degrees: 0, 90, 180 or 270
	// (-90 is 270, and so on).
	Rotation int
	// FlipX mirrors the rotated image left to right, FlipY top to bottom.
	FlipX, FlipY bool
}

// Rect returns the region's rectangle.
func (r Region) Rect() Rect { return Rect{r.X, r.Y, r.Width, r.Height} }

// turns returns the rotation in quarter turns from 0 to 3, and false when it
// is not a multiple of 90.
func (r Region) turns() (int, bool) {
	if r.Rotation%90 != 0 {
		return 0, false
	}
	return ((r.Rotation/90)%4 + 4) % 4, true
}

func (r Region) check() (int, error) {
	q, ok := r.turns()
	switch {
	case !ok:
		return 0, fmt.Errorf("%w: rotation %d is not a quarter turn", ErrRegion, r.Rotation)
	case !(r.Width > 0 && r.Height > 0) || math.IsInf(r.Width, 0) || math.IsInf(r.Height, 0) ||
		math.IsNaN(r.X) || math.IsNaN(r.Y) || math.IsInf(r.X, 0) || math.IsInf(r.Y, 0):
		return 0, fmt.Errorf("%w: rectangle %v", ErrRegion, r.Rect())
	}
	return q, nil
}

// OrientedSize returns the size of an image of size src after rotation
// degrees clockwise: width and height swap for 90 and 270.
func OrientedSize(src stdimage.Point, rotation int) stdimage.Point {
	if (rotation/90)%2 != 0 {
		return stdimage.Point{X: src.Y, Y: src.X}
	}
	return src
}

// ToSource maps point (x, y) of the oriented image to the source image of
// size src, so a press on the shown image finds its source pixel.
func (r Region) ToSource(x, y float64, src stdimage.Point) (float64, float64) {
	q, _ := r.turns()
	o := OrientedSize(src, q*90)
	w, h := float64(src.X), float64(src.Y)
	if r.FlipX {
		x = float64(o.X) - x
	}
	if r.FlipY {
		y = float64(o.Y) - y
	}
	switch q {
	case 1:
		return y, h - x
	case 2:
		return w - x, h - y
	case 3:
		return w - y, x
	}
	return x, y
}

// FromSource maps point (x, y) of the source image of size src to the
// oriented image, the inverse of ToSource.
func (r Region) FromSource(x, y float64, src stdimage.Point) (float64, float64) {
	q, _ := r.turns()
	o := OrientedSize(src, q*90)
	w, h := float64(src.X), float64(src.Y)
	switch q {
	case 1:
		x, y = h-y, x
	case 2:
		x, y = w-x, h-y
	case 3:
		x, y = y, w-x
	}
	if r.FlipX {
		x = float64(o.X) - x
	}
	if r.FlipY {
		y = float64(o.Y) - y
	}
	return x, y
}

// SourceRect returns the region's rectangle in the pixels of the source
// image of size src, before rotation and flips.
func (r Region) SourceRect(src stdimage.Point) Rect {
	x0, y0 := r.ToSource(r.X, r.Y, src)
	x1, y1 := r.ToSource(r.X+r.Width, r.Y+r.Height, src)
	return Rect{math.Min(x0, x1), math.Min(y0, y1), math.Abs(x1 - x0), math.Abs(y1 - y0)}
}

// Fit returns the largest region of aspect ratio aspect (width over height)
// centered in the image of size src oriented by orient, which gives the
// rotation and flips. An aspect of 0 or less covers the whole image.
func Fit(src stdimage.Point, aspect float64, orient Region) Region {
	o := OrientedSize(src, orient.Rotation)
	w, h := float64(o.X), float64(o.Y)
	cw, ch := w, h
	if aspect > 0 {
		if cw/aspect <= h {
			ch = cw / aspect
		} else {
			cw = ch * aspect
		}
	}
	orient.X, orient.Y, orient.Width, orient.Height = (w-cw)/2, (h-ch)/2, cw, ch
	return orient
}

// Clamp returns r moved inside the oriented image of size src, shrunk to
// fit first if it is larger. Shrinking keeps the aspect ratio when
// keepAspect is true.
func (r Region) Clamp(src stdimage.Point, keepAspect bool) Region {
	o := OrientedSize(src, r.Rotation)
	w, h := float64(o.X), float64(o.Y)
	if keepAspect && r.Width > 0 && r.Height > 0 {
		if f := math.Min(1, math.Min(w/r.Width, h/r.Height)); f < 1 {
			cx, cy := r.X+r.Width/2, r.Y+r.Height/2
			r.Width, r.Height = r.Width*f, r.Height*f
			r.X, r.Y = cx-r.Width/2, cy-r.Height/2
		}
	}
	r.Width, r.Height = math.Min(r.Width, w), math.Min(r.Height, h)
	r.X = math.Max(0, math.Min(r.X, w-r.Width))
	r.Y = math.Max(0, math.Min(r.Y, h-r.Height))
	return r
}

// WithAspect returns r reshaped to aspect ratio aspect (width over height)
// about its center, keeping its area, then clamped into the oriented image
// of size src.
func (r Region) WithAspect(aspect float64, src stdimage.Point) Region {
	if aspect <= 0 {
		return r.Clamp(src, false)
	}
	cx, cy := r.X+r.Width/2, r.Y+r.Height/2
	area := r.Width * r.Height
	r.Width = math.Sqrt(area * aspect)
	r.Height = r.Width / aspect
	r.X, r.Y = cx-r.Width/2, cy-r.Height/2
	return r.Clamp(src, true)
}

// Rotate returns r with the image turned quarterTurns clockwise (negative
// turns go counterclockwise), the rectangle turning with it so it covers
// the same pixels.
func (r Region) Rotate(quarterTurns int, src stdimage.Point) Region {
	q := ((quarterTurns % 4) + 4) % 4
	for range q {
		o := OrientedSize(src, r.Rotation)
		// Turning the shown image clockwise moves its point (x, y) to
		// (height - y, x); a flip before the turn is the other flip after it.
		r.X, r.Y, r.Width, r.Height = float64(o.Y)-r.Y-r.Height, r.X, r.Height, r.Width
		r.FlipX, r.FlipY = r.FlipY, r.FlipX
		t, _ := r.turns()
		r.Rotation = (t + 1) % 4 * 90
	}
	return r
}

// Flip returns r with the shown image mirrored, left to right when
// horizontal is true and top to bottom otherwise, the rectangle mirrored
// with it.
func (r Region) Flip(horizontal bool, src stdimage.Point) Region {
	o := OrientedSize(src, r.Rotation)
	if horizontal {
		r.X = float64(o.X) - r.X - r.Width
		r.FlipX = !r.FlipX
	} else {
		r.Y = float64(o.Y) - r.Y - r.Height
		r.FlipY = !r.FlipY
	}
	return r
}
