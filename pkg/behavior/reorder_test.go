package behavior_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type reorderLog struct {
	changes []behavior.ReorderChange[string]
	cancels []string
	starts  []string
}

type reorderSetup struct {
	opts     behavior.ReorderOptions[string]
	disabled []string
	selected []string
	style    core.Style
	item     core.Style
	scroll   *core.Ref
}

func reorderList(log *reorderLog, setup reorderSetup, out **behavior.Reorder[string]) func(cx *core.Scope) core.Node {
	return func(cx *core.Scope) core.Node {
		opts := setup.opts
		user := opts.OnChange
		opts.OnChange = func(c behavior.ReorderChange[string]) {
			log.changes = append(log.changes, c)
			if user != nil {
				user(c)
			}
		}
		opts.OnCancel = func(keys []string, r behavior.Reason) {
			log.cancels = append(log.cancels, strings.Join(keys, "+")+":"+r.String())
		}
		opts.OnDragStart = func(keys []string, r behavior.Reason) {
			log.starts = append(log.starts, strings.Join(keys, "+")+":"+r.String())
		}
		if setup.selected != nil {
			opts.Selected = func() []string { return setup.selected }
		}
		r := behavior.NewReorder(cx, opts)
		*out = r
		item := setup.item
		if item.Height == (core.Length{}) {
			item = core.Style{Height: core.Pt(40)}
		}
		list := core.View{
			TestID: "list",
			Style:  setup.style,
			Children: []core.Node{
				core.Each(r.Order, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
					key := k()
					off := slices.Contains(setup.disabled, key)
					return r.Bind(cx, core.View{
						TestID:    key,
						Label:     strings.ToUpper(key),
						Style:     item,
						Focusable: func() bool { return true },
						OnPress:   func(core.PressEvent) {},
					}, key, behavior.ReorderItem{Disabled: func() bool { return off }})
				}),
				r.Keys(),
			},
		}
		if setup.scroll != nil {
			return core.Scroll{Ref: setup.scroll, TestID: "scroll", Style: core.Style{Height: core.Pt(200)}, Children: []core.Node{list}}
		}
		return list
	}
}

func order(app *nsgotest.App) []string {
	var out []string
	for _, c := range app.Find("id:list").Children {
		if c.Props.TestID != "" {
			out = append(out, c.Props.TestID)
		}
	}
	return out
}

func TestReorderKeyboard(t *testing.T) {
	var (
		log reorderLog
		r   *behavior.Reorder[string]
	)
	setup := reorderSetup{opts: behavior.ReorderOptions[string]{Default: []string{"a", "b", "c", "d"}, Label: strings.ToUpper}}
	app := nsgotest.Start(t, reorderList(&log, setup, &r), contract.Desktop)

	app.Focus("id:b")
	app.Key("space")
	if keys, ok := r.Dragging(); !ok || !slices.Equal(keys, []string{"b"}) {
		t.Fatalf("Space should pick b up, got %v %v", keys, ok)
	}
	app.Key("down")
	if got := order(app); !slices.Equal(got, []string{"a", "c", "b", "d"}) {
		t.Fatalf("Down moves b live, got %v", got)
	}
	contract.CheckFocus(t, app, "id:b")
	app.Key("end")
	app.Key("home")
	app.Key("space")
	want := []string{"b", "a", "c", "d"}
	if got := order(app); !slices.Equal(got, want) {
		t.Fatalf("order after drop = %v, want %v", got, want)
	}
	contract.CheckFocus(t, app, "id:b")
	if len(log.changes) != 1 || log.changes[0].Reason != behavior.ReasonMoveKey || log.changes[0].From != 1 || log.changes[0].To != 0 {
		t.Fatalf("changes = %+v", log.changes)
	}
	contract.Announced(t, app,
		"Picked up B, position 2 of 4. Use the arrow keys to move, Space to drop, Escape to cancel.",
		"B, position 3 of 4.",
		"B, position 4 of 4.",
		"B, position 1 of 4.",
		"Dropped B at position 1 of 4.",
	)

	// Escape and Tab put it back.
	app.Key("space")
	app.Key("down")
	app.Key("escape")
	if got := order(app); !slices.Equal(got, want) {
		t.Fatalf("Escape should put b back, got %v", got)
	}
	contract.Announced(t, app, "Moved B back to position 1 of 4.")
	app.Key("space")
	app.Key("down")
	app.Key("tab")
	if got := order(app); !slices.Equal(got, want) || len(log.changes) != 1 {
		t.Fatalf("Tab should put b back, got %v %+v", got, log.changes)
	}
	if !slices.Equal(log.cancels, []string{"b:escapeKey", "b:focusOut"}) {
		t.Fatalf("cancels = %v", log.cancels)
	}

	// Imperative moves skip the drag.
	moved := false
	app.Post(func() { moved = r.Move([]string{"d"}, 0) })
	app.Settle()
	if !moved || !slices.Equal(order(app), []string{"d", "b", "a", "c"}) {
		t.Fatalf("Move: %v", order(app))
	}
	if got := log.changes[len(log.changes)-1]; got.Reason != behavior.ReasonImperative || got.From != 3 || got.To != 0 {
		t.Fatalf("imperative change %+v", got)
	}
}

