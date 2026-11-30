package color

import (
	"errors"
	stdcolor "image/color"
	"math"
	"testing"
)

func near(a, b, tol float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	return math.Abs(a-b) <= tol
}

func nearVec(a, b vec, tol float64) bool {
	return near(a[0], b[0], tol) && near(a[1], b[1], tol) && near(a[2], b[2], tol)
}

// nearHues compares channels, the hue channel of space around the circle.
func nearHues(space Space, a, b vec, tol float64) bool {
	h := hueIndex(space)
	for i := range 3 {
		x, y := a[i], b[i]
		if i == h && !math.IsNaN(x) && !math.IsNaN(y) {
			d := math.Mod(math.Abs(x-y), 360)
			if math.Min(d, 360-d) > tol {
				return false
			}
			continue
		}
		if !near(x, y, tol) {
			return false
		}
	}
	return true
}

func TestConvertKnownValues(t *testing.T) {
	red := New(SRGB, 1, 0, 0)
	nan := math.NaN()
	tests := []struct {
		from Color
		to   Space
		want vec
		tol  float64
	}{
		{red, SRGBLinear, vec{1, 0, 0}, 1e-12},
		{red, HSL, vec{0, 100, 50}, 1e-9},
		{red, HSV, vec{0, 100, 100}, 1e-9},
		{red, HWB, vec{0, 0, 0}, 1e-9},
		{red, XYZD65, vec{0.41239, 0.21264, 0.01933}, 1e-5},
		{red, XYZD50, vec{0.43607, 0.22249, 0.01392}, 1e-4},
		{red, DisplayP3, vec{0.91749, 0.20029, 0.13856}, 1e-4},
		{red, Lab, vec{54.29, 80.8, 69.9}, 0.05},
		{red, LCH, vec{54.29, 106.84, 40.85}, 0.05},
		{red, OKLab, vec{0.62796, 0.22486, 0.12585}, 1e-4},
		{red, OKLCH, vec{0.62796, 0.25768, 29.234}, 1e-3},
		{New(SRGB, 0, 0, 1), OKLCH, vec{0.45201, 0.31321, 264.052}, 1e-3},
		{New(HSL, 120, 100, 25), SRGB, vec{0, 0.5, 0}, 1e-9},
		{New(HWB, 240, 20, 40), SRGB, vec{0.2, 0.2, 0.6}, 1e-9},
		{New(HSV, 60, 50, 80), SRGB, vec{0.8, 0.8, 0.4}, 1e-9},
		// White is achromatic in every space with a hue.
		{New(SRGB, 1, 1, 1), OKLab, vec{1, 0, 0}, 1e-6},
		{New(SRGB, 1, 1, 1), OKLCH, vec{1, 0, nan}, 1e-6},
		{New(SRGB, 1, 1, 1), LCH, vec{100, 0, nan}, 1e-3},
		{New(SRGB, 0.5, 0.5, 0.5), HSL, vec{nan, 0, 50}, 1e-9},
		{New(SRGB, 0.5, 0.5, 0.5), HWB, vec{nan, 50, 50}, 1e-9},
		{New(OKLab, 1, 0, 0), XYZD65, whiteD65, 1e-6},
		{New(Lab, 100, 0, 0), XYZD50, whiteD50, 1e-9},
		// A missing channel reads as 0.
		{Color{Space: SRGB, C: vec{1, nan, nan}, Alpha: 1}, HSL, vec{0, 100, 50}, 1e-9},
	}
	for _, tt := range tests {
		got := ConvertColor(tt.from, tt.to)
		if got.Space != tt.to || !nearVec(got.C, tt.want, tt.tol) {
			t.Errorf("ConvertColor(%v, %s) = %v, want %v", tt.from.C, tt.to, got.C, tt.want)
		}
	}
}

