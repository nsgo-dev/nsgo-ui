package color

import (
	"fmt"
	"math"
)

type vec = [3]float64
type mat = [3][3]float64

// A hue is missing when its color's chroma is below these, in each space's
// units: rounding leaves grays a trace of chroma.
const (
	achromaticPercent = 1e-3 // HSL and HSV saturation, HWB whiteness + blackness
	achromaticLCH     = 1e-3
	achromaticOKLCH   = 1e-5
)

// step converts between a space and the space it is defined from.
type step struct {
	parent     Space
	toParent   func(vec) vec
	fromParent func(vec) vec
}

// steps define every space from a parent; XYZ D65 is the root.
var steps map[Space]step

var (
	whiteD65 = whitePoint(0.3127, 0.3290)
	whiteD50 = whitePoint(0.3457, 0.3585)

	srgbToXYZ, xyzToSRGB = rgbMatrix([3][2]float64{{0.64, 0.33}, {0.30, 0.60}, {0.15, 0.06}}, whiteD65)
	p3ToXYZ, xyzToP3     = rgbMatrix([3][2]float64{{0.680, 0.320}, {0.265, 0.690}, {0.150, 0.060}}, whiteD65)
	d65ToD50, d50ToD65   = bradford(whiteD65, whiteD50)

	xyzToLMS = mat{
		{0.8190224379967030, 0.3619062600528904, -0.1288737815209879},
		{0.0329836539323885, 0.9292868615863434, 0.0361446663506424},
		{0.0481771893596242, 0.2642395317527308, 0.6335478284694309},
	}
	lmsToOKLab = mat{
		{0.2104542683093140, 0.7936177747023054, -0.0040720430116193},
		{1.9779985324311684, -2.4285922420485799, 0.4505937096174110},
		{0.0259040424655478, 0.7827717124575296, -0.8086757549230774},
	}
	lmsToXYZ   = invert(xyzToLMS)
	oklabToLMS = invert(lmsToOKLab)
)

func init() {
	steps = map[Space]step{
		SRGBLinear: {XYZD65, func(v vec) vec { return mul(srgbToXYZ, v) }, func(v vec) vec { return mul(xyzToSRGB, v) }},
		SRGB:       {SRGBLinear, mapVec(toLinear), mapVec(fromLinear)},
		DisplayP3: {XYZD65,
			func(v vec) vec { return mul(p3ToXYZ, mapVec(toLinear)(v)) },
			func(v vec) vec { return mapVec(fromLinear)(mul(xyzToP3, v)) }},
		HSL:    {SRGB, hslToSRGB, srgbToHSL},
		HSV:    {SRGB, hsvToSRGB, srgbToHSV},
		HWB:    {HSV, hwbToHSV, hsvToHWB},
		XYZD50: {XYZD65, func(v vec) vec { return mul(d50ToD65, v) }, func(v vec) vec { return mul(d65ToD50, v) }},
		Lab:    {XYZD50, labToXYZ, xyzToLab},
		LCH:    {Lab, polarToRect, func(v vec) vec { return rectToPolar(v, achromaticLCH) }},
		OKLab:  {XYZD65, oklabToXYZ, xyzToOKLab},
		OKLCH:  {OKLab, polarToRect, func(v vec) vec { return rectToPolar(v, achromaticOKLCH) }},
	}
}

// ConvertColor returns c in space to, keeping its alpha. Missing channels
// read as 0, except that converting to c's own space returns c unchanged;
// a converted color without a hue has a missing hue. Colors outside a
// space's gamut keep their out-of-range channels: map them with ToGamut.
// It panics if either space is unknown.
func ConvertColor(c Color, to Space) Color {
	if !c.Space.Valid() {
		panic(fmt.Sprintf("color: unknown space %q", c.Space))
	}
	if !to.Valid() {
		panic(fmt.Sprintf("color: unknown space %q", to))
	}
	if c.Space == to {
		return c
	}
	up, down := path(c.Space, to)
	v := c.C
	for _, s := range up {
		v = steps[s].toParent(known(v))
	}
	for i := len(down) - 1; i >= 0; i-- {
		v = steps[down[i]].fromParent(known(v))
	}
	return Color{Space: to, C: v, Alpha: c.Alpha}
}

