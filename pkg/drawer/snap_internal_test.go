package drawer

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestSnapPointString(t *testing.T) {
	for _, c := range []struct {
		s    SnapPoint
		want string
	}{{Fraction(0.5), "50%"}, {Pt(200), "200pt"}, {SnapContent, "content"}, {SnapPoint{}, ""}} {
		if got := c.s.String(); got != c.want {
			t.Errorf("%#v.String() = %q, want %q", c.s, got, c.want)
		}
	}
}

func TestGeometryStops(t *testing.T) {
	g := geometry{panel: 600, viewport: 800, content: 150}
	stops := g.stops([]SnapPoint{Fraction(1), Pt(300), SnapContent, Fraction(0.5)})
	want := []core.Points{150, 300, 400, 600}
	for i, s := range stops {
		if s.shown != want[i] {
			t.Fatalf("stops = %+v, want shown %v", stops, want)
		}
	}
	if got := g.stops(nil); len(got) != 1 || got[0].shown != 600 {
		t.Fatalf("stops without snap points = %+v", got)
	}
	if got := (geometry{panel: 600}).resolve(SnapContent); got != 600 {
		t.Fatalf("content of an unmeasured panel = %v", got)
	}
}

func TestSettle(t *testing.T) {
	stops := geometry{panel: 600, viewport: 800}.stops([]SnapPoint{Pt(200), Pt(400), Pt(600)})
	for _, c := range []struct {
		name         string
		shown, speed core.Points
		canClose     bool
		want         int
	}{
		{"rest near the middle", 390, 0, true, 1},
		{"rest near the top", 560, 0, true, 2},
		{"slightly below the smallest", 170, 0, true, 0},
		{"a quarter below the smallest", 140, 0, true, -1},
		{"flicked toward the side below the smallest", 190, 400, true, -1},
		{"flicked toward the side from the middle", 400, 500, true, 0},
		{"flicked open from the smallest", 210, -500, true, 1},
		{"may not close", 20, 900, false, 0},
	} {
		if got := settle(stops, c.shown, c.speed, c.canClose); got != c.want {
			t.Errorf("%s: settle(%v, %v) = %d, want %d", c.name, c.shown, c.speed, got, c.want)
		}
	}
}
