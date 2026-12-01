package resizable

import "testing"

func TestNormalize(t *testing.T) {
	lims := []limits{{min: 10, max: 60}, {min: 20, max: 100}, {min: 0, max: 100, collapsible: true, collapsed: 0}}
	for _, tc := range []struct {
		in, want []float64
	}{
		{[]float64{30, 40, 30}, []float64{30, 40, 30}},
		{[]float64{80, 10, 10}, []float64{60, 30, 10}},
		{[]float64{5, 5, 5}, []float64{60, 35, 5}},
		{[]float64{50, 50, 50}, []float64{50, 50, 0}},
	} {
		if got := normalize(tc.in, lims); !sameLayout(got, tc.want) {
			t.Errorf("normalize(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if normalize([]float64{50, 50}, lims) != nil {
		t.Error("a layout of the wrong length must not normalize")
	}
}

func TestResize(t *testing.T) {
	plain := []limits{{min: 10, max: 90}, {min: 10, max: 90}}
	side := []limits{{min: 20, max: 50, collapsible: true, collapsed: 4}, {min: 30, max: 100}}
	three := []limits{{min: 10, max: 100}, {min: 10, max: 100}, {min: 10, max: 100}}
	for _, tc := range []struct {
		name   string
		layout []float64
		lims   []limits
		h      int
		delta  float64
		m      mode
		want   []float64
	}{
		{"grow before", []float64{50, 50}, plain, 0, 10, modePointer, []float64{60, 40}},
		{"stop at max", []float64{50, 50}, plain, 0, 60, modePointer, []float64{90, 10}},
		{"stop at min", []float64{50, 50}, plain, 0, -60, modePointer, []float64{10, 90}},
		{"cascade", []float64{40, 30, 30}, three, 0, 40, modePointer, []float64{80, 10, 10}},
		{"cascade back", []float64{30, 30, 40}, three, 1, -40, modePointer, []float64{10, 10, 80}},
		{"pointer keeps min short of half", []float64{30, 70}, side, 0, -15, modePointer, []float64{20, 80}},
		{"pointer collapses past half", []float64{30, 70}, side, 0, -18, modePointer, []float64{4, 96}},
		{"pointer expands past half", []float64{4, 96}, side, 0, 9, modePointer, []float64{20, 80}},
		{"pointer stays collapsed short of half", []float64{4, 96}, side, 0, 7, modePointer, []float64{4, 96}},
		{"step stops at min", []float64{25, 75}, side, 0, -10, modeStep, []float64{20, 80}},
		{"step collapses from min", []float64{20, 80}, side, 0, -5, modeStep, []float64{4, 96}},
		{"step expands to min", []float64{4, 96}, side, 0, 5, modeStep, []float64{20, 80}},
		{"bound collapses", []float64{40, 60}, side, 0, -200, modeBound, []float64{4, 96}},
		{"bound max", []float64{40, 60}, side, 0, 200, modeBound, []float64{50, 50}},
		{"bad handle", []float64{50, 50}, plain, 1, 10, modePointer, []float64{50, 50}},
	} {
		if got := resize(tc.layout, tc.lims, tc.h, tc.delta, tc.m); !sameLayout(got, tc.want) {
			t.Errorf("%s: resize(%v, %d, %v) = %v, want %v", tc.name, tc.layout, tc.h, tc.delta, got, tc.want)
		}
	}
}

func TestSizePercent(t *testing.T) {
	if got := Points(100).percent(400, 0); got != 25 {
		t.Errorf("100pt of 400 = %v%%, want 25", got)
	}
	if got := Points(100).percent(0, 7); got != 7 {
		t.Errorf("points with nothing measured = %v, want the fallback", got)
	}
	if got := (Size{}).percent(400, 3); got != 3 || (Size{}).IsSet() {
		t.Errorf("unset size = %v, want the fallback", got)
	}
	if got := Percent(140).percent(400, 0); got != 100 {
		t.Errorf("Percent(140) = %v, want 100", got)
	}
}