func TestConvertRoundTrips(t *testing.T) {
	samples := []Color{
		New(SRGB, 1, 0, 0), New(SRGB, 0.2, 0.6, 0.9), New(SRGB, 0.05, 0.01, 0.3),
		New(SRGB, 0.99, 0.98, 0.2), New(SRGB, 0.3, 0.3, 0.3).WithAlpha(0.4),
		New(DisplayP3, 0.1, 0.9, 0.2), New(OKLCH, 0.7, 0.1, 200),
	}
	for _, s := range samples {
		for _, a := range Spaces() {
			from := ConvertColor(s, a)
			for _, b := range Spaces() {
				back := ConvertColor(ConvertColor(from, b), a)
				if !nearHues(a, back.C, from.C, 1e-7) || back.Alpha != s.Alpha {
					t.Errorf("%s -> %s -> %s: %v came back %v", a, b, a, from.C, back.C)
				}
			}
		}
	}
	// A color keeps missing channels in its own space.
	c := Color{Space: OKLCH, C: vec{0.5, math.NaN(), 30}, Alpha: math.NaN()}
	if got := ConvertColor(c, OKLCH); !math.IsNaN(got.C[1]) || !math.IsNaN(got.Alpha) {
		t.Errorf("same space = %v", got)
	}
}

func TestConvertUnknownSpacePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	ConvertColor(New("cmyk", 0, 0, 0), SRGB)
}

func TestParseColor(t *testing.T) {
	nan := math.NaN()
	tests := []struct {
		in    string
		space Space
		want  vec
		alpha float64
	}{
		{"#f00", SRGB, vec{1, 0, 0}, 1},
		{"#F008", SRGB, vec{1, 0, 0}, 0x88 / 255.0},
		{"#336699", SRGB, vec{0.2, 0.4, 0.6}, 1},
		{"#33669980", SRGB, vec{0.2, 0.4, 0.6}, 128 / 255.0},
		{"RebeccaPurple", SRGB, vec{0.4, 0.2, 0.6}, 1},
		{"transparent", SRGB, vec{0, 0, 0}, 0},
		{"rgb(255 0 0)", SRGB, vec{1, 0, 0}, 1},
		{"rgb(100% 50% 0% / 50%)", SRGB, vec{1, 0.5, 0}, 0.5},
		{"rgb(300 -10 none / none)", SRGB, vec{1, 0, nan}, nan},
		{"rgb(255, 128, 0)", SRGB, vec{1, 128 / 255.0, 0}, 1},
		{"rgba(255,0,0,0.25)", SRGB, vec{1, 0, 0}, 0.25},
		{"rgba(100%, 0%, 0%, 2)", SRGB, vec{1, 0, 0}, 1},
		{"hsl(120 100% 50%)", HSL, vec{120, 100, 50}, 1},
		{"hsl(120deg 100 50)", HSL, vec{120, 100, 50}, 1},
		{"hsl(-0.25turn 50% 50%)", HSL, vec{270, 50, 50}, 1},
		{"hsl(3.14159265358979rad 10% 20% / .5)", HSL, vec{180, 10, 20}, 0.5},
		{"hsla(200grad, 50%, 40%, 0.3)", HSL, vec{180, 50, 40}, 0.3},
		{"hsl(none -10% 40%)", HSL, vec{nan, 0, 40}, 1},
		{"hwb(90 10% 20%)", HWB, vec{90, 10, 20}, 1},
		{"lab(50% 40 -20%)", Lab, vec{50, 40, -25}, 1},
		{"lab(120 0 0)", Lab, vec{100, 0, 0}, 1},
		{"lch(52 50% 30)", LCH, vec{52, 75, 30}, 1},
		{"lch(52 -5 30)", LCH, vec{52, 0, 30}, 1},
		{"oklab(60% 0.1 50%)", OKLab, vec{0.6, 0.1, 0.2}, 1},
		{"oklch(0.7 0.15 none)", OKLCH, vec{0.7, 0.15, nan}, 1},
		{"oklch(70% 100% 400deg / 10%)", OKLCH, vec{0.7, 0.4, 40}, 0.1},
		{"color(srgb 1 0.5 0)", SRGB, vec{1, 0.5, 0}, 1},
		{"color(srgb 1.2 50% -0.1)", SRGB, vec{1.2, 0.5, -0.1}, 1},
		{"color(srgb-linear 0.2 0.3 0.4)", SRGBLinear, vec{0.2, 0.3, 0.4}, 1},
		{"color(display-p3 1 0 0 / 0.5)", DisplayP3, vec{1, 0, 0}, 0.5},
		{"color(xyz 0.4 0.2 0.1)", XYZD65, vec{0.4, 0.2, 0.1}, 1},
		{"color(xyz-d50 0.4 0.2 0.1)", XYZD50, vec{0.4, 0.2, 0.1}, 1},
		{"color(--hsv 30 50 none)", HSV, vec{30, 50, nan}, 1},
		{"  RGB( 1e2  0  0 )  ", SRGB, vec{100 / 255.0, 0, 0}, 1},
	}
	for _, tt := range tests {
		got, err := ParseColor(tt.in)
		if err != nil {
			t.Errorf("ParseColor(%q): %v", tt.in, err)
			continue
		}
		if got.Space != tt.space || !nearVec(got.C, tt.want, 1e-9) || !near(got.Alpha, tt.alpha, 1e-9) {
			t.Errorf("ParseColor(%q) = %v %v / %v, want %v %v / %v", tt.in, got.Space, got.C, got.Alpha, tt.space, tt.want, tt.alpha)
		}
	}
	if len(named) != 148 {
		t.Errorf("%d named colors, want 148", len(named))
	}
}

