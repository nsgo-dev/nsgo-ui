package image

import (
	"bytes"
	"errors"
	stdimage "image"
	stdcolor "image/color"
	"image/jpeg"
	"image/png"
	"math"
	"testing"
)

// grid returns a w×h source whose every pixel is distinct and opaque.
func grid(w, h int) *stdimage.NRGBA {
	img := stdimage.NewNRGBA(stdimage.Rect(10, 20, 10+w, 20+h)) // bounds off the origin
	for y := range h {
		for x := range w {
			img.SetNRGBA(10+x, 20+y, stdcolor.NRGBA{R: uint8(x * 20), G: uint8(y * 20), B: uint8(x*7 + y*3), A: 255})
		}
	}
	return img
}

// pixels lists an image's pixels row by row, with its size.
type pixels struct {
	w, h int
	p    []stdcolor.RGBA
}

func pixelsOf(img stdimage.Image) pixels {
	b := img.Bounds()
	out := pixels{w: b.Dx(), h: b.Dy()}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			out.p = append(out.p, stdcolor.RGBAModel.Convert(img.At(x, y)).(stdcolor.RGBA))
		}
	}
	return out
}

func (p pixels) at(x, y int) stdcolor.RGBA { return p.p[y*p.w+x] }

// rotate turns p a quarter turn clockwise, pixel by pixel.
func (p pixels) rotate() pixels {
	out := pixels{w: p.h, h: p.w, p: make([]stdcolor.RGBA, len(p.p))}
	for y := range out.h {
		for x := range out.w {
			out.p[y*out.w+x] = p.at(y, p.h-1-x)
		}
	}
	return out
}

func (p pixels) mirror(horizontal bool) pixels {
	out := pixels{w: p.w, h: p.h, p: make([]stdcolor.RGBA, len(p.p))}
	for y := range p.h {
		for x := range p.w {
			sx, sy := p.w-1-x, y
			if !horizontal {
				sx, sy = x, p.h-1-y
			}
			out.p[y*p.w+x] = p.at(sx, sy)
		}
	}
	return out
}

func (p pixels) sub(x, y, w, h int) pixels {
	out := pixels{w: w, h: h}
	for j := range h {
		for i := range w {
			out.p = append(out.p, p.at(x+i, y+j))
		}
	}
	return out
}

func (p pixels) equal(q pixels) bool {
	if p.w != q.w || p.h != q.h {
		return false
	}
	for i := range p.p {
		if p.p[i] != q.p[i] {
			return false
		}
	}
	return true
}

type orientation struct {
	rotation     int
	flipX, flipY bool
}

func orientations() []orientation {
	var out []orientation
	for _, r := range []int{0, 90, 180, 270, -90, 450} {
		for _, fx := range []bool{false, true} {
			for _, fy := range []bool{false, true} {
				out = append(out, orientation{r, fx, fy})
			}
		}
	}
	return out
}

// oriented applies o to p by turning and mirroring whole images.
func (p pixels) oriented(o orientation) pixels {
	for range ((o.rotation/90)%4 + 4) % 4 {
		p = p.rotate()
	}
	if o.flipX {
		p = p.mirror(true)
	}
	if o.flipY {
		p = p.mirror(false)
	}
	return p
}

