package image

import (
	"bytes"
	"fmt"
	stdimage "image"
	stdcolor "image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"math"
)

// Format is an output file format.
type Format int

const (
	// PNG keeps transparency, the default.
	PNG Format = iota
	// JPEG has no transparency: transparent pixels, such as those outside a
	// Circle, are filled with CropOptions.Background.
	JPEG
)

// Shape is the outline of the cropped image.
type Shape int

const (
	// Rectangle keeps the whole region, the default.
	Rectangle Shape = iota
	// Circle keeps the circle (an ellipse for a non-square output)
	// inscribed in the output, with a smooth edge, and makes the corners
	// transparent: use PNG to keep them, as JPEG fills them with the
	// background.
	Circle
)

// CropOptions tunes Crop and CropImage.
type CropOptions struct {
	// Width and Height are the output size in pixels. Both 0 is the
	// region's size, rounded; one of them 0 follows the region's aspect
	// ratio.
	Width, Height int
	// Shape is the outline of the output.
	Shape Shape
	// Format is the file format CropImage writes.
	Format Format
	// Quality is the JPEG quality from 1 to 100; 0 is 90.
	Quality int
	// Background fills transparent pixels in JPEG output; nil is white.
	Background stdcolor.Color
}

// OutputSize returns the size Crop makes for region r with opts.
func (opts CropOptions) OutputSize(r Region) stdimage.Point {
	w, h := opts.Width, opts.Height
	switch {
	case w <= 0 && h <= 0:
		w, h = int(math.Round(r.Width)), int(math.Round(r.Height))
	case w <= 0:
		w = int(math.Round(float64(h) * r.Width / r.Height))
	case h <= 0:
		h = int(math.Round(float64(w) * r.Height / r.Width))
	}
	return stdimage.Point{X: max(1, w), Y: max(1, h)}
}

// CropImage crops source to region and returns it encoded as opts.Format.
// See Crop for how pixels are taken.
func CropImage(source stdimage.Image, region Region, opts CropOptions) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteCrop(&buf, source, region, opts); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteCrop is CropImage writing to w.
func WriteCrop(w io.Writer, source stdimage.Image, region Region, opts CropOptions) error {
	img, err := Crop(source, region, opts)
	if err != nil {
		return err
	}
	switch opts.Format {
	case PNG:
		return png.Encode(w, img)
	case JPEG:
		bg := opts.Background
		if bg == nil {
			bg = stdcolor.White
		}
		flat := stdimage.NewRGBA(img.Bounds())
		draw.Draw(flat, flat.Rect, stdimage.NewUniform(bg), stdimage.Point{}, draw.Src)
		draw.Draw(flat, flat.Rect, img, stdimage.Point{}, draw.Over)
		q := opts.Quality
		if q <= 0 {
			q = 90
		}
		return jpeg.Encode(w, flat, &jpeg.Options{Quality: min(q, 100)})
	}
	return fmt.Errorf("image: unknown format %d", opts.Format)
}

// Crop returns the part of source that region covers, oriented, scaled to
// opts' output size and shaped, as an image whose bounds start at (0, 0).
// Shrinking averages the source pixels each output pixel covers, and
// enlarging interpolates between them; parts of the region outside source
// are transparent.
func Crop(source stdimage.Image, region Region, opts CropOptions) (*stdimage.RGBA, error) {
	q, err := region.check()
	if err != nil {
		return nil, err
	}
	b := source.Bounds()
	src := b.Size()
	if src.X <= 0 || src.Y <= 0 {
		return nil, fmt.Errorf("%w: empty source", ErrRegion)
	}
	size := opts.OutputSize(region)
	oriented := OrientedSize(src, q*90)
	xs := weights(region.X, region.Width, size.X, oriented.X)
	ys := weights(region.Y, region.Height, size.Y, oriented.Y)

	// Copy the source pixels the region covers, premultiplied.
	need := neededRect(region, xs, ys, src)
	if need.Empty() {
		return stdimage.NewRGBA(stdimage.Rect(0, 0, size.X, size.Y)), nil
	}
	pix := stdimage.NewRGBA(need)
	draw.Draw(pix, need, source, b.Min.Add(need.Min), draw.Src)

	// sourceAt maps an oriented pixel to its source pixel's offset in pix.
	sourceAt := func(u, v int) int {
		x, y := region.ToSource(float64(u)+0.5, float64(v)+0.5, src)
		return pix.PixOffset(int(math.Floor(x)), int(math.Floor(y)))
	}

	out := stdimage.NewRGBA(stdimage.Rect(0, 0, size.X, size.Y))
	for oy, wy := range ys {
		for ox, wx := range xs {
			var acc [4]float64
			for _, ty := range wy {
				for _, tx := range wx {
					w := tx.w * ty.w
					i := sourceAt(tx.i, ty.i)
					acc[0] += w * float64(pix.Pix[i])
					acc[1] += w * float64(pix.Pix[i+1])
					acc[2] += w * float64(pix.Pix[i+2])
					acc[3] += w * float64(pix.Pix[i+3])
				}
			}
			if opts.Shape == Circle {
				m := circleCoverage(ox, oy, size)
				for k := range acc {
					acc[k] *= m
				}
			}
			i := out.PixOffset(ox, oy)
			a := math.Min(255, math.Round(acc[3]))
			out.Pix[i+3] = uint8(a)
			for k := range 3 {
				out.Pix[i+k] = uint8(math.Min(a, math.Max(0, math.Round(acc[k]))))
			}
		}
	}
	return out, nil
}