func TestParseColorRejects(t *testing.T) {
	for _, in := range []string{
		"", "#", "#12", "#12345", "#ggg", "currentcolor", "notacolor",
		"rgb(1 2)", "rgb(1 2 3 4)", "rgb(1, 2 3)", "rgb(1, 2%, 3)", "rgb(none, 0, 0)",
		"rgb(1, 2, 3 / 0.5)", "rgb(1 2 3 / )", "rgb(1 2 3 / 1 2)", "rgb(1 2 3", "rgb(1deg 2 3)",
		"hsl(120, 50, 50)", "hsl(120 50% 50% / 1, 2)", "hwb(1, 2%, 3%)", "lab(1 2)",
		"oklch(0.5 0.1 10%)", "color(rec2020 1 0 0)", "color(srgb 1 0)", "rgb(0x10 0 0)",
		"rgb(inf 0 0)", "rgb(1_0 0 0)", "rgb(nan 0 0)",
	} {
		if c, err := ParseColor(in); !errors.Is(err, ErrSyntax) {
			t.Errorf("ParseColor(%q) = %v, %v; want ErrSyntax", in, c, err)
		}
	}
}

func TestFormatColor(t *testing.T) {
	nan := math.NaN()
	tests := []struct {
		c    Color
		opts FormatOptions
		want string
	}{
		{New(SRGB, 1, 0.5, 0), FormatOptions{}, "rgb(255 127.5 0)"},
		{New(SRGB, 1, 0.5, 0).WithAlpha(0.5), FormatOptions{}, "rgb(255 127.5 0 / 0.5)"},
		{New(SRGB, 1, 0.5, 0), FormatOptions{Precision: 3}, "rgb(255 128 0)"},
		{New(SRGB, 1, 0.5, 0).WithAlpha(0.25), FormatOptions{Legacy: true}, "rgba(255, 127.5, 0, 0.25)"},
		{Color{Space: SRGB, C: vec{1, nan, 0}, Alpha: nan}, FormatOptions{}, "rgb(255 none 0 / none)"},
		{Color{Space: SRGB, C: vec{1, nan, 0}, Alpha: 1}, FormatOptions{Legacy: true}, "rgb(255, 0, 0)"},
		{New(HSL, 120, 50, 25), FormatOptions{Legacy: true}, "hsl(120, 50%, 25%)"},
		{New(HSL, nan, 0, 25), FormatOptions{}, "hsl(none 0% 25%)"},
		{New(HWB, 10, 20, 30), FormatOptions{}, "hwb(10 20% 30%)"},
		{New(HSV, 10, 20, 30), FormatOptions{}, "color(--hsv 10 20 30)"},
		{ConvertColor(New(SRGB, 1, 0, 0), OKLCH), FormatOptions{}, "oklch(0.62796 0.25768 29.234)"},
		{ConvertColor(New(SRGB, 1, 0, 0), OKLCH), FormatOptions{Precision: 2}, "oklch(0.63 0.26 29)"},
		{New(Lab, 54.29, -0.000001, 0), FormatOptions{}, "lab(54.29 0 0)"},
		{New(DisplayP3, 1, 0, 0), FormatOptions{}, "color(display-p3 1 0 0)"},
		{New(XYZD50, 0.1, 0.2, 0.3), FormatOptions{}, "color(xyz-d50 0.1 0.2 0.3)"},
		{New(SRGB, 0.2, 0.4, 0.6), FormatOptions{Hex: true}, "#336699"},
		{New(SRGB, 0.2, 0.4, 0.6).WithAlpha(0.5), FormatOptions{Hex: true}, "#33669980"},
		{New(OKLCH, 0.62796, 0.25768, 29.234), FormatOptions{Hex: true}, "#ff0000"},
		{New(SRGB, 0.1, 0.2, 0.3), FormatOptions{Precision: -1}, "rgb(25.5 51 76.5)"},
		{New(OKLab, math.Copysign(0, -1), -0.00000001, 0), FormatOptions{Precision: -1}, "oklab(0 -0.00000001 0)"},
		{New(OKLab, 0.5, -0.000001, 0), FormatOptions{}, "oklab(0.5 0 0)"},
	}
	for _, tt := range tests {
		if got := FormatColor(tt.c, tt.opts); got != tt.want {
			t.Errorf("FormatColor(%v, %+v) = %q, want %q", tt.c, tt.opts, got, tt.want)
		}
	}
	// Every space reads back what it writes.
	c := New(SRGB, 0.2, 0.6, 0.9).WithAlpha(0.75)
	for _, s := range Spaces() {
		in := ConvertColor(c, s)
		text := FormatColor(in, FormatOptions{Precision: -1})
		back, err := ParseColor(text)
		if err != nil || back.Space != s || !nearVec(back.C, in.C, 1e-12) || back.Alpha != in.Alpha {
			t.Errorf("%s: %q read back as %v, %v", s, text, back, err)
		}
	}
}