func TestCropOrientations(t *testing.T) {
	src := grid(5, 3)
	ref := pixelsOf(src)
	size := src.Bounds().Size()
	for _, o := range orientations() {
		want := ref.oriented(o)
		full := Region{Width: float64(want.w), Height: float64(want.h), Rotation: o.rotation, FlipX: o.flipX, FlipY: o.flipY}
		got, err := Crop(src, full, CropOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if !pixelsOf(got).equal(want) {
			t.Errorf("%+v: whole image differs", o)
		}
		// A part of the oriented image, at its own size.
		part := full
		part.X, part.Y, part.Width, part.Height = 1, 1, 2, 2
		got, _ = Crop(src, part, CropOptions{})
		if !pixelsOf(got).equal(want.sub(1, 1, 2, 2)) {
			t.Errorf("%+v: part differs", o)
		}
		// Turning or mirroring a region keeps the pixels it covers.
		for turns := -1; turns <= 2; turns++ {
			rotated, _ := Crop(src, part.Rotate(turns, size), CropOptions{})
			expect := want.sub(1, 1, 2, 2)
			for range (turns%4 + 4) % 4 {
				expect = expect.rotate()
			}
			if !pixelsOf(rotated).equal(expect) {
				t.Errorf("%+v: rotated %d turns differs", o, turns)
			}
		}
		for _, horizontal := range []bool{true, false} {
			flipped, _ := Crop(src, part.Flip(horizontal, size), CropOptions{})
			if !pixelsOf(flipped).equal(want.sub(1, 1, 2, 2).mirror(horizontal)) {
				t.Errorf("%+v: flipped (horizontal %v) differs", o, horizontal)
			}
		}
	}
}

func TestRegionMapping(t *testing.T) {
	size := stdimage.Pt(40, 30)
	for _, o := range orientations() {
		r := Region{X: 3, Y: 5, Width: 7, Height: 11, Rotation: o.rotation, FlipX: o.flipX, FlipY: o.flipY}
		for _, p := range [][2]float64{{0, 0}, {1.5, 2.25}, {29, 3}, {12, 17}} {
			x, y := r.ToSource(p[0], p[1], size)
			if u, v := r.FromSource(x, y, size); math.Abs(u-p[0]) > 1e-9 || math.Abs(v-p[1]) > 1e-9 {
				t.Errorf("%+v: %v -> (%v, %v) -> (%v, %v)", o, p, x, y, u, v)
			}
		}
		sr := r.SourceRect(size)
		if sr.Width*sr.Height != 77 || sr.X < 0 || sr.Y < 0 || sr.X+sr.Width > 40 || sr.Y+sr.Height > 30 {
			t.Errorf("%+v: SourceRect = %+v", o, sr)
		}
		// The rotated region's source rectangle is the same pixels.
		for turns := -2; turns <= 5; turns++ {
			if got := r.Rotate(turns, size).SourceRect(size); got != sr {
				t.Errorf("%+v: Rotate(%d).SourceRect = %+v, want %+v", o, turns, got, sr)
			}
		}
		if got := r.Flip(true, size).SourceRect(size); got != sr {
			t.Errorf("%+v: Flip.SourceRect = %+v, want %+v", o, got, sr)
		}
	}
	tests := []struct {
		r    Region
		x, y float64
		want [2]float64
	}{
		{Region{}, 1, 2, [2]float64{1, 2}},
		{Region{Rotation: 90}, 0, 0, [2]float64{0, 30}}, // the top left shows the source's bottom left
		{Region{Rotation: 180}, 0, 0, [2]float64{40, 30}},
		{Region{Rotation: 270}, 0, 0, [2]float64{40, 0}},
		{Region{FlipX: true}, 0, 0, [2]float64{40, 0}},
		{Region{Rotation: 90, FlipY: true}, 0, 0, [2]float64{40, 30}},
	}
	for _, tt := range tests {
		if x, y := tt.r.ToSource(tt.x, tt.y, size); x != tt.want[0] || y != tt.want[1] {
			t.Errorf("%+v.ToSource(%v, %v) = (%v, %v), want %v", tt.r, tt.x, tt.y, x, y, tt.want)
		}
	}
	if got := OrientedSize(size, 270); got != stdimage.Pt(30, 40) {
		t.Errorf("OrientedSize = %v", got)
	}
	if got := OrientedSize(size, -180); got != size {
		t.Errorf("OrientedSize = %v", got)
	}
}

func TestRegionMoves(t *testing.T) {
	size := stdimage.Pt(400, 300)
	tests := []struct {
		name string
		got  Region
		want Region
	}{
		{"fit square", Fit(size, 1, Region{}), Region{X: 50, Width: 300, Height: 300}},
		{"fit wide", Fit(size, 4, Region{}), Region{Y: 100, Width: 400, Height: 100}},
		{"fit rotated", Fit(size, 1, Region{Rotation: 90, FlipX: true}), Region{Y: 50, Width: 300, Height: 300, Rotation: 90, FlipX: true}},
		{"fit whole", Fit(size, 0, Region{}), Region{Width: 400, Height: 300}},
		{"clamp move", Region{X: -10, Y: 280, Width: 100, Height: 50}.Clamp(size, false), Region{X: 0, Y: 250, Width: 100, Height: 50}},
		{"clamp shrink", Region{X: 10, Y: 10, Width: 500, Height: 100}.Clamp(size, false), Region{X: 0, Y: 10, Width: 400, Height: 100}},
		{"clamp aspect", Region{X: -50, Y: 100, Width: 500, Height: 100}.Clamp(size, true), Region{X: 0, Y: 110, Width: 400, Height: 80}},
		{"clamp rotated", Region{X: 250, Y: 0, Width: 100, Height: 100, Rotation: 270}.Clamp(size, false), Region{X: 200, Width: 100, Height: 100, Rotation: 270}},
		{"aspect", Region{X: 100, Y: 100, Width: 200, Height: 50}.WithAspect(1, size), Region{X: 150, Y: 75, Width: 100, Height: 100}},
		{"aspect clamped", Region{X: 0, Y: 0, Width: 400, Height: 300}.WithAspect(2, size), Region{X: 0, Y: 50, Width: 400, Height: 200}},
		{"rotate", Region{X: 10, Y: 20, Width: 30, Height: 40}.Rotate(1, size), Region{X: 240, Y: 10, Width: 40, Height: 30, Rotation: 90}},
		{"rotate back", Region{X: 10, Y: 20, Width: 30, Height: 40}.Rotate(1, size).Rotate(-1, size), Region{X: 10, Y: 20, Width: 30, Height: 40}},
		{"rotate flips", Region{Width: 1, Height: 1, FlipX: true}.Rotate(1, size), Region{X: 299, Width: 1, Height: 1, Rotation: 90, FlipY: true}},
		{"flip", Region{X: 10, Y: 20, Width: 30, Height: 40}.Flip(true, size), Region{X: 360, Y: 20, Width: 30, Height: 40, FlipX: true}},
		{"flip vertical", Region{X: 10, Y: 20, Width: 30, Height: 40}.Flip(false, size), Region{X: 10, Y: 240, Width: 30, Height: 40, FlipY: true}},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %+v, want %+v", tt.name, tt.got, tt.want)
		}
	}
}

