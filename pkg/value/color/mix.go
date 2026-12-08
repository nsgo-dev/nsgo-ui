package color

import "math"

// HueMethod is how MixColor goes around the hue circle.
type HueMethod int

const (
	// Shorter takes the shorter arc between the hues, the default.
	Shorter HueMethod = iota
	// Longer takes the longer arc.
	Longer
	// Increasing goes up from the first hue, through 360 if needed.
	Increasing
	// Decreasing goes down from the first hue, through 0 if needed.
	Decreasing
)

// MixOptions tunes MixColor.
type MixOptions struct {
	// Space is the space to mix in; "" is Oklab.
	Space Space
	// Hue is how hues are mixed in a space with one.
	Hue HueMethod
}

// MixColor returns a and b mixed in opts.Space, amount of the way from a to
// b: 0 is a and 1 is b, both converted to the space. Channels mix with
// premultiplied alpha. A channel missing from one color takes the other
// color's value, so a gray mixed in a hue space keeps the other color's hue;
// a missing channel of a or b also stands for the matching channel of the
// mixing space (red for X, lightness for lightness, hue for hue, and so
// on). The result is in opts.Space.
func MixColor(a, b Color, amount float64, opts MixOptions) Color {
	space := opts.Space
	if space == "" {
		space = OKLab
	}
	amount = clamp01(amount)
	x, y := carried(a, space), carried(b, space)
	hue := hueIndex(space)
	for i := range 3 {
		switch {
		case math.IsNaN(x.C[i]):
			x.C[i] = y.C[i]
		case math.IsNaN(y.C[i]):
			y.C[i] = x.C[i]
		}
	}
	switch {
	case math.IsNaN(x.Alpha):
		x.Alpha = y.Alpha
	case math.IsNaN(y.Alpha):
		y.Alpha = x.Alpha
	}
	alpha := lerp(x.Alpha, y.Alpha, amount)
	ax, ay := x.Alpha, y.Alpha
	if math.IsNaN(alpha) {
		ax, ay = 1, 1
	}
	out := Color{Space: space, Alpha: alpha}
	for i := range 3 {
		if math.IsNaN(x.C[i]) {
			out.C[i] = math.NaN()
			continue
		}
		if i == hue {
			h1, h2 := fixHues(normHue(x.C[i]), normHue(y.C[i]), opts.Hue)
			out.C[i] = normHue(lerp(h1, h2, amount))
			continue
		}
		v := lerp(x.C[i]*ax, y.C[i]*ay, amount)
		if a := lerp(ax, ay, amount); a != 0 {
			v /= a
		}
		out.C[i] = v
	}
	return out
}

func lerp(a, b, t float64) float64 { return a + (b-a)*t }

func fixHues(h1, h2 float64, m HueMethod) (float64, float64) {
	d := h2 - h1
	switch m {
	case Longer:
		if d > 0 && d < 180 {
			h1 += 360
		} else if d > -180 && d <= 0 {
			h2 += 360
		}
	case Increasing:
		if d < 0 {
			h2 += 360
		}
	case Decreasing:
		if d > 0 {
			h1 += 360
		}
	default:
		if d > 180 {
			h1 += 360
		} else if d < -180 {
			h2 += 360
		}
	}
	return h1, h2
}

// kind groups the analogous channels of spaces, whose missing values carry
// over between spaces.
type kind int

const (
	kindOther kind = iota
	kindRed
	kindGreen
	kindBlue
	kindLightness
	kindColorfulness
	kindHue
	kindA
	kindB
)

func kinds(s Space) [3]kind {
	switch s {
	case SRGB, SRGBLinear, DisplayP3, XYZD65, XYZD50:
		return [3]kind{kindRed, kindGreen, kindBlue}
	case HSL:
		return [3]kind{kindHue, kindColorfulness, kindLightness}
	case HWB, HSV:
		return [3]kind{kindHue, kindOther, kindOther}
	case Lab, OKLab:
		return [3]kind{kindLightness, kindA, kindB}
	case LCH, OKLCH:
		return [3]kind{kindLightness, kindColorfulness, kindHue}
	}
	return [3]kind{}
}

// carried returns c in space with the channels analogous to c's missing ones
// missing too.
func carried(c Color, space Space) Color {
	out := ConvertColor(c, space)
	if c.Space == space {
		return out
	}
	from, to := kinds(c.Space), kinds(space)
	for i, v := range c.C {
		if !math.IsNaN(v) || from[i] == kindOther {
			continue
		}
		for j, k := range to {
			if k == from[i] {
				out.C[j] = math.NaN()
			}
		}
	}
	return out
}

// ContrastRatio returns the WCAG 2 contrast ratio of a and b, from 1 (the
// same luminance) to 21 (black and white), the same either way round. It
// reads both colors clipped to sRGB and ignores alpha: blend translucent
// colors onto their background first.
func ContrastRatio(a, b Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c Color) float64 {
	rgb := known(ConvertColor(c, SRGB).C)
	for i := range rgb {
		rgb[i] = toLinear(clamp01(rgb[i]))
	}
	return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
}

// ColorDistance returns the distance between a and b in Oklab (ΔEOK),
// ignoring alpha: about 0.02 is just noticeable, and black to white is 1.
func ColorDistance(a, b Color) float64 {
	x, y := known(ConvertColor(a, OKLab).C), known(ConvertColor(b, OKLab).C)
	return math.Sqrt((x[0]-y[0])*(x[0]-y[0]) + (x[1]-y[1])*(x[1]-y[1]) + (x[2]-y[2])*(x[2]-y[2]))
}