func TestGamut(t *testing.T) {
	p3Red := New(DisplayP3, 1, 0, 0)
	tests := []struct {
		c     Color
		space Space
		in    bool
	}{
		{New(SRGB, 1, 0, 0), SRGB, true},
		{New(SRGB, 1.00001, 0, -0.000001), SRGB, true}, // within rounding
		{New(SRGB, 1.001, 0, 0), SRGB, false},
		{p3Red, SRGB, false},
		{p3Red, HSL, false},
		{p3Red, DisplayP3, true},
		{New(SRGB, 1, 0, 0), DisplayP3, true},
		{New(OKLCH, 0.7, 0.4, 150), DisplayP3, false},
		{New(OKLCH, 0.7, 0.4, 150), OKLCH, true}, // no bounds
		{New(OKLCH, 0.7, 0.4, 150), XYZD50, true},
	}
	for _, tt := range tests {
		if got := IsInGamut(tt.c, tt.space); got != tt.in {
			t.Errorf("IsInGamut(%v, %s) = %v, want %v", tt.c, tt.space, got, tt.in)
		}
	}

	for _, tt := range []struct {
		c     Color
		space Space
	}{
		{p3Red, SRGB},
		{New(OKLCH, 0.7, 0.4, 150), SRGB},
		{New(OKLCH, 0.7, 0.4, 150), DisplayP3},
		{New(OKLCH, 0.5, 0.3, 270), HSL},
		{New(OKLCH, 0.95, 0.2, 100), SRGB},
		{New(Lab, 30, 120, -120), SRGBLinear},
	} {
		got := ToGamut(tt.c, tt.space)
		if got.Space != tt.space || !IsInGamut(got, tt.space) {
			t.Errorf("ToGamut(%v, %s) = %v, not in gamut", tt.c, tt.space, got)
		}
		// It keeps the lightness and hue, within the clip it allows.
		before, after := ConvertColor(tt.c, OKLCH), ConvertColor(got, OKLCH)
		if !near(before.C[0], after.C[0], 0.03) || !nearHues(OKLCH, vec{0, 0, before.C[2]}, vec{0, 0, after.C[2]}, 5) {
			t.Errorf("ToGamut(%v, %s) moved %v to %v", tt.c, tt.space, before.C, after.C)
		}
		if after.C[1] >= before.C[1] {
			t.Errorf("ToGamut(%v, %s) kept chroma %v", tt.c, tt.space, after.C[1])
		}
	}
	// In gamut colors only convert; lightness past the ends is white or black.
	if got := ToGamut(New(SRGB, 0.2, 0.4, 0.6), HSL); !nearVec(got.C, ConvertColor(New(SRGB, 0.2, 0.4, 0.6), HSL).C, 1e-12) {
		t.Errorf("in gamut = %v", got)
	}
	if got := ToGamut(New(OKLCH, 1.2, 0.3, 30).WithAlpha(0.5), SRGB); !nearVec(got.C, vec{1, 1, 1}, 0) || got.Alpha != 0.5 {
		t.Errorf("past white = %v", got)
	}
	if got := ToGamut(New(OKLCH, -0.1, 0.3, 30), SRGB); !nearVec(got.C, vec{0, 0, 0}, 0) {
		t.Errorf("past black = %v", got)
	}
	if got := ToGamut(p3Red, Lab); got.Space != Lab {
		t.Errorf("no bounds = %v", got)
	}
}