func TestCropScaling(t *testing.T) {
	// 2×2 blocks of one color shrink to one pixel each.
	src := stdimage.NewNRGBA(stdimage.Rect(0, 0, 4, 4))
	colors := []stdcolor.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {255, 255, 255, 255}}
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, colors[(y/2)*2+x/2])
		}
	}
	got, err := Crop(src, Region{Width: 4, Height: 4}, CropOptions{Width: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != stdimage.Rect(0, 0, 2, 2) {
		t.Fatalf("bounds = %v", got.Bounds())
	}
	for i, c := range colors {
		if p := got.RGBAAt(i%2, i/2); p != stdcolor.RGBA(c) {
			t.Errorf("pixel %d = %v, want %v", i, p, c)
		}
	}
	// A checkerboard averages to gray.
	checker := stdimage.NewGray(stdimage.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			if (x+y)%2 == 0 {
				checker.SetGray(x, y, stdcolor.Gray{Y: 255})
			}
		}
	}
	got, _ = Crop(checker, Region{Width: 4, Height: 4}, CropOptions{Width: 1, Height: 1})
	if p := got.RGBAAt(0, 0); p.R < 127 || p.R > 128 || p.A != 255 {
		t.Errorf("checker = %v", p)
	}
	// One pixel enlarges to a flat block, and a gradient keeps its ends.
	got, _ = Crop(src, Region{X: 0, Y: 0, Width: 1, Height: 1}, CropOptions{Width: 4, Height: 4})
	for y := range 4 {
		for x := range 4 {
			if p := got.RGBAAt(x, y); p != (stdcolor.RGBA{255, 0, 0, 255}) {
				t.Fatalf("enlarged (%d, %d) = %v", x, y, p)
			}
		}
	}
	ramp := stdimage.NewGray(stdimage.Rect(0, 0, 2, 1))
	ramp.SetGray(1, 0, stdcolor.Gray{Y: 200})
	got, _ = Crop(ramp, Region{Width: 2, Height: 1}, CropOptions{Width: 4})
	var row []uint8
	for x := range 4 {
		row = append(row, got.RGBAAt(x, 0).R)
	}
	if row[0] != 0 || row[1] != 50 || row[2] != 150 || row[3] != 200 {
		t.Errorf("enlarged ramp = %v", row)
	}
	// A region larger than the image is transparent past its edges.
	got, _ = Crop(src, Region{X: -2, Y: 0, Width: 4, Height: 4}, CropOptions{})
	if p := got.RGBAAt(0, 0); p.A != 0 {
		t.Errorf("outside = %v", p)
	}
	if p := got.RGBAAt(2, 0); p != (stdcolor.RGBA{255, 0, 0, 255}) {
		t.Errorf("inside = %v", p)
	}
	got, _ = Crop(src, Region{X: 3.5, Y: 0, Width: 1, Height: 1}, CropOptions{Width: 1, Height: 1})
	if p := got.RGBAAt(0, 0); p.A != 255 {
		t.Errorf("half outside, enlarged = %v", p)
	}
	got, _ = Crop(src, Region{X: 3, Y: 0, Width: 2, Height: 2}, CropOptions{Width: 1})
	if p := got.RGBAAt(0, 0); p.A < 127 || p.A > 128 {
		t.Errorf("half outside, shrunk = %v", p)
	}
	got, _ = Crop(src, Region{X: 10, Y: 10, Width: 2, Height: 2}, CropOptions{})
	if p := got.RGBAAt(1, 1); p.A != 0 || got.Bounds().Dx() != 2 {
		t.Errorf("all outside = %v %v", p, got.Bounds())
	}
}

