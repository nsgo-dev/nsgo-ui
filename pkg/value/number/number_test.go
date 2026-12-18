package number_test

import (
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

var inf = math.Inf(1)

func TestClampRoundWrap(t *testing.T) {
	clamp := []struct{ v, lo, hi, want float64 }{
		{14, 0, 10, 10},
		{-1, 0, 10, 0},
		{5, 0, 10, 5},
		{5, 10, 0, 10},
		{5, -inf, inf, 5},
	}
	for _, tt := range clamp {
		if got := number.Clamp(tt.v, tt.lo, tt.hi); got != tt.want {
			t.Errorf("Clamp(%v, %v, %v) = %v, want %v", tt.v, tt.lo, tt.hi, got, tt.want)
		}
	}
	if !math.IsNaN(number.Clamp(math.NaN(), 0, 1)) {
		t.Error("Clamp(NaN) should stay NaN")
	}

	round := []struct {
		v    float64
		d    int
		want float64
	}{
		{0.1 + 0.2, 2, 0.3},
		{1.25, 1, 1.2}, // 1.25 is exact, and rounds half to even
		{1.005, 2, 1},  // 1.005 is 1.00499... in binary
		{-0.004, 2, 0},
		{123.456, 0, 123},
		{1e300, 2, 1e300},
		{2.5, -3, 2},
		{1.23456789012345678, 40, 1.234567890123457},
	}
	for _, tt := range round {
		if got := number.RoundTo(tt.v, tt.d); got != tt.want || math.Signbit(got) != math.Signbit(tt.want) {
			t.Errorf("RoundTo(%v, %d) = %v, want %v", tt.v, tt.d, got, tt.want)
		}
	}

	wrap := []struct{ v, lo, hi, want float64 }{
		{370, 0, 360, 10},
		{-15, 0, 360, 345},
		{360, 0, 360, 0},
		{0, 0, 360, 0},
		{720.5, 0, 360, 0.5},
		{-0.1, 0, 1, 0.9},
		{13, 1, 13, 1},
		{0, 1, 13, 12},
		{5, 3, 3, 3},
	}
	for _, tt := range wrap {
		if got := number.Wrap(tt.v, tt.lo, tt.hi); got != tt.want {
			t.Errorf("Wrap(%v, %v, %v) = %v, want %v", tt.v, tt.lo, tt.hi, got, tt.want)
		}
	}
	for _, v := range [][3]float64{{math.NaN(), 0, 1}, {inf, 0, 1}, {1, 0, inf}} {
		if got := number.Wrap(v[0], v[1], v[2]); !math.IsNaN(got) {
			t.Errorf("Wrap(%v) = %v, want NaN", v, got)
		}
	}

	decimals := map[float64]int{0: 0, 3: 0, 0.25: 2, 1e-4: 4, -1.5: 1, 1e-20: 15, math.NaN(): 0, inf: 0}
	for v, want := range decimals {
		if got := number.DecimalsOf(v); got != want {
			t.Errorf("DecimalsOf(%v) = %d, want %d", v, got, want)
		}
	}
}

func TestRangeShape(t *testing.T) {
	tests := []struct {
		name      string
		r         number.Range
		maxOnGrid float64
		precision int
	}{
		{"grid from min", number.Range{Min: 1, Max: 10, Step: 2}, 9, 0},
		{"max on grid", number.Range{Min: 0, Max: 1, Step: 0.1}, 1, 1},
		{"no grid", number.Range{Min: 0, Max: 7.5}, 7.5, 0},
		{"open max", number.Range{Min: 0, Max: inf, Step: 1}, inf, 0},
		{"collapsed", number.Range{Min: 5, Max: 1, Step: 1}, 5, 0},
		{"small step decimals", number.Range{Min: 0, Max: 10, Step: 1, SmallStep: 0.05}, 10, 2},
		{"large step decimals", number.Range{Min: 0, Max: 10, Step: 1, LargeStep: 2.5}, 10, 1},
		{"min decimals", number.Range{Min: 0.125, Max: 10, Step: 0.5}, 9.625, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.MaxOnGrid(); got != tt.maxOnGrid {
				t.Errorf("MaxOnGrid = %v, want %v", got, tt.maxOnGrid)
			}
			if got := tt.r.Precision(); got != tt.precision {
				t.Errorf("Precision = %v, want %v", got, tt.precision)
			}
		})
	}
	lo, hi := number.Range{Min: math.NaN(), Max: math.NaN()}.Bounds()
	if !math.IsInf(lo, -1) || !math.IsInf(hi, 1) {
		t.Errorf("NaN bounds = %v, %v, want open", lo, hi)
	}
}