func TestMixColor(t *testing.T) {
	red, blue := New(SRGB, 1, 0, 0), New(SRGB, 0, 0, 1)
	nan := math.NaN()
	tests := []struct {
		name   string
		a, b   Color
		amount float64
		opts   MixOptions
		want   vec
		alpha  float64
	}{
		{"srgb", red, blue, 0.5, MixOptions{Space: SRGB}, vec{0.5, 0, 0.5}, 1},
		{"ends", red, blue, 0, MixOptions{Space: SRGB}, vec{1, 0, 0}, 1},
		{"clamped", red, blue, 2, MixOptions{Space: SRGB}, vec{0, 0, 1}, 1},
		{"shorter", red, blue, 0.5, MixOptions{Space: HSL}, vec{300, 100, 50}, 1},
		{"longer", red, blue, 0.5, MixOptions{Space: HSL, Hue: Longer}, vec{120, 100, 50}, 1},
		{"increasing", red, blue, 0.5, MixOptions{Space: HSL, Hue: Increasing}, vec{120, 100, 50}, 1},
		{"decreasing", red, blue, 0.5, MixOptions{Space: HSL, Hue: Decreasing}, vec{300, 100, 50}, 1},
		{"increasing back", blue, red, 0.25, MixOptions{Space: HSL, Hue: Increasing}, vec{270, 100, 50}, 1},
		{"decreasing back", blue, red, 0.25, MixOptions{Space: HSL, Hue: Decreasing}, vec{180, 100, 50}, 1},
		{"increasing wraps", New(HSL, 300, 100, 50), New(HSL, 60, 100, 50), 0.5, MixOptions{Space: HSL, Hue: Increasing}, vec{0, 100, 50}, 1},
		{"longer equal", New(HSL, 40, 100, 50), New(HSL, 40, 100, 50), 0.5, MixOptions{Space: HSL, Hue: Longer}, vec{220, 100, 50}, 1},
		// A gray has no hue, so the mix keeps the other color's.
		{"gray hue", New(SRGB, 0.5, 0.5, 0.5), New(HSL, 120, 100, 50), 0.5, MixOptions{Space: HSL}, vec{120, 50, 50}, 1},
		{"missing", Color{Space: OKLCH, C: vec{0.5, 0.1, nan}, Alpha: 1}, Color{Space: OKLCH, C: vec{nan, 0.2, 40}, Alpha: 1}, 0.5, MixOptions{Space: OKLCH}, vec{0.5, 0.15, 40}, 1},
		{"both missing", Color{Space: OKLCH, C: vec{0.5, 0.1, nan}, Alpha: 1}, Color{Space: OKLCH, C: vec{0.7, 0.2, nan}, Alpha: 1}, 0.5, MixOptions{Space: OKLCH}, vec{0.6, 0.15, nan}, 1},
		// A missing hue of an HSL color carries over to Oklch's hue.
		{"carried", Color{Space: HSL, C: vec{nan, 100, 50}, Alpha: 1}, New(OKLCH, 0.5, 0.1, 90), 1, MixOptions{Space: OKLCH}, vec{0.5, 0.1, 90}, 1},
		// Premultiplied: transparent black does not darken red.
		{"premultiplied", red, Color{Space: SRGB}, 0.5, MixOptions{Space: SRGB}, vec{1, 0, 0}, 0.5},
		{"missing alpha", red.WithAlpha(nan), blue.WithAlpha(0.5), 0.5, MixOptions{Space: SRGB}, vec{0.5, 0, 0.5}, 0.5},
		{"oklab default", New(SRGB, 0, 0, 0), New(SRGB, 1, 1, 1), 0.5, MixOptions{}, vec{0.5, 0, 0}, 1},
	}
	for _, tt := range tests {
		space := tt.opts.Space
		if space == "" {
			space = OKLab
		}
		got := MixColor(tt.a, tt.b, tt.amount, tt.opts)
		if got.Space != space || !nearHues(space, got.C, tt.want, 1e-6) || !near(got.Alpha, tt.alpha, 1e-9) {
			t.Errorf("%s: MixColor = %v / %v, want %v / %v", tt.name, got.C, got.Alpha, tt.want, tt.alpha)
		}
	}
}