func TestOutputSize(t *testing.T) {
	r := Region{Width: 300.4, Height: 200}
	tests := []struct {
		opts CropOptions
		want stdimage.Point
	}{
		{CropOptions{}, stdimage.Pt(300, 200)},
		{CropOptions{Width: 150}, stdimage.Pt(150, 100)},
		{CropOptions{Height: 50}, stdimage.Pt(75, 50)},
		{CropOptions{Width: 64, Height: 64}, stdimage.Pt(64, 64)},
		{CropOptions{Width: 1000, Height: -1}, stdimage.Pt(1000, 666)},
	}
	for _, tt := range tests {
		if got := tt.opts.OutputSize(r); got != tt.want {
			t.Errorf("OutputSize(%+v) = %v, want %v", tt.opts, got, tt.want)
		}
	}
	if got := (CropOptions{}).OutputSize(Region{Width: 0.2, Height: 0.2}); got != stdimage.Pt(1, 1) {
		t.Errorf("tiny = %v", got)
	}
}

func TestCropImage(t *testing.T) {
	src := stdimage.NewNRGBA(stdimage.Rect(0, 0, 20, 20))
	for i := range src.Pix {
		src.Pix[i] = 255
	}
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i+1], src.Pix[i+2] = 0, 0 // red
	}
	region := Region{Width: 20, Height: 20, Rotation: 90}
	data, err := CropImage(src, region, CropOptions{Width: 10, Height: 10, Shape: Circle})
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != stdimage.Rect(0, 0, 10, 10) {
		t.Fatalf("png bounds = %v", img.Bounds())
	}
	at := func(img stdimage.Image, x, y int) stdcolor.NRGBA {
		return stdcolor.NRGBAModel.Convert(img.At(x, y)).(stdcolor.NRGBA)
	}
	if c := at(img, 0, 0); c.A != 0 {
		t.Errorf("png corner = %v, want transparent", c)
	}
	if c := at(img, 5, 5); c != (stdcolor.NRGBA{255, 0, 0, 255}) {
		t.Errorf("png center = %v", c)
	}
	if c := at(img, 0, 5); c.A == 0 || c.A == 255 {
		t.Errorf("png edge = %v, want partly covered", c)
	}

	// JPEG has no alpha: the corners take the background.
	var w bytes.Buffer
	err = WriteCrop(&w, src, region, CropOptions{Width: 10, Height: 10, Shape: Circle, Format: JPEG, Quality: 100,
		Background: stdcolor.NRGBA{0, 0, 255, 255}})
	if err != nil {
		t.Fatal(err)
	}
	img, err = jpeg.Decode(&w)
	if err != nil {
		t.Fatal(err)
	}
	if c := at(img, 0, 0); c.B < 200 || c.R > 60 || c.A != 255 {
		t.Errorf("jpeg corner = %v, want the background", c)
	}
	if c := at(img, 5, 5); c.R < 200 || c.B > 60 {
		t.Errorf("jpeg center = %v", c)
	}
	data, _ = CropImage(src, region, CropOptions{Width: 16, Shape: Circle, Format: JPEG})
	img, _ = jpeg.Decode(bytes.NewReader(data))
	if c := at(img, 0, 0); c.G < 200 {
		t.Errorf("jpeg default background = %v, want white", c)
	}
}

func TestCropErrors(t *testing.T) {
	src := grid(4, 4)
	for _, r := range []Region{
		{Width: 0, Height: 2},
		{Width: 2, Height: -1},
		{Width: 2, Height: 2, Rotation: 45},
		{X: math.NaN(), Width: 2, Height: 2},
		{Width: math.Inf(1), Height: 2},
	} {
		if _, err := CropImage(src, r, CropOptions{}); !errors.Is(err, ErrRegion) {
			t.Errorf("CropImage(%+v) err = %v, want ErrRegion", r, err)
		}
	}
	if _, err := Crop(stdimage.NewRGBA(stdimage.Rectangle{}), Region{Width: 1, Height: 1}, CropOptions{}); !errors.Is(err, ErrRegion) {
		t.Errorf("empty source err = %v", err)
	}
	if _, err := CropImage(src, Region{Width: 1, Height: 1}, CropOptions{Format: 7}); err == nil {
		t.Error("unknown format: no error")
	}
}