// tap is one source column or row an output pixel takes, with its weight.
type tap struct {
	i int
	w float64
}

// weights returns, for each of n output pixels spanning [start, start+length)
// of an axis of size limit, the oriented pixels it takes: the pixels its
// span covers when shrinking, the two nearest when enlarging. Pixels outside
// the axis are left out, so their weight goes transparent.
func weights(start, length float64, n, limit int) [][]tap {
	step := length / float64(n)
	out := make([][]tap, n)
	for k := range out {
		if step > 1 {
			lo, hi := start+float64(k)*step, start+float64(k+1)*step
			for i := max(0, int(math.Floor(lo))); i < min(limit, int(math.Ceil(hi))); i++ {
				if w := (math.Min(hi, float64(i+1)) - math.Max(lo, float64(i))) / step; w > 0 {
					out[k] = append(out[k], tap{i, w})
				}
			}
			continue
		}
		c := start + (float64(k)+0.5)*step
		if c < 0 || c > float64(limit) {
			continue
		}
		p := math.Min(math.Max(c-0.5, 0), float64(limit-1))
		i := int(math.Floor(p))
		f := p - float64(i)
		out[k] = append(out[k], tap{i, 1 - f})
		if f > 0 && i+1 < limit {
			out[k] = append(out[k], tap{i + 1, f})
		}
	}
	return out
}

// neededRect returns the source pixels the taps reach.
func neededRect(r Region, xs, ys [][]tap, src stdimage.Point) stdimage.Rectangle {
	u0, u1 := span(xs)
	v0, v1 := span(ys)
	if u1 < 0 || v1 < 0 {
		return stdimage.Rectangle{}
	}
	x0, y0 := r.ToSource(float64(u0)+0.5, float64(v0)+0.5, src)
	x1, y1 := r.ToSource(float64(u1)+0.5, float64(v1)+0.5, src)
	return stdimage.Rect(int(math.Floor(math.Min(x0, x1))), int(math.Floor(math.Min(y0, y1))),
		int(math.Floor(math.Max(x0, x1)))+1, int(math.Floor(math.Max(y0, y1)))+1)
}

// span returns the lowest and highest index the taps reach, or -1 for the
// highest when they reach none.
func span(ts [][]tap) (lo, hi int) {
	lo, hi = math.MaxInt, -1
	for _, t := range ts {
		for _, x := range t {
			lo, hi = min(lo, x.i), max(hi, x.i)
		}
	}
	return lo, hi
}

// circleCoverage returns how much of output pixel (x, y) lies inside the
// ellipse inscribed in an output of size, for an antialiased edge.
func circleCoverage(x, y int, size stdimage.Point) float64 {
	rx, ry := float64(size.X)/2, float64(size.Y)/2
	dx, dy := (float64(x)+0.5-rx)/rx, (float64(y)+0.5-ry)/ry
	d := (math.Sqrt(dx*dx+dy*dy) - 1) * math.Min(rx, ry)
	return math.Min(1, math.Max(0, 0.5-d))
}
