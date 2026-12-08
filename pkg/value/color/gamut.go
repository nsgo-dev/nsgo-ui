package color

import "math"

// gamutEpsilon is how far past 0 or 1 an RGB channel may lie and still count
// as in gamut, covering rounding in conversions.
const gamutEpsilon = 1e-5

// gamutOf returns the RGB space bounding space, or "" when it has no
// bounds.
func gamutOf(space Space) Space {
	switch space {
	case SRGB, HSL, HWB, HSV:
		return SRGB
	case SRGBLinear, DisplayP3:
		return space
	}
	return ""
}

// IsInGamut reports whether c is inside the gamut of space, within rounding:
// sRGB for SRGB, HSL, HWB and HSV, and linear sRGB or Display P3 for those.
// Lab, LCH, Oklab, Oklch and XYZ have no bounds, so every color is in them.
// Missing channels read as 0.
func IsInGamut(c Color, space Space) bool {
	g := gamutOf(space)
	if g == "" {
		return true
	}
	return inRGB(ConvertColor(c, g).C)
}

func inRGB(v vec) bool {
	for _, x := range v {
		if x < -gamutEpsilon || x > 1+gamutEpsilon {
			return false
		}
	}
	return true
}

// ToGamut returns c converted to space and mapped into its gamut (see
// IsInGamut). An out of gamut color keeps its Oklch lightness and hue and
// loses chroma until clipping it to the gamut changes it less than a
// just-noticeable difference (0.02 in Oklab), so it shifts as little as it
// can be seen to. Lightness at or past white or black maps to white or
// black. For spaces without bounds it is ConvertColor.
func ToGamut(c Color, space Space) Color {
	g := gamutOf(space)
	if g == "" {
		return ConvertColor(c, space)
	}
	out := func(rgb vec) Color {
		return ConvertColor(Color{Space: g, C: rgb, Alpha: c.Alpha}, space)
	}
	lch := ConvertColor(c, OKLCH)
	l := lch.C[0]
	if math.IsNaN(l) {
		l = 0
	}
	switch {
	case l >= 1:
		return out(vec{1, 1, 1})
	case l <= 0:
		return out(vec{0, 0, 0})
	}
	if rgb := ConvertColor(c, g).C; inRGB(known(rgb)) {
		return ConvertColor(c, space)
	}

	const jnd, epsilon = 0.02, 0.0001
	current := lch
	current.C = known(current.C)
	clip := func(x Color) (vec, float64) {
		rgb := ConvertColor(x, g).C
		for i := range rgb {
			rgb[i] = clamp01(rgb[i])
		}
		return rgb, ColorDistance(Color{Space: g, C: rgb, Alpha: 1}, x)
	}
	clipped, e := clip(current)
	if e < jnd {
		return out(clipped)
	}
	lo, hi, loInGamut := 0.0, current.C[1], true
	for hi-lo > epsilon {
		current.C[1] = (lo + hi) / 2
		if loInGamut && inRGB(ConvertColor(current, g).C) {
			lo = current.C[1]
			continue
		}
		clipped, e = clip(current)
		if e < jnd {
			if jnd-e < epsilon {
				break
			}
			loInGamut = false
			lo = current.C[1]
		} else {
			hi = current.C[1]
		}
	}
	return out(clipped)
}
