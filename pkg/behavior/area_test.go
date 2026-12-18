package behavior_test

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type areaLog struct{ changes, commits []string }

func (l *areaLog) add(to *[]string) func(behavior.AreaValue, behavior.Reason) {
	return func(v behavior.AreaValue, r behavior.Reason) {
		*to = append(*to, formatArea(v)+":"+r.String())
	}
}

func formatArea(v behavior.AreaValue) string {
	return fmt.Sprintf("%g,%g", v.X, v.Y)
}

func picker(t *testing.T, opts behavior.AreaOptions, env ...nsgotest.Option) (*nsgotest.App, *behavior.Area, *areaLog) {
	t.Helper()
	log := &areaLog{}
	var a *behavior.Area
	opts.OnChange = log.add(&log.changes)
	opts.OnCommit = log.add(&log.commits)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		a = behavior.NewArea(cx, opts)
		return a.BindSurface(core.View{
			TestID: "surface",
			Style:  core.Style{Width: core.Pt(200), Height: core.Pt(100)},
			Children: []core.Node{a.BindThumb(core.View{
				TestID: "thumb", Label: "Saturation and brightness",
				StyleFunc: func() core.Style {
					x, y := a.ThumbAt()
					return core.Style{Position: core.Absolute, Left: core.Pt(core.Points(x*200) - 5), Top: core.Pt(core.Points(y*100) - 5), Width: core.Pt(10), Height: core.Pt(10)}
				},
			})},
		})
	}, append([]nsgotest.Option{contract.Desktop}, env...)...)
	return app, a, log
}

func TestAreaPointerSetsAndCommitsAtTheEnd(t *testing.T) {
	app, a, log := picker(t, behavior.AreaOptions{Default: behavior.AreaValue{X: 0.5, Y: 0.5}, XLabel: "Saturation", YLabel: "Brightness"})

	// A press sets the value where it lands: y grows upward.
	app.PressAt("id:surface", core.Point{X: 50, Y: 20})
	if v := a.Value(); v != (behavior.AreaValue{X: 0.25, Y: 0.8}) {
		t.Fatalf("press: %v", v)
	}
	contract.CheckFocus(t, app, "id:thumb")
	if got := app.Find("id:thumb").Props.Value.Text; got != "Saturation 25%, Brightness 80%" {
		t.Fatalf("value text %q", got)
	}

	// A drag changes it live and commits once.
	log.changes, log.commits = nil, nil
	app.DragAt("id:surface", core.Point{X: 100, Y: 50}, core.Point{X: 40, Y: 0}, core.Point{X: 60, Y: -25})
	if v := a.Value(); v != (behavior.AreaValue{X: 0.8, Y: 0.75}) {
		t.Fatalf("drag: %v", v)
	}
	if len(log.changes) < 2 || !slices.Equal(log.commits, []string{"0.8,0.75:drag"}) {
		t.Fatalf("drag changes %v commits %v", log.changes, log.commits)
	}
}

func TestAreaKeys(t *testing.T) {
	app, a, log := picker(t, behavior.AreaOptions{
		Default: behavior.AreaValue{X: 50, Y: 50},
		X:       func() number.Range { return number.Range{Min: 0, Max: 100, Step: 1} },
		Y:       func() number.Range { return number.Range{Min: 0, Max: 100, Step: 1} },
	})
	app.Focus("id:thumb")
	for _, k := range []string{"right", "up", "shift+left", "pageup", "pagedown", "pagedown", "home"} {
		app.Key(k)
	}
	if v := a.Value(); v != (behavior.AreaValue{X: 0, Y: 41}) {
		t.Fatalf("keys: %v", v)
	}
	app.Key("end")
	if v := a.Value(); v.X != 100 {
		t.Fatalf("end: %v", v)
	}
	want := []string{"51,50:stepKey", "51,51:stepKey", "41,51:stepKey", "41,61:stepKey", "41,51:stepKey", "41,41:stepKey", "0,41:stepKey", "100,41:stepKey"}
	if !slices.Equal(log.commits, want) {
		t.Fatalf("commits %v", log.commits)
	}

	// Set snaps, clamps and does not commit.
	app.Post(func() { a.Set(behavior.AreaValue{X: 12.4, Y: 400}, 0) })
	app.Settle()
	if v := a.Value(); v != (behavior.AreaValue{X: 12, Y: 100}) || len(log.commits) != len(want) {
		t.Fatalf("set: %v commits %v", v, log.commits)
	}
	if last := log.changes[len(log.changes)-1]; last != "12,100:imperative" {
		t.Fatalf("set reason %q", last)
	}
}

func TestAreaMirrorsXInRTL(t *testing.T) {
	app, a, _ := picker(t, behavior.AreaOptions{}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true}))
	// x grows from the right.
	app.PressAt("id:surface", core.Point{X: 150, Y: 99.6})
	if v := a.Value(); math.Abs(v.X-0.25) > 1e-9 || v.Y != 0 {
		t.Fatalf("rtl press: %v", v)
	}
	app.Focus("id:thumb")
	app.Key("left")
	if v := a.Value(); math.Abs(v.X-0.26) > 1e-9 {
		t.Fatalf("rtl left: %v", v)
	}
	if left, _ := a.ThumbAt(); math.Abs(left-0.74) > 1e-9 {
		t.Fatalf("thumb at %v", left)
	}
}

func TestAreaDisabled(t *testing.T) {
	app, a, log := picker(t, behavior.AreaOptions{Disabled: func() bool { return true }})
	app.PressAt("id:surface", core.Point{X: 50, Y: 20})
	app.Drag("id:surface", core.Point{X: 50})
	if v := a.Value(); v != (behavior.AreaValue{}) || len(log.changes) != 0 {
		t.Fatalf("disabled: %v %v", v, log.changes)
	}
}