func TestReorderDisabledStayAndGroups(t *testing.T) {
	var (
		log reorderLog
		r   *behavior.Reorder[string]
	)
	setup := reorderSetup{
		opts:     behavior.ReorderOptions[string]{Default: []string{"a", "b", "pin", "c", "d"}},
		disabled: []string{"pin"},
		selected: []string{"a", "c"},
	}
	app := nsgotest.Start(t, reorderList(&log, setup, &r), contract.Desktop)

	// A disabled item cannot be picked up.
	app.Focus("id:pin")
	app.Key("space")
	if _, ok := r.Dragging(); ok {
		t.Fatal("picked up a disabled item")
	}

	// a and c are selected: picking up c carries a, and pin keeps index 2.
	app.Focus("id:c")
	app.Key("space")
	if keys, _ := r.Dragging(); !slices.Equal(keys, []string{"a", "c"}) {
		t.Fatalf("group = %v", keys)
	}
	app.Key("end")
	if got := order(app); !slices.Equal(got, []string{"b", "d", "pin", "a", "c"}) {
		t.Fatalf("End moved the group to %v", got)
	}
	app.Key("enter")
	if c := log.changes[0]; !slices.Equal(c.Keys, []string{"a", "c"}) || c.From != 0 || c.To != 3 {
		t.Fatalf("change %+v", c)
	}
	contract.Announced(t, app, "Dropped 2 items at position 4 of 5.")
}

func TestReorderPointer(t *testing.T) {
	var (
		log reorderLog
		r   *behavior.Reorder[string]
	)
	setup := reorderSetup{opts: behavior.ReorderOptions[string]{Default: []string{"a", "b", "c", "d"}}}
	app := nsgotest.Start(t, reorderList(&log, setup, &r), contract.Desktop)

	// Below the threshold nothing moves.
	contract.Drag(app, "id:a", contract.By(core.Point{Y: 2}))
	if len(log.starts) != 0 {
		t.Fatalf("a short drag started: %v", log.starts)
	}

	// Moving a's middle past c's moves it after c, the others making room
	// during the drag.
	f := app.Touch("id:a", core.Point{X: 10, Y: 20})
	f.Move(core.Point{X: 10, Y: 110})
	if got := order(app); !slices.Equal(got, []string{"b", "c", "a", "d"}) {
		t.Fatalf("live order %v", got)
	}
	if !r.IsDragging("a") {
		t.Fatal("a should be dragged")
	}
	f.Lift()
	if len(log.changes) != 1 || log.changes[0].Reason != behavior.ReasonDrag || log.changes[0].To != 2 {
		t.Fatalf("changes %+v", log.changes)
	}

	// Escape cancels and puts it back.
	f = app.Touch("id:d", core.Point{X: 10, Y: 20})
	f.Move(core.Point{X: 10, Y: -100})
	app.Key("escape")
	f.Move(core.Point{X: 10, Y: -110})
	f.Lift()
	if got := order(app); !slices.Equal(got, []string{"b", "c", "a", "d"}) || len(log.changes) != 1 {
		t.Fatalf("escape: %v %+v", got, log.changes)
	}
	if !slices.Equal(log.cancels, []string{"d:escapeKey"}) {
		t.Fatalf("cancels %v", log.cancels)
	}
}