func TestStepFromKey(t *testing.T) {
	key := func(k string, mods ...string) core.KeyEvent {
		ev := core.KeyEvent{Key: k}
		for _, m := range mods {
			switch m {
			case "shift":
				ev.Modifiers.Shift = true
			case "alt":
				ev.Modifiers.Alt = true
			case "ctrl":
				ev.Modifiers.Control = true
			case "meta":
				ev.Modifiers.Platform = true
			}
		}
		return ev
	}
	step := func(n int, s number.Size) number.Move { return number.Move{Steps: n, Size: s} }
	tests := []struct {
		name string
		ev   core.KeyEvent
		opts number.KeyOptions
		want number.Move
		ok   bool
	}{
		{"up", key("up"), number.KeyOptions{}, step(1, number.SizeStep), true},
		{"down", key("down"), number.KeyOptions{}, step(-1, number.SizeStep), true},
		{"right", key("right"), number.KeyOptions{}, step(1, number.SizeStep), true},
		{"left", key("left"), number.KeyOptions{}, step(-1, number.SizeStep), true},
		{"right in rtl", key("right"), number.KeyOptions{RTL: true}, step(-1, number.SizeStep), true},
		{"left in rtl", key("left"), number.KeyOptions{RTL: true, Arrows: number.ArrowsHorizontal}, step(1, number.SizeStep), true},
		{"up keeps in rtl", key("up"), number.KeyOptions{RTL: true}, step(1, number.SizeStep), true},
		{"shift is large", key("up", "shift"), number.KeyOptions{}, step(1, number.SizeLarge), true},
		{"alt is small", key("left", "alt"), number.KeyOptions{}, step(-1, number.SizeSmall), true},
		{"shift wins over alt", key("up", "shift", "alt"), number.KeyOptions{}, step(1, number.SizeLarge), true},
		{"page up", key("pageup"), number.KeyOptions{}, step(1, number.SizeLarge), true},
		{"page down", key("pagedown", "shift"), number.KeyOptions{}, step(-1, number.SizeLarge), true},
		{"home", key("home"), number.KeyOptions{}, number.Move{Bound: number.BoundMin}, true},
		{"end", key("end"), number.KeyOptions{}, number.Move{Bound: number.BoundMax}, true},
		{"vertical leaves left to the caret", key("left"), number.KeyOptions{Arrows: number.ArrowsVertical}, number.Move{}, false},
		{"horizontal leaves up to the page", key("up"), number.KeyOptions{Arrows: number.ArrowsHorizontal}, number.Move{}, false},
		{"page keys on any axis", key("pageup"), number.KeyOptions{Arrows: number.ArrowsHorizontal}, step(1, number.SizeLarge), true},
		{"control", key("up", "ctrl"), number.KeyOptions{}, number.Move{}, false},
		{"platform key", key("end", "meta"), number.KeyOptions{}, number.Move{}, false},
		{"composing", key("up"), number.KeyOptions{Composing: true}, number.Move{}, false},
		{"other key", key("a"), number.KeyOptions{}, number.Move{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := number.StepFromKey(tt.ev, tt.opts)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("StepFromKey = %+v, %v, want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestStepBy(t *testing.T) {
	quarter := number.Range{Min: 0, Max: 10, Step: 0.25}
	marks := number.Range{Min: 0, Max: 100, Step: 1, Snap: number.Snap{Points: []float64{24, 50, 150}, Threshold: 1.5}}
	fine := number.Range{Min: 0, Max: 10, Step: 1, SmallStep: 0.1, LargeStep: 5}
	tests := []struct {
		name string
		v    float64
		m    number.Move
		r    number.Range
		opts number.StepOptions
		want float64
	}{
		{"off grid steps onto the grid ahead", 3.3, number.Move{Steps: 1}, quarter, number.StepOptions{}, 3.5},
		{"off grid steps down onto the grid", 3.3, number.Move{Steps: -1}, quarter, number.StepOptions{}, 3.25},
		{"bounded by max", 9.9, number.Move{Steps: 1}, quarter, number.StepOptions{}, 10},
		{"bounded by min", 0.1, number.Move{Steps: -3}, quarter, number.StepOptions{}, 0},
		{"several steps", 1, number.Move{Steps: 3}, quarter, number.StepOptions{}, 1.75},
		{"large default ten steps", 1, number.Move{Steps: 1, Size: number.SizeLarge}, quarter, number.StepOptions{}, 3.5},
		{"large step", 1, number.Move{Steps: -1, Size: number.SizeLarge}, fine, number.StepOptions{}, 0},
		{"small default one step", 1, number.Move{Steps: 1, Size: number.SizeSmall}, quarter, number.StepOptions{}, 1.25},
		{"small step finer than grid", 3, number.Move{Steps: 1, Size: number.SizeSmall}, fine, number.StepOptions{}, 3.1},
		{"small steps without drift", 0.7, number.Move{Steps: 3, Size: number.SizeSmall}, fine, number.StepOptions{}, 1},
		{"stops at a point ahead", 20, number.Move{Steps: 10}, marks, number.StepOptions{}, 24},
		{"leaves a point freely", 24, number.Move{Steps: 1}, marks, number.StepOptions{}, 25},
		{"stops at a point behind", 30, number.Move{Steps: -10}, marks, number.StepOptions{}, 24},
		{"landing on a point", 23, number.Move{Steps: 1}, marks, number.StepOptions{}, 24},
		{"no snap passes points", 20, number.Move{Steps: 10}, marks, number.StepOptions{NoSnap: true}, 30},
		{"points out of bounds ignored", 95, number.Move{Steps: 10}, marks, number.StepOptions{}, 100},
		{"home", 42, number.Move{Bound: number.BoundMin}, marks, number.StepOptions{}, 0},
		{"end goes to the grid's max", 1, number.Move{Bound: number.BoundMax}, number.Range{Min: 1, Max: 10, Step: 2}, number.StepOptions{}, 9},
		{"home on an open min keeps the value", 3, number.Move{Bound: number.BoundMin}, number.Range{Min: -inf, Max: inf}, number.StepOptions{}, 3},
		{"NaN steps from zero", math.NaN(), number.Move{Steps: 1}, number.Range{Min: 2, Max: 8, Step: 1}, number.StepOptions{}, 2},
		{"no grid moves a hundredth", 0.5, number.Move{Steps: 1}, number.Range{Min: 0, Max: 1}, number.StepOptions{}, 0.51},
		{"no grid unbounded moves one", 0.5, number.Move{Steps: -1}, number.Range{Min: -inf, Max: inf}, number.StepOptions{}, -0.5},
		{"no grid keeps an off-grid value", 0.123, number.Move{Steps: 1}, number.Range{Min: 0, Max: 1, SmallStep: 0.001}, number.StepOptions{}, 0.133},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := number.StepBy(tt.v, tt.m, tt.r, tt.opts); got != tt.want {
				t.Fatalf("StepBy(%v, %+v) = %v, want %v", tt.v, tt.m, got, tt.want)
			}
		})
	}

	// Ten steps of 0.1 land on 1 exactly.
	tenth := number.Range{Min: 0, Max: 1, Step: 0.1}
	v := 0.0
	for range 10 {
		v = number.StepValue(v, 1, tenth)
	}
	if v != 1 {
		t.Fatalf("ten 0.1 steps = %v, want 1", v)
	}
	if got := number.StepValue(9.9, 1, quarter); got != 10 {
		t.Fatalf("StepValue(9.9) = %v, want 10", got)
	}
}

func TestScrubTo(t *testing.T) {
	r := number.Range{Min: 0, Max: 100, Step: 1, Snap: number.Snap{Points: []float64{24, 26, 90}, Threshold: 1.5}}
	quad := func(t float64) float64 { return t * t }
	tests := []struct {
		name    string
		v       float64
		opts    number.ScrubOptions
		want    float64
		point   float64
		snapped bool
	}{
		{"onto the grid", 40.4, number.ScrubOptions{}, 40, 0, false},
		{"snaps to a near point", 23, number.ScrubOptions{}, 24, 24, true},
		{"threshold is inclusive", 22.5, number.ScrubOptions{}, 24, 24, true},
		{"past the threshold", 22.4, number.ScrubOptions{}, 22, 0, false},
		{"nearest of two points", 25.2, number.ScrubOptions{}, 26, 26, true},
		{"no snap", 23, number.ScrubOptions{NoSnap: true}, 23, 0, false},
		{"eases toward the point", 23.25, number.ScrubOptions{Ease: number.EaseLinear}, 23.625, 24, true},
		{"no pull at the threshold", 22.5, number.ScrubOptions{Ease: number.EaseLinear}, 22.5, 24, true},
		{"on the point", 24, number.ScrubOptions{Ease: number.EaseLinear}, 24, 24, true},
		{"custom ease", 23.25, number.ScrubOptions{Ease: quad}, 23.4375, 24, true},
		{"clamped first", 250, number.ScrubOptions{}, 100, 0, false},
		{"clamped value can snap", -1, number.ScrubOptions{}, 0, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := number.ScrubTo(tt.v, r, tt.opts)
			if got.Value != tt.want || got.Point != tt.point || got.Snapped != tt.snapped {
				t.Fatalf("ScrubTo(%v) = %+v, want {%v %v %v}", tt.v, got, tt.want, tt.point, tt.snapped)
			}
		})
	}
	if got := number.ScrubTo(23.25, r, number.ScrubOptions{Ease: number.EaseLinear}).Committed(); got != 24 {
		t.Fatalf("Committed = %v, want the point", got)
	}
	if got := number.ScrubTo(40.4, r, number.ScrubOptions{}).Committed(); got != 40 {
		t.Fatalf("Committed = %v, want the value", got)
	}
	if got := number.ScrubTo(math.NaN(), r, number.ScrubOptions{}); !math.IsNaN(got.Value) || got.Snapped {
		t.Fatalf("ScrubTo(NaN) = %+v", got)
	}
	tenth := number.Range{Min: 0, Max: 1, Step: 0.1}
	if got := number.ScrubTo(0.1+0.2, tenth, number.ScrubOptions{}).Value; got != 0.3 {
		t.Fatalf("ScrubTo(0.1+0.2) = %v, want 0.3", got)
	}
}

func TestScale(t *testing.T) {
	sqrt := number.Scale{To: math.Sqrt, From: func(p float64) float64 { return p * p }}
	frac := []struct {
		name      string
		v, lo, hi float64
		s         number.Scale
		want      float64
	}{
		{"linear", 30, 0, 120, number.Scale{}, 0.25},
		{"log", 200, 20, 20000, number.Log, 1.0 / 3},
		{"custom", 25, 0, 100, sqrt, 0.5},
		{"below", -5, 0, 10, number.Scale{}, 0},
		{"above", 50, 0, 10, number.Scale{}, 1},
		{"equal bounds", 5, 5, 5, number.Scale{}, 0},
		{"open bound", 5, 0, inf, number.Scale{}, 0},
		{"NaN", math.NaN(), 0, 10, number.Scale{}, 0},
		{"log needs a positive min", 5, 0, 10, number.Log, 0.5},
	}
	for _, tt := range frac {
		if got := number.FractionOf(tt.v, tt.lo, tt.hi, tt.s); math.Abs(got-tt.want) > 1e-12 {
			t.Errorf("%s: FractionOf = %v, want %v", tt.name, got, tt.want)
		}
	}
	at := []struct {
		name      string
		p, lo, hi float64
		s         number.Scale
		want      float64
	}{
		{"linear", 0.25, 0, 120, number.Scale{}, 30},
		{"log halfway by ratio", 0.5, 20, 20000, number.Log, math.Sqrt(20 * 20000)},
		{"log ends exact", 1, 20, 20000, number.Log, 20000},
		{"custom", 0.5, 0, 100, sqrt, 25},
		{"clamped", 2, 0, 10, number.Scale{}, 10},
		{"NaN is the start", math.NaN(), 3, 10, number.Scale{}, 3},
		{"equal bounds", 0.5, 5, 5, number.Scale{}, 5},
		{"open bound", 0.5, 0, inf, number.Scale{}, 0},
	}
	for _, tt := range at {
		if got := number.ValueAt(tt.p, tt.lo, tt.hi, tt.s); math.Abs(got-tt.want) > 1e-9 {
			t.Errorf("%s: ValueAt = %v, want %v", tt.name, got, tt.want)
		}
	}
	if got := math.Round(number.ValueAt(0.5, 20, 20000, number.Log)); got != 632 {
		t.Errorf("log midpoint = %v, want 632", got)
	}
	// A value read back from its position is the value.
	for _, v := range []float64{20, 55, 440, 12345, 20000} {
		if got := number.ValueAt(number.FractionOf(v, 20, 20000, number.Log), 20, 20000, number.Log); math.Abs(got-v) > 1e-9*v {
			t.Errorf("round trip of %v = %v", v, got)
		}
	}
}

func TestFormatNumber(t *testing.T) {
	short := number.FormatOptions{Decimals: -1}
	tests := []struct {
		v    float64
		lang string
		opts number.FormatOptions
		want string
	}{
		{1234.5, "en", short, "1,234.5"},
		{1234.5, "de", short, "1.234,5"},
		{1234.5, "fr", short, "1 234,5"},
		{1234.5, "de-CH", short, "1'234.5"},
		{-1234567.5, "en-IN", short, "-12,34,567.5"},
		// By CLDR 46 and later, plain Arabic writes Latin digits; Egyptian
		// Arabic keeps the Arabic-Indic ones.
		{1234.5, "ar", short, "1,234.5"},
		{-2, "ar", short, "‎-2"},
		{1234.5, "ar-EG", short, "١٬٢٣٤٫٥"},
		{-2, "ar-EG", short, "؜-٢"},
		{-2, "sv", short, "−2"},
		{1234.5, "zh", number.FormatOptions{Decimals: 2}, "1,234.50"},
		{1234.5, "en", number.FormatOptions{Decimals: 2, NoGrouping: true}, "1234.50"},
		{123, "en", short, "123"},
		{0.256, "en", number.FormatOptions{Percent: true, Decimals: 1}, "25.6%"},
		{0.5, "fr", number.FormatOptions{Percent: true}, "50 %"},
		{-0.25, "tr", number.FormatOptions{Percent: true}, "-%25"},
		{-0.004, "en", number.FormatOptions{Decimals: 2}, "0.00"},
		{1234.5, "", short, "1234.5"},
		{3, "en", number.FormatOptions{Func: func(v float64) string { return number.FormatNumber(v, "en", short) + " of 5 stars" }}, "3 of 5 stars"},
		{math.NaN(), "en", short, ""},
		{math.Inf(-1), "en", short, ""},
	}
	for _, tt := range tests {
		if got := number.FormatNumber(tt.v, tt.lang, tt.opts); got != tt.want {
			t.Errorf("FormatNumber(%v, %q, %+v) = %q, want %q", tt.v, tt.lang, tt.opts, got, tt.want)
		}
	}
}

func TestFormatParts(t *testing.T) {
	p := func(typ number.PartType, v string) number.Part { return number.Part{Type: typ, Value: v} }
	tests := []struct {
		v    float64
		lang string
		opts number.FormatOptions
		want []number.Part
	}{
		{-1234.5, "en", number.FormatOptions{Decimals: 2}, []number.Part{
			p(number.PartMinusSign, "-"), p(number.PartInteger, "1"), p(number.PartGroup, ","), p(number.PartInteger, "234"),
			p(number.PartDecimal, "."), p(number.PartFraction, "50"),
		}},
		{0.5, "de", number.FormatOptions{Percent: true}, []number.Part{
			p(number.PartInteger, "50"), p(number.PartLiteral, " "), p(number.PartPercentSign, "%"),
		}},
		{7, "en", number.FormatOptions{Func: func(float64) string { return "seven" }}, []number.Part{p(number.PartLiteral, "seven")}},
		{math.NaN(), "en", number.FormatOptions{}, nil},
	}
	for _, tt := range tests {
		if got := number.FormatParts(tt.v, tt.lang, tt.opts); !slices.Equal(got, tt.want) {
			t.Errorf("FormatParts(%v, %q) = %q, want %q", tt.v, tt.lang, got, tt.want)
		}
	}
}

func TestFormatRange(t *testing.T) {
	tests := []struct {
		lo, hi float64
		lang   string
		opts   number.FormatOptions
		want   string
	}{
		{5, 10, "en", number.FormatOptions{}, "5–10"},
		{1000, 2000, "de", number.FormatOptions{}, "1.000–2.000"},
		{0.05, 0.1, "en", number.FormatOptions{Percent: true}, "5% – 10%"},
		{-5, 5, "en", number.FormatOptions{}, "-5 – 5"},
		{3, 3, "en", number.FormatOptions{}, "3"},
		{math.NaN(), 3, "en", number.FormatOptions{}, "3"},
		{3, inf, "en", number.FormatOptions{}, "3"},
	}
	for _, tt := range tests {
		if got := number.FormatRange(tt.lo, tt.hi, tt.lang, tt.opts); got != tt.want {
			t.Errorf("FormatRange(%v, %v, %q) = %q, want %q", tt.lo, tt.hi, tt.lang, got, tt.want)
		}
	}
}

func TestParseNumber(t *testing.T) {
	pct := number.FormatOptions{Percent: true}
	tests := []struct {
		text string
		lang string
		opts number.FormatOptions
		want float64
		ok   bool
	}{
		{"1.234,5", "de", number.FormatOptions{}, 1234.5, true},
		{"1,234.5", "en", number.FormatOptions{}, 1234.5, true},
		{"1 234,5", "fr", number.FormatOptions{}, 1234.5, true},
		{"1 234,5", "fr", number.FormatOptions{}, 1234.5, true},
		{"1 234,5", "fr", number.FormatOptions{}, 1234.5, true},
		{"1'234.5", "de-CH", number.FormatOptions{}, 1234.5, true},
		{"12,34,567.5", "en-IN", number.FormatOptions{}, 1234567.5, true},
		{"٣٫٥", "ar-EG", number.FormatOptions{}, 3.5, true},
		{"؜-١٬٢٣٤٫٥", "ar", number.FormatOptions{}, -1234.5, true},
		{"۱٬۲۳۴", "fa", number.FormatOptions{}, 1234, true},
		{"−2", "sv", number.FormatOptions{}, -2, true},
		{"1,5", "en", number.FormatOptions{}, 15, true},
		{"2.5", "de", number.FormatOptions{}, 25, true},
		{"2.5", "fr", number.FormatOptions{}, 2.5, true},
		{"50 %", "fr", pct, 0.5, true},
		{"25%", "en", pct, 0.25, true},
		{"%25", "tr", pct, 0.25, true},
		{"-%25", "tr", pct, -0.25, true},
		{"٢٥٪", "ar", pct, 0.25, true},
		{"+7", "en", number.FormatOptions{}, 7, true},
		{"-", "de", number.FormatOptions{}, 0, false},
		{"", "en", number.FormatOptions{}, 0, false},
		{"1,", "en", number.FormatOptions{}, 0, false},
		{",5", "en", number.FormatOptions{}, 0, false},
		{"1,,000", "en", number.FormatOptions{}, 0, false},
		{"1.5,0", "en", number.FormatOptions{}, 0, false},
		{"1,.5", "en", number.FormatOptions{}, 0, false},
		{"25%", "en", number.FormatOptions{}, 0, false},
		{"1e3", "en", number.FormatOptions{}, 0, false},
		{"abc", "en", number.FormatOptions{}, 0, false},
		// Locale-neutral.
		{" 42 ", "", number.FormatOptions{}, 42, true},
		{"−2", "", number.FormatOptions{}, -2, true},
		{"+.5", "", number.FormatOptions{}, 0.5, true},
		{"1.", "", number.FormatOptions{}, 1, true},
		{"12.5", "", pct, 0.125, true},
		{"1,000", "", number.FormatOptions{}, 0, false},
		{"٣", "", number.FormatOptions{}, 0, false},
		{"--1", "", number.FormatOptions{}, 0, false},
		{"Inf", "", number.FormatOptions{}, 0, false},
	}
	for _, tt := range tests {
		got, ok := number.ParseNumber(tt.text, tt.lang, tt.opts)
		if got != tt.want || ok != tt.ok {
			t.Errorf("ParseNumber(%q, %q) = %v, %v, want %v, %v", tt.text, tt.lang, got, ok, tt.want, tt.ok)
		}
	}

	// What FormatNumber writes, ParseNumber reads back.
	for _, lang := range []string{"", "en", "de", "fr", "de-CH", "en-IN", "ar", "fa", "sv", "tr"} {
		for _, opts := range []number.FormatOptions{{Decimals: -1}, {Decimals: 2}, {Percent: true, Decimals: -1}} {
			for _, v := range []float64{0, -1234567.25, 0.75, 98765.5} {
				s := number.FormatNumber(v, lang, opts)
				if got, ok := number.ParseNumber(s, lang, opts); !ok || got != v {
					t.Errorf("%q %+v: %v wrote %q, read back %v, %v", lang, opts, v, s, got, ok)
				}
			}
		}
	}
}

func TestIsPartialNumber(t *testing.T) {
	tests := []struct {
		text, lang string
		want       bool
	}{
		{"", "en", true},
		{"-", "de", true},
		{"−", "sv", true},
		{".", "en", true},
		{"-,", "de", true},
		{"1,", "de", true},
		{"1,", "en", true},
		{"1.234,", "de", true},
		{"12", "en", true},
		{"1-", "en", false},
		{"a", "en", false},
		{"1..2", "en", false},
		{"1,5,", "de", false},
		// Locale-neutral.
		{"", "", true},
		{"-.", "", true},
		{"1,", "", false},
	}
	for _, tt := range tests {
		if got := number.IsPartialNumber(tt.text, tt.lang, number.FormatOptions{}); got != tt.want {
			t.Errorf("IsPartialNumber(%q, %q) = %v, want %v", tt.text, tt.lang, got, tt.want)
		}
	}
}