// path returns the spaces to leave upward from from, and those to enter
// downward to reach to, through their nearest common ancestor.
func path(from, to Space) (up, down []Space) {
	depth := map[Space]int{}
	for s, d := to, 0; ; d++ {
		depth[s] = d
		st, ok := steps[s]
		if !ok {
			break
		}
		s = st.parent
	}
	s := from
	for {
		if d, ok := depth[s]; ok {
			for t := to; len(down) < d; t = steps[t].parent {
				down = append(down, t)
			}
			return up, down
		}
		up = append(up, s)
		s = steps[s].parent
	}
}

// known reads missing channels as 0.
func known(v vec) vec {
	for i := range v {
		if math.IsNaN(v[i]) {
			v[i] = 0
		}
	}
	return v
}

func mapVec(f func(float64) float64) func(vec) vec {
	return func(v vec) vec { return vec{f(v[0]), f(v[1]), f(v[2])} }
}

// toLinear is the sRGB transfer function, extended to negative values by
// symmetry.
func toLinear(v float64) float64 {
	a := math.Abs(v)
	if a <= 0.04045 {
		return v / 12.92
	}
	return math.Copysign(math.Pow((a+0.055)/1.055, 2.4), v)
}

func fromLinear(v float64) float64 {
	a := math.Abs(v)
	if a <= 0.0031308 {
		return v * 12.92
	}
	return math.Copysign(1.055*math.Pow(a, 1/2.4)-0.055, v)
}

func normHue(h float64) float64 {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	if h >= 360 { // -tiny + 360 rounds to 360
		h = 0
	}
	return h
}

// rgbHue returns the hue in degrees of an RGB color with max and min
// channels mx and mn, NaN for a gray.
func rgbHue(r, g, b, mx, mn float64) float64 {
	d := mx - mn
	if d == 0 {
		return math.NaN()
	}
	var h float64
	switch mx {
	case r:
		h = (g - b) / d
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return normHue(h * 60)
}

func srgbToHSL(v vec) vec {
	r, g, b := v[0], v[1], v[2]
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l := (mx + mn) / 2
	h := rgbHue(r, g, b, mx, mn)
	s := 0.0
	if m := math.Min(l, 1-l); math.Abs(m) > 1e-9 {
		s = (mx - l) / m
	}
	if s < 0 { // out of gamut colors can come out with negative saturation
		h, s = normHue(h+180), -s
	}
	if s*100 < achromaticPercent {
		h = math.NaN()
	}
	return vec{h, s * 100, l * 100}
}

func hslToSRGB(v vec) vec {
	h, s, l := normHue(v[0]), v[1]/100, v[2]/100
	a := s * math.Min(l, 1-l)
	f := func(n float64) float64 {
		k := math.Mod(n+h/30, 12)
		return l - a*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))
	}
	return vec{f(0), f(8), f(4)}
}

func srgbToHSV(v vec) vec {
	r, g, b := v[0], v[1], v[2]
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	h := rgbHue(r, g, b, mx, mn)
	s := 0.0
	if mx > 1e-9 {
		s = (mx - mn) / mx
	}
	if s*100 < achromaticPercent {
		h = math.NaN()
	}
	return vec{h, s * 100, mx * 100}
}

func hsvToSRGB(v vec) vec {
	h, s, val := normHue(v[0]), v[1]/100, v[2]/100
	f := func(n float64) float64 {
		k := math.Mod(n+h/60, 6)
		return val - val*s*math.Max(0, math.Min(math.Min(k, 4-k), 1))
	}
	return vec{f(5), f(3), f(1)}
}

func hsvToHWB(v vec) vec {
	h, s, val := v[0], v[1]/100, v[2]/100
	w, b := (1-s)*val, 1-val
	if (w+b)*100 > 100-achromaticPercent {
		h = math.NaN()
	}
	return vec{h, w * 100, b * 100}
}

func hwbToHSV(v vec) vec {
	h, w, b := v[0], v[1]/100, v[2]/100
	if w+b >= 1 {
		return vec{math.NaN(), 0, w / (w + b) * 100}
	}
	val := 1 - b
	s := 0.0
	if val > 0 {
		s = 1 - w/val
	}
	if s*100 < achromaticPercent {
		h = math.NaN()
	}
	return vec{h, s * 100, val * 100}
}