func TestReorderHorizontalRTLAndGrid(t *testing.T) {
	var (
		log reorderLog
		r   *behavior.Reorder[string]
	)
	setup := reorderSetup{
		opts:  behavior.ReorderOptions[string]{Layout: behavior.ReorderHorizontal, Default: []string{"a", "b", "c"}},
		style: core.Style{Direction: core.Row},
		item:  core.Style{Width: core.Pt(60), Height: core.Pt(40)},
	}
	env := contract.Desktop
	app := nsgotest.Start(t, reorderList(&log, setup, &r), env)
	app.Focus("id:a")
	app.Key("space")
	app.Key("right")
	app.Key("space")
	if got := order(app); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("right moved to %v", got)
	}
	rtl := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true}
	app.SetEnvironment(rtl)
	app.Key("space")
	app.Key("left") // forward in RTL
	app.Key("space")
	if got := order(app); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Fatalf("left in RTL moved to %v", got)
	}
	// A pointer dragging a toward the physical right goes earlier in RTL.
	contract.Drag(app, "id:a", contract.By(core.Point{X: 130}))
	if got := order(app); !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Fatalf("RTL pointer drag moved to %v", got)
	}

	var grid *behavior.Reorder[string]
	glog := reorderLog{}
	gsetup := reorderSetup{
		opts:  behavior.ReorderOptions[string]{Layout: behavior.ReorderGrid, Default: []string{"a", "b", "c", "d", "e", "f", "g"}},
		style: core.Style{Direction: core.Row, Wrap: core.Wrap, Width: core.Pt(180)},
		item:  core.Style{Width: core.Pt(60), Height: core.Pt(40)},
	}
	gapp := nsgotest.Start(t, reorderList(&glog, gsetup, &grid), contract.Desktop)
	gapp.Focus("id:b")
	gapp.Key("space")
	gapp.Key("down") // a row is three items
	if got := order(gapp); !slices.Equal(got, []string{"a", "c", "d", "e", "b", "f", "g"}) {
		t.Fatalf("Down in a grid moved to %v", got)
	}
	gapp.Key("down")
	gapp.Key("up")
	gapp.Key("right")
	gapp.Key("enter")
	if got := order(gapp); !slices.Equal(got, []string{"a", "c", "d", "e", "b", "f", "g"}) {
		t.Fatalf("grid order %v", got)
	}
	// A pointer dropping b on the first row's middle.
	contract.Drag(gapp, "id:b", contract.To("id:c"))
	if got := order(gapp); got[1] != "b" && got[2] != "b" {
		t.Fatalf("grid pointer drag moved to %v", got)
	}
}

func TestReorderControlledSettles(t *testing.T) {
	var (
		log   reorderLog
		r     *behavior.Reorder[string]
		value *core.Signal[[]string]
		saves []func()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		value = core.NewSignalFunc(cx, []string{"a", "b", "c"}, slices.Equal[[]string])
		setup := reorderSetup{opts: behavior.ReorderOptions[string]{
			Value: value.Get,
			// The store takes the order a moment later, as a server would.
			OnChange: func(c behavior.ReorderChange[string]) {
				saves = append(saves, func() { value.Set(c.Order) })
			},
		}}
		return reorderList(&log, setup, &r)(cx)
	}, contract.Desktop)

	app.Focus("id:a")
	app.Key("space")
	app.Key("down")
	app.Key("space")
	if got := order(app); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("the dropped order should show while it saves, got %v", got)
	}
	app.Advance(200 * time.Millisecond)
	app.Post(saves[0])
	app.Settle()
	if got := order(app); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("saved order %v", got)
	}

	// A store that never takes the order puts the items back after Settle.
	app.Focus("id:c")
	app.Key("space")
	app.Key("home")
	app.Key("space")
	if got := order(app); got[0] != "c" {
		t.Fatalf("dropped order %v", got)
	}
	app.Advance(1100 * time.Millisecond)
	if got := order(app); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("a rejected order should go back, got %v", got)
	}
}

func TestReorderAutoScroll(t *testing.T) {
	var (
		log reorderLog
		r   *behavior.Reorder[string]
	)
	var keys []string
	for _, c := range "abcdefghijkl" {
		keys = append(keys, string(c))
	}
	scroll := new(core.Ref)
	setup := reorderSetup{opts: behavior.ReorderOptions[string]{Default: keys, Scroll: scroll}, scroll: scroll}
	app := nsgotest.Start(t, reorderList(&log, setup, &r), contract.Desktop)
	f := app.Touch("id:a", core.Point{X: 10, Y: 20})
	f.Move(core.Point{X: 10, Y: 190})
	f.Hold(time.Second)
	if off := app.Find("id:scroll").Offset.Y; off <= 0 {
		t.Fatalf("holding near the bottom edge should scroll, offset %v", off)
	}
	f.Lift()
	if len(log.changes) != 1 || log.changes[0].To <= 4 {
		t.Fatalf("the drop should follow the scrolled items: %+v", log.changes)
	}
}
