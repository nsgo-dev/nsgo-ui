package color

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// FormatOptions tunes FormatColor.
type FormatOptions struct {
	// Precision is the significant digits of each channel, counting from the
	// first digit after a value's integer part (all of which are kept), so
	// 5 writes 255, 359.12 and 0.62796. 0 is 5; a negative precision
	// writes every digit a value needs to read back exactly.
	Precision int
	// Hex writes #rrggbb, or #rrggbbaa when the alpha is below 1, mapping
	// colors outside sRGB into it first (see ToGamut).
	Hex bool
	// Legacy writes sRGB and HSL colors in the comma syntax, rgb(r, g, b)
	// or rgba(r, g, b, a). Missing channels are written as 0, which the
	// syntax lacks a word for.
	Legacy bool
}

// FormatColor writes c as CSS color text in its own space, which
// ParseColor reads back: rgb() for SRGB (channels 0 to 255), hsl(), hwb(),
// lab(), lch(), oklab() and oklch(), color() for linear sRGB, Display P3 and
// XYZ, and color(--hsv h s v) for HSV, which CSS has no syntax for. Missing
// channels are written as none, and the alpha only when it is not 1.
func FormatColor(c Color, opts FormatOptions) string {
	if !c.Space.Valid() {
		return fmt.Sprintf("color(%s %v %v %v)", c.Space, c.C[0], c.C[1], c.C[2])
	}
	if opts.Hex {
		return formatHex(c)
	}
	prec := opts.Precision
	if prec == 0 {
		prec = 5
	}
	num := func(v float64) string { return formatNumber(v, prec) }
	ch := c.C
	if c.Space == SRGB {
		for i := range ch {
			ch[i] *= 255
		}
	}
	if opts.Legacy && (c.Space == SRGB || c.Space == HSL) {
		words := []string{num(known(ch)[0]), num(known(ch)[1]), num(known(ch)[2])}
		if c.Space == HSL {
			words[1] += "%"
			words[2] += "%"
		}
		name := string(c.Space)
		if c.Space == SRGB {
			name = "rgb"
		}
		if a := c.Alpha; !math.IsNaN(a) && a != 1 {
			return name + "a(" + strings.Join(words, ", ") + ", " + num(a) + ")"
		}
		return name + "(" + strings.Join(words, ", ") + ")"
	}
	words := make([]string, 0, 6)
	switch c.Space {
	case SRGB:
		words = append(words, "rgb(")
	case HSL, HWB, Lab, LCH, OKLab, OKLCH:
		words = append(words, string(c.Space)+"(")
	case HSV:
		words = append(words, "color(--hsv ")
	default:
		words = append(words, "color("+string(c.Space)+" ")
	}
	for i, v := range ch {
		w := "none"
		if !math.IsNaN(v) {
			w = num(v)
			if (c.Space == HSL || c.Space == HWB) && i > 0 {
				w += "%"
			}
		}
		if i > 0 {
			w = " " + w
		}
		words = append(words, w)
	}
	switch a := c.Alpha; {
	case math.IsNaN(a):
		words = append(words, " / none")
	case a != 1:
		words = append(words, " / "+num(a))
	}
	return strings.Join(words, "") + ")"
}

func formatHex(c Color) string {
	n := c.nrgba64()
	b := func(v uint16) uint8 { return uint8(math.Round(float64(v) / 0xffff * 255)) }
	s := fmt.Sprintf("#%02x%02x%02x", b(n.R), b(n.G), b(n.B))
	if a := b(n.A); a != 0xff {
		s += fmt.Sprintf("%02x", a)
	}
	return s
}

// formatNumber writes v with prec significant digits after its integer part,
// trimming trailing zeros.
func formatNumber(v float64, prec int) string {
	if v == 0 {
		v = 0 // drop the sign of -0
	}
	if prec < 0 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	digits := 0
	for a := math.Abs(v); a >= 1; a /= 10 {
		digits++
	}
	decimals := max(0, prec-digits)
	s := strconv.FormatFloat(v, 'f', decimals, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		s = "0"
	}
	return s
}
