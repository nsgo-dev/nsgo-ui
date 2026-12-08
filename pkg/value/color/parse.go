package color

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ErrSyntax is the error ParseColor wraps for text it cannot read.
var ErrSyntax = errors.New("color: invalid color")

// ParseColor reads a CSS color: #rgb, #rgba, #rrggbb and #rrggbbaa, the
// named colors and transparent; rgb(), rgba(), hsl(), hsla() and hwb(); lab(),
// lch(), oklab() and oklch(); and color() in srgb, srgb-linear, display-p3,
// xyz (D65), xyz-d65 and xyz-d50, plus color(--hsv h s v), the form
// FormatColor writes HSV in. Case and spacing do not matter.
//
// Channels are numbers, percentages or none, a slash leads the alpha, and
// hues are numbers of degrees or angles in deg, rad, grad or turn. rgb(),
// rgba(), hsl() and hsla() also take the legacy comma syntax, with no none
// and, in rgb(), all percentages or all numbers. The color keeps the space
// of its syntax: hex colors, names and rgb() come back as SRGB, with
// channels from 0 to 1. Like CSS, it clamps rgb() channels to the gamut,
// lightness to its range, chroma and saturation to 0 or more and alpha to 0
// through 1, and wraps hues into [0, 360).
func ParseColor(s string) (Color, error) {
	in := strings.ToLower(strings.TrimSpace(s))
	c, ok := parse(in)
	if !ok {
		return Color{}, fmt.Errorf("%w: %q", ErrSyntax, s)
	}
	return c, nil
}

func parse(s string) (Color, bool) {
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		return parseHex(hex)
	}
	if s == "transparent" {
		return Color{Space: SRGB}, true
	}
	if v, ok := named[s]; ok {
		return rgb24(v), true
	}
	name, rest, ok := strings.Cut(s, "(")
	if !ok || !strings.HasSuffix(rest, ")") {
		return Color{}, false
	}
	args := strings.TrimSuffix(rest, ")")
	switch strings.TrimSpace(name) {
	case "rgb", "rgba":
		return parseRGB(args)
	case "hsl", "hsla":
		return parseHSL(args)
	case "hwb":
		return parseModern(args, HWB, [3]scale{hue, pct100, pct100})
	case "lab":
		return parseModern(args, Lab, [3]scale{lightness100, {125, 0, false}, {125, 0, false}})
	case "lch":
		return parseModern(args, LCH, [3]scale{lightness100, {150, 0, true}, hue})
	case "oklab":
		return parseModern(args, OKLab, [3]scale{lightness1, {0.4, 0, false}, {0.4, 0, false}})
	case "oklch":
		return parseModern(args, OKLCH, [3]scale{lightness1, {0.4, 0, true}, hue})
	case "color":
		return parseColorFunc(args)
	}
	return Color{}, false
}

func rgb24(v uint32) Color {
	return New(SRGB, float64(v>>16&0xff)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255)
}

func parseHex(h string) (Color, bool) {
	switch len(h) {
	case 3, 4:
		var b strings.Builder
		for _, r := range h {
			b.WriteRune(r)
			b.WriteRune(r)
		}
		h = b.String()
	case 6, 8:
	default:
		return Color{}, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return Color{}, false
	}
	if len(h) == 6 {
		return rgb24(uint32(v)), true
	}
	return rgb24(uint32(v >> 8)).WithAlpha(float64(v&0xff) / 255), true
}

// scale says how a channel reads: percent is what 100% means, max clamps
// to 0 through percent (a lightness), positive clamps to 0 or more, and a
// hue takes angles.
type scale struct {
	percent  float64
	max      float64
	positive bool
}

var (
	hue          = scale{percent: -1}
	pct100       = scale{100, 0, false}
	lightness100 = scale{100, 100, false}
	lightness1   = scale{1, 1, false}
)

// token is one channel: its value and whether it was a percentage.
type token struct {
	v       float64
	percent bool
	none    bool
}

func readToken(s string, sc scale) (token, bool) {
	if s == "none" {
		return token{v: math.NaN(), none: true}, true
	}
	if sc.percent < 0 { // a hue
		unit := 1.0
		for _, u := range []struct {
			suffix string
			deg    float64
		}{{"grad", 0.9}, {"deg", 1}, {"rad", 180 / math.Pi}, {"turn", 360}} {
			if num, ok := strings.CutSuffix(s, u.suffix); ok {
				s, unit = num, u.deg
				break
			}
		}
		v, ok := number(s)
		return token{v: normHue(v * unit)}, ok
	}
	if num, ok := strings.CutSuffix(s, "%"); ok {
		v, ok := number(num)
		return token{v: v / 100 * sc.percent, percent: true}, ok
	}
	v, ok := number(s)
	return token{v: v}, ok
}

