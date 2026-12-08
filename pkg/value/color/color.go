package color

import (
	stdcolor "image/color"
	"math"
)

// Space names a color space. Its value is the name CSS uses for it, except
// HSV, which CSS lacks and FormatColor writes as color(--hsv ...).
type Space string

// The color spaces ConvertColor converts between.
const (
	SRGB       Space = "srgb"
	SRGBLinear Space = "srgb-linear"
	DisplayP3  Space = "display-p3"
	HSL        Space = "hsl"
	HWB        Space = "hwb"
	HSV        Space = "hsv"
	Lab        Space = "lab"
	LCH        Space = "lch"
	OKLab      Space = "oklab"
	OKLCH      Space = "oklch"
	XYZD65     Space = "xyz-d65"
	XYZD50     Space = "xyz-d50"
)

// Spaces returns every space ConvertColor converts between.
func Spaces() []Space {
	return []Space{SRGB, SRGBLinear, DisplayP3, HSL, HWB, HSV, Lab, LCH, OKLab, OKLCH, XYZD65, XYZD50}
}

// Valid reports whether s is one of the spaces Spaces lists.
func (s Space) Valid() bool {
	_, ok := channels[s]
	return ok
}

// Channel describes one channel of a space: its name and the range a picker
// shows. Only hues wrap; other channels may go past the range, such as an
// sRGB channel of a color outside sRGB.
type Channel struct {
	Name     string
	Min, Max float64
	// Hue marks an angle in degrees, which wraps at 360.
	Hue bool
}

var channels = map[Space][3]Channel{
	SRGB:       rgbChannels,
	SRGBLinear: rgbChannels,
	DisplayP3:  rgbChannels,
	HSL:        {hueChannel, {"s", 0, 100, false}, {"l", 0, 100, false}},
	HWB:        {hueChannel, {"w", 0, 100, false}, {"b", 0, 100, false}},
	HSV:        {hueChannel, {"s", 0, 100, false}, {"v", 0, 100, false}},
	Lab:        {{"l", 0, 100, false}, {"a", -125, 125, false}, {"b", -125, 125, false}},
	LCH:        {{"l", 0, 100, false}, {"c", 0, 150, false}, hueChannel},
	OKLab:      {{"l", 0, 1, false}, {"a", -0.4, 0.4, false}, {"b", -0.4, 0.4, false}},
	OKLCH:      {{"l", 0, 1, false}, {"c", 0, 0.4, false}, hueChannel},
	XYZD65:     xyzChannels,
	XYZD50:     xyzChannels,
}

var (
	hueChannel  = Channel{"h", 0, 360, true}
	rgbChannels = [3]Channel{{"r", 0, 1, false}, {"g", 0, 1, false}, {"b", 0, 1, false}}
	xyzChannels = [3]Channel{{"x", 0, 1, false}, {"y", 0, 1, false}, {"z", 0, 1, false}}
)

// Channels returns the three channels of s, or nil for an unknown space.
func Channels(s Space) []Channel {
	ch, ok := channels[s]
	if !ok {
		return nil
	}
	return ch[:]
}

// hueIndex returns the index of the hue channel of s, or -1.
func hueIndex(s Space) int {
	switch s {
	case HSL, HWB, HSV:
		return 0
	case LCH, OKLCH:
		return 2
	}
	return -1
}

// Color is a color in a space: three channels in the space's units (see
// Channels) and an alpha from 0 to 1. A NaN channel or alpha is missing
// ("none"). The zero Color is transparent; New gives an opaque one.
type Color struct {
	Space Space
	C     [3]float64
	Alpha float64
}

// New returns an opaque color of space with channels c0, c1 and c2.
func New(space Space, c0, c1, c2 float64) Color {
	return Color{Space: space, C: [3]float64{c0, c1, c2}, Alpha: 1}
}

// None returns the missing ("none") channel value, a NaN.
func None() float64 { return math.NaN() }

// IsNone reports whether v is a missing ("none") channel value.
func IsNone(v float64) bool { return math.IsNaN(v) }

// WithAlpha returns c with alpha a.
func (c Color) WithAlpha(a float64) Color {
	c.Alpha = a
	return c
}

// String writes c the way FormatColor does with no options.
func (c Color) String() string { return FormatColor(c, FormatOptions{}) }

// RGBA implements image/color.Color: c mapped into sRGB (see ToGamut) as
// alpha-premultiplied 16-bit channels. A missing alpha is opaque.
func (c Color) RGBA() (r, g, b, a uint32) {
	return c.nrgba64().RGBA()
}

func (c Color) nrgba64() stdcolor.NRGBA64 {
	s := ToGamut(c, SRGB)
	q := func(v float64) uint16 {
		if math.IsNaN(v) {
			v = 0
		}
		return uint16(math.Round(clamp01(v) * 0xffff))
	}
	alpha := c.Alpha
	if math.IsNaN(alpha) {
		alpha = 1
	}
	return stdcolor.NRGBA64{R: q(s.C[0]), G: q(s.C[1]), B: q(s.C[2]), A: q(alpha)}
}

// FromImageColor returns an image/color.Color as an sRGB Color.
// Transparent colors, whose channels premultiplied alpha erased, come back
// as transparent black.
func FromImageColor(c stdcolor.Color) Color {
	n := stdcolor.NRGBA64Model.Convert(c).(stdcolor.NRGBA64)
	return Color{Space: SRGB, C: [3]float64{float64(n.R) / 0xffff, float64(n.G) / 0xffff, float64(n.B) / 0xffff}, Alpha: float64(n.A) / 0xffff}
}

func clamp01(v float64) float64 {
	return math.Min(1, math.Max(0, v))
}