func TestContrastAndDistance(t *testing.T) {
	black, white := New(SRGB, 0, 0, 0), New(SRGB, 1, 1, 1)
	gray, _ := ParseColor("#777")
	tests := []struct {
		a, b     Color
		contrast float64
		tol      float64
	}{
		{black, white, 21, 1e-9},
		{white, black, 21, 1e-9},
		{white, white, 1, 1e-9},
		{gray, white, 4.48, 0.01},
		{New(SRGB, 1, 0, 0), white, 4.0, 0.01},
		{New(SRGB, 2, 2, 2), black, 21, 1e-9}, // clipped
		{ConvertColor(white, OKLCH), black.WithAlpha(0), 21, 1e-6},
	}
	for _, tt := range tests {
		if got := ContrastRatio(tt.a, tt.b); !near(got, tt.contrast, tt.tol) {
			t.Errorf("ContrastRatio(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.contrast)
		}
	}
	if d := ColorDistance(black, white); !near(d, 1, 1e-6) {
		t.Errorf("black to white = %v", d)
	}
	if d := ColorDistance(New(SRGB, 1, 0, 0), ConvertColor(New(SRGB, 1, 0, 0), Lab)); d > 1e-9 {
		t.Errorf("same color = %v", d)
	}
	a, b := New(OKLab, 0.5, 0.1, 0), New(OKLab, 0.5, 0.1, 0.03)
	if d := ColorDistance(a, b); !near(d, 0.03, 1e-12) {
		t.Errorf("distance = %v", d)
	}
}

func TestChannelsAndImageColor(t *testing.T) {
	for _, s := range Spaces() {
		ch := Channels(s)
		if len(ch) != 3 || ch[0].Name == "" || !s.Valid() {
			t.Errorf("Channels(%s) = %v", s, ch)
		}
		if h := hueIndex(s); h >= 0 && !ch[h].Hue {
			t.Errorf("%s: channel %d is not a hue", s, h)
		}
	}
	if Channels("cmyk") != nil || Space("cmyk").Valid() {
		t.Error("unknown space has channels")
	}

	var _ stdcolor.Color = Color{}
	n := stdcolor.NRGBAModel.Convert(New(SRGB, 1, 0.5, 0).WithAlpha(0.5)).(stdcolor.NRGBA)
	if n.R != 255 || n.G < 127 || n.G > 128 || n.B != 0 || n.A != 128 {
		t.Errorf("as NRGBA = %v", n)
	}
	// Out of gamut colors map into sRGB, keeping their hue.
	if r, g, b, _ := New(DisplayP3, 0, 1, 0).RGBA(); r != 0 || g < 0xf000 || b > 0x4000 {
		t.Errorf("P3 green = %d %d %d", r, g, b)
	}
	got := FromImageColor(stdcolor.NRGBA{R: 51, G: 102, B: 153, A: 255})
	if got.Space != SRGB || !nearVec(got.C, vec{0.2, 0.4, 0.6}, 1e-9) || got.Alpha != 1 {
		t.Errorf("FromImageColor = %v", got)
	}
	if got := FromImageColor(stdcolor.Transparent); got.Alpha != 0 {
		t.Errorf("transparent = %v", got)
	}
	if s := New(SRGB, 1, 0, 0).String(); s != "rgb(255 0 0)" {
		t.Errorf("String = %q", s)
	}
}