func number(s string) (float64, bool) {
	if s == "" || strings.Trim(s, "0123456789+-.e") != "" {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && !math.IsInf(v, 0)
}

func (sc scale) clamp(v float64) float64 {
	switch {
	case math.IsNaN(v):
	case sc.max > 0:
		v = math.Min(sc.max, math.Max(0, v))
	case sc.positive:
		v = math.Max(0, v)
	}
	return v
}

// split returns the channel words of modern syntax and its alpha word, or
// "" when there is no alpha.
func split(args string) (words []string, alpha string, ok bool) {
	ch, a, slash := strings.Cut(args, "/")
	words = strings.Fields(ch)
	if slash {
		aw := strings.Fields(a)
		if len(aw) != 1 {
			return nil, "", false
		}
		alpha = aw[0]
	}
	return words, alpha, !strings.Contains(args, ",")
}

// legacy returns the comma-separated words of legacy syntax.
func legacy(args string) ([]string, bool) {
	if strings.Contains(args, "/") {
		return nil, false
	}
	words := strings.Split(args, ",")
	for i, w := range words {
		words[i] = strings.TrimSpace(w)
		if words[i] == "" || strings.ContainsAny(words[i], " \t\n") || words[i] == "none" {
			return nil, false
		}
	}
	return words, len(words) == 3 || len(words) == 4
}

func readAlpha(s string) (float64, bool) {
	if s == "" {
		return 1, true
	}
	t, ok := readToken(s, scale{1, 0, false})
	if !ok || t.none {
		return t.v, ok
	}
	return clamp01(t.v), true
}

func parseRGB(args string) (Color, bool) {
	ch := scale{1, 1, false}
	if strings.Contains(args, ",") {
		words, ok := legacy(args)
		if !ok {
			return Color{}, false
		}
		var c Color
		c.Space = SRGB
		percent := strings.HasSuffix(words[0], "%")
		for i := range 3 {
			t, ok := readToken(words[i], scale{percent: 1})
			if !ok || t.percent != percent {
				return Color{}, false
			}
			if !percent {
				t.v /= 255
			}
			c.C[i] = ch.clamp(t.v)
		}
		alpha := ""
		if len(words) == 4 {
			alpha = words[3]
		}
		c.Alpha, ok = readAlpha(alpha)
		return c, ok
	}
	words, alpha, ok := split(args)
	if !ok || len(words) != 3 {
		return Color{}, false
	}
	c := Color{Space: SRGB}
	for i, w := range words {
		t, ok := readToken(w, scale{percent: 1})
		if !ok {
			return Color{}, false
		}
		if !t.percent {
			t.v /= 255
		}
		c.C[i] = ch.clamp(t.v)
	}
	c.Alpha, ok = readAlpha(alpha)
	return c, ok
}

func parseHSL(args string) (Color, bool) {
	scales := [3]scale{hue, {100, 0, true}, pct100}
	if !strings.Contains(args, ",") {
		return parseModern(args, HSL, scales)
	}
	words, ok := legacy(args)
	if !ok {
		return Color{}, false
	}
	c := Color{Space: HSL}
	for i := range 3 {
		t, ok := readToken(words[i], scales[i])
		if !ok || t.percent != (i > 0) {
			return Color{}, false
		}
		c.C[i] = scales[i].clamp(t.v)
	}
	alpha := ""
	if len(words) == 4 {
		alpha = words[3]
	}
	c.Alpha, ok = readAlpha(alpha)
	return c, ok
}

func parseModern(args string, space Space, scales [3]scale) (Color, bool) {
	words, alpha, ok := split(args)
	if !ok || len(words) != 3 {
		return Color{}, false
	}
	return readChannels(space, words, alpha, scales)
}

func readChannels(space Space, words []string, alpha string, scales [3]scale) (Color, bool) {
	c := Color{Space: space}
	for i, w := range words {
		t, ok := readToken(w, scales[i])
		if !ok {
			return Color{}, false
		}
		c.C[i] = scales[i].clamp(t.v)
	}
	var ok bool
	c.Alpha, ok = readAlpha(alpha)
	return c, ok
}

func parseColorFunc(args string) (Color, bool) {
	words, alpha, ok := split(args)
	if !ok || len(words) != 4 {
		return Color{}, false
	}
	unit := scale{1, 0, false}
	scales := [3]scale{unit, unit, unit}
	var space Space
	switch words[0] {
	case "srgb", "srgb-linear", "display-p3", "xyz-d65", "xyz-d50":
		space = Space(words[0])
	case "xyz":
		space = XYZD65
	case "--hsv":
		space, scales = HSV, [3]scale{hue, {100, 0, true}, pct100}
	default:
		return Color{}, false
	}
	return readChannels(space, words[1:], alpha, scales)
}
