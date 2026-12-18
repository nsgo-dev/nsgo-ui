package behavior_test

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

func TestNumberRangeSnapAndClamp(t *testing.T) {
	inf := math.Inf(1)
	tests := []struct {
		name string
		r    behavior.NumberRange
		in   float64
		want float64
	}{
		{"integer grid", behavior.NumberRange{Min: 0, Max: 10}, 3.4, 3},
		{"rounds half up", behavior.NumberRange{Min: 0, Max: 10}, 3.5, 4},
		{"below min", behavior.NumberRange{Min: 0, Max: 10}, -5, 0},
		{"above max", behavior.NumberRange{Min: 0, Max: 10}, 50, 10},
		{"fraction step no drift", behavior.NumberRange{Min: 0, Max: 1, Step: 0.1}, 0.1 + 0.2, 0.3},
		{"offset grid", behavior.NumberRange{Min: 0.5, Max: 10, Step: 2}, 3.4, 2.5},
		{"max off grid keeps last step", behavior.NumberRange{Min: 0, Max: 10, Step: 3}, 10, 9},
		{"min above max collapses to min", behavior.NumberRange{Min: 10, Max: 0}, 5, 10},
		{"NaN clamps toward zero", behavior.NumberRange{Min: 2, Max: 8}, math.NaN(), 2},
		{"open max", behavior.NumberRange{Min: 0, Max: inf, Step: 0.25}, 1e6 + 0.3, 1e6 + 0.25},
		{"open both uses zero base", behavior.NumberRange{Min: math.Inf(-1), Max: inf, Step: 0.5}, -1.3, -1.5},
		{"NaN bounds are open", behavior.NumberRange{Min: math.NaN(), Max: math.NaN()}, -42.4, -42},
		{"zero step is one", behavior.NumberRange{Min: 0, Max: 5, Step: 0}, 2.6, 3},
		{"tiny step", behavior.NumberRange{Min: 0, Max: 1, Step: 0.001}, 0.1234, 0.123},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.Snap(tt.in); got != tt.want {
				t.Fatalf("Snap(%v) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestNumberRangeStepWithoutDrift(t *testing.T) {
	r := behavior.NumberRange{Min: 0, Max: 1, Step: 0.1}
	v := 0.0
	for range 10 {
		v = r.StepBy(v, 1)
	}
	if v != 1 {
		t.Fatalf("ten 0.1 steps = %v, want exactly 1", v)
	}
	for i := 9; i >= 0; i-- {
		v = r.StepBy(v, -1)
		if want := float64(i) / 10; v != want {
			t.Fatalf("stepping down = %v, want %v", v, want)
		}
	}
	if got := r.StepBy(0, -1); got != 0 {
		t.Fatalf("step below min = %v, want 0", got)
	}

	money := behavior.NumberRange{Min: -100, Max: 100, Step: 0.01}
	if got := money.StepBy(0.07, 2); got != 0.09 {
		t.Fatalf("0.07 + 2 cents = %v, want 0.09", got)
	}
}

func TestNumberRangeStepFromOffGrid(t *testing.T) {
	r := behavior.NumberRange{Min: 0, Max: 10, Step: 0.5}
	if got := r.StepBy(1.25, 1); got != 1.5 {
		t.Fatalf("up from 1.25 = %v, want 1.5", got)
	}
	if got := r.StepBy(1.25, -1); got != 1 {
		t.Fatalf("down from 1.25 = %v, want 1", got)
	}
	if got := r.StepBy(1.25, 2); got != 2 {
		t.Fatalf("two up from 1.25 = %v, want 2", got)
	}
	if got := r.StepBy(math.NaN(), 1); got != 0 {
		t.Fatalf("step from empty = %v, want 0", got)
	}
	if got := r.StepBy(42, -1); got != 10 {
		t.Fatalf("down from above max = %v, want 10", got)
	}
}

func TestNumberRangeLargeStepAndKeys(t *testing.T) {
	r := behavior.NumberRange{Min: 0, Max: 100, Step: 2}
	key := func(k string, shift bool) core.KeyEvent {
		ev := core.KeyEvent{Key: k}
		ev.Modifiers.Shift = shift
		return ev
	}
	tests := []struct {
		name string
		ev   core.KeyEvent
		axis behavior.Axis
		rtl  bool
		in   float64
		want float64
		ok   bool
	}{
		{"up", key("up", false), behavior.AxisBoth, false, 10, 12, true},
		{"down", key("down", false), behavior.AxisBoth, false, 10, 8, true},
		{"right", key("right", false), behavior.AxisBoth, false, 10, 12, true},
		{"right in rtl", key("right", false), behavior.AxisBoth, true, 10, 8, true},
		{"left in rtl", key("left", false), behavior.AxisHorizontal, true, 10, 12, true},
		{"shift up is large", key("up", true), behavior.AxisBoth, false, 10, 30, true},
		{"page up", key("pageup", false), behavior.AxisBoth, false, 10, 30, true},
		{"page down clamps", key("pagedown", false), behavior.AxisBoth, false, 10, 0, true},
		{"home", key("home", false), behavior.AxisBoth, false, 10, 0, true},
		{"end", key("end", false), behavior.AxisBoth, false, 10, 100, true},
		{"up on horizontal axis", key("up", false), behavior.AxisHorizontal, false, 10, 10, false},
		{"left on vertical axis", key("left", false), behavior.AxisVertical, false, 10, 10, false},
		{"other key", key("a", false), behavior.AxisBoth, false, 10, 10, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := r.Key(tt.ev, tt.in, tt.axis, tt.rtl)
			if got != tt.want || ok != tt.ok {
				t.Fatalf("Key = %v, %v, want %v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}

	ctrl := key("up", false)
	ctrl.Modifiers.Control = true
	if _, ok := r.Key(ctrl, 10, behavior.AxisBoth, false); ok {
		t.Fatal("Control+Up should not be taken")
	}
	open := behavior.NumberRange{Min: math.Inf(-1), Max: math.Inf(1)}
	if _, ok := open.Key(key("home", false), 3, behavior.AxisBoth, false); ok {
		t.Fatal("Home without a finite Min should not be taken")
	}
	custom := behavior.NumberRange{Min: 0, Max: 1, Step: 0.01, LargeStep: 0.1}
	if got := custom.LargeStepBy(0.25, 1); got != 0.35 {
		t.Fatalf("large step = %v, want 0.35", got)
	}
}

func TestNumberRangeFraction(t *testing.T) {
	r := behavior.NumberRange{Min: 20, Max: 70, Step: 5}
	if got := r.Fraction(45); got != 0.5 {
		t.Fatalf("Fraction(45) = %v, want 0.5", got)
	}
	if got := r.Percent(100); got != 100 {
		t.Fatalf("Percent above max = %v, want 100", got)
	}
	if got := r.FromFraction(0.33); got != 35 {
		t.Fatalf("FromFraction(0.33) = %v, want 35", got)
	}
	if got := r.FromFraction(2); got != 70 {
		t.Fatalf("FromFraction(2) = %v, want 70", got)
	}
	empty := behavior.NumberRange{Min: 5, Max: 1}
	if got := empty.Fraction(5); got != 0 {
		t.Fatalf("Fraction of an empty range = %v, want 0", got)
	}
	open := behavior.NumberRange{Min: 0, Max: math.Inf(1)}
	if got := open.Fraction(5); got != 0 {
		t.Fatalf("Fraction of an open range = %v, want 0", got)
	}
}

func TestNumberRangePrecision(t *testing.T) {
	tests := []struct {
		r    behavior.NumberRange
		want int
	}{
		{behavior.NumberRange{Step: 1}, 0},
		{behavior.NumberRange{Step: 0.1}, 1},
		{behavior.NumberRange{Min: 0.125, Step: 0.5}, 3},
		{behavior.NumberRange{Step: 1e-4}, 4},
		{behavior.NumberRange{Step: 1, LargeStep: 2.5}, 1},
	}
	for _, tt := range tests {
		if got := tt.r.Precision(); got != tt.want {
			t.Fatalf("%+v.Precision() = %d, want %d", tt.r, got, tt.want)
		}
	}
}

func TestNumberFormat(t *testing.T) {
	format := []struct {
		f    behavior.NumberFormat
		in   float64
		want string
	}{
		{behavior.NumberFormat{}, 3.6, "4"},
		{behavior.NumberFormat{Decimals: 2}, 1.005, "1.00"},
		{behavior.NumberFormat{Decimals: 2}, 0.1 + 0.2, "0.30"},
		{behavior.NumberFormat{Decimals: -1}, 0.1 + 0.2, "0.3"},
		{behavior.NumberFormat{Decimals: -1}, 1234567.5, "1234567.5"},
		{behavior.NumberFormat{Decimals: 1}, -0.04, "0.0"},
		{behavior.NumberFormat{Percent: true}, 0.256, "26%"},
		{behavior.NumberFormat{Percent: true, Decimals: 1}, 0.07, "7.0%"},
		{behavior.NumberFormat{}, math.NaN(), ""},
		{behavior.NumberFormat{}, math.Inf(1), ""},
	}
	for _, tt := range format {
		if got := tt.f.Format(tt.in); got != tt.want {
			t.Fatalf("%+v.Format(%v) = %q, want %q", tt.f, tt.in, got, tt.want)
		}
	}

	parse := []struct {
		f    behavior.NumberFormat
		in   string
		want float64
		ok   bool
	}{
		{behavior.NumberFormat{}, " 42 ", 42, true},
		{behavior.NumberFormat{}, "-1.5", -1.5, true},
		{behavior.NumberFormat{}, "−2", -2, true},
		{behavior.NumberFormat{}, "+.5", 0.5, true},
		{behavior.NumberFormat{}, "1.", 1, true},
		{behavior.NumberFormat{Percent: true}, "7%", 0.07, true},
		{behavior.NumberFormat{Percent: true}, "12.5", 0.125, true},
		{behavior.NumberFormat{}, "", 0, false},
		{behavior.NumberFormat{}, "-", 0, false},
		{behavior.NumberFormat{}, "1e3", 0, false},
		{behavior.NumberFormat{}, "Inf", 0, false},
		{behavior.NumberFormat{}, "1,000", 0, false},
		{behavior.NumberFormat{}, "--1", 0, false},
		{behavior.NumberFormat{}, "7%", 0, false},
	}
	for _, tt := range parse {
		got, ok := tt.f.Parse(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Fatalf("%+v.Parse(%q) = %v, %v, want %v, %v", tt.f, tt.in, got, ok, tt.want, tt.ok)
		}
	}

	partial := map[string]bool{"": true, "-": true, ".": true, "-.": true, "1.": true, "1-": false, "a": false, "1..2": false}
	for in, want := range partial {
		if got := (behavior.NumberFormat{}).Partial(in); got != want {
			t.Fatalf("Partial(%q) = %v, want %v", in, got, want)
		}
	}
}