const (
	labEpsilon = 216.0 / 24389
	labKappa   = 24389.0 / 27
)

func xyzToLab(v vec) vec {
	f := func(t float64) float64 {
		if t > labEpsilon {
			return math.Cbrt(t)
		}
		return (labKappa*t + 16) / 116
	}
	fx, fy, fz := f(v[0]/whiteD50[0]), f(v[1]/whiteD50[1]), f(v[2]/whiteD50[2])
	return vec{116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)}
}

func labToXYZ(v vec) vec {
	l, a, b := v[0], v[1], v[2]
	fy := (l + 16) / 116
	fx, fz := a/500+fy, fy-b/200
	cube := func(f float64) float64 {
		if c := f * f * f; c > labEpsilon {
			return c
		}
		return (116*f - 16) / labKappa
	}
	y := l / labKappa
	if l > labKappa*labEpsilon {
		y = fy * fy * fy
	}
	return vec{cube(fx) * whiteD50[0], y * whiteD50[1], cube(fz) * whiteD50[2]}
}

func xyzToOKLab(v vec) vec {
	lms := mul(xyzToLMS, v)
	return mul(lmsToOKLab, mapVec(math.Cbrt)(lms))
}

func oklabToXYZ(v vec) vec {
	lms := mul(oklabToLMS, v)
	return mul(lmsToXYZ, mapVec(func(x float64) float64 { return x * x * x })(lms))
}

func rectToPolar(v vec, achromatic float64) vec {
	c := math.Hypot(v[1], v[2])
	h := math.NaN()
	if c >= achromatic {
		h = normHue(math.Atan2(v[2], v[1]) * 180 / math.Pi)
	}
	return vec{v[0], c, h}
}

func polarToRect(v vec) vec {
	l, c, h := v[0], math.Max(0, v[1]), v[2]*math.Pi/180
	return vec{l, c * math.Cos(h), c * math.Sin(h)}
}

func whitePoint(x, y float64) vec {
	return vec{x / y, 1, (1 - x - y) / y}
}

// rgbMatrix returns the matrices from linear RGB with primaries xy and
// white to XYZ, and back.
func rgbMatrix(xy [3][2]float64, white vec) (toXYZ, fromXYZ mat) {
	var p mat
	for j, c := range xy {
		col := whitePoint(c[0], c[1])
		for i := range 3 {
			p[i][j] = col[i]
		}
	}
	s := mul(invert(p), white)
	for i := range 3 {
		for j := range 3 {
			toXYZ[i][j] = p[i][j] * s[j]
		}
	}
	return toXYZ, invert(toXYZ)
}

// bradford returns the chromatic adaptation matrices from white a to white
// b, and back.
func bradford(a, b vec) (ab, ba mat) {
	m := mat{{0.8951, 0.2664, -0.1614}, {-0.7502, 1.7135, 0.0367}, {0.0389, -0.0685, 1.0296}}
	ca, cb := mul(m, a), mul(m, b)
	var d mat
	for i := range 3 {
		d[i][i] = cb[i] / ca[i]
	}
	ab = mulMat(invert(m), mulMat(d, m))
	return ab, invert(ab)
}

func mul(m mat, v vec) vec {
	return vec{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func mulMat(a, b mat) mat {
	var r mat
	for i := range 3 {
		for j := range 3 {
			for k := range 3 {
				r[i][j] += a[i][k] * b[k][j]
			}
		}
	}
	return r
}

func invert(m mat) mat {
	a, b, c := m[0][0], m[0][1], m[0][2]
	d, e, f := m[1][0], m[1][1], m[1][2]
	g, h, i := m[2][0], m[2][1], m[2][2]
	A, B, C := e*i-f*h, -(d*i - f*g), d*h-e*g
	det := a*A + b*B + c*C
	return mat{
		{A / det, -(b*i - c*h) / det, (b*f - c*e) / det},
		{B / det, (a*i - c*g) / det, -(a*f - c*d) / det},
		{C / det, -(a*h - b*g) / det, (a*e - b*d) / det},
	}
}
