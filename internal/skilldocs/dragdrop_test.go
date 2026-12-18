package skilldocs

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Tasks is a list whose order the app stores: a drag moves the rows as it
// goes, and the dropped order shows until save stores it.
func Tasks(cx *core.Scope, order func() []string, save func([]string)) core.Node {
	r := behavior.NewReorder(cx, behavior.ReorderOptions[string]{
		Value: order, // controlled; Default for uncontrolled
		OnChange: func(c behavior.ReorderChange[string]) {
			save(c.Order) // c.Reason: ReasonDrag, ReasonMoveKey or ReasonImperative
		},
	})
	rf := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisVertical})
	return core.View{Label: "Tasks", Children: []core.Node{
		// Render from Order, keyed, so a row keeps its view as it moves.
		core.Each(r.Order, func(k string) string { return k }, func(cx *core.Scope, k func() string, _ func() int) core.Node {
			key := k()
			v := rf.Bind(cx, core.View{
				Label: key, TestID: key, OnPress: func(core.PressEvent) {},
				Style:    core.Style{Height: core.Pt(32)},
				Children: []core.Node{core.Text{Content: key}},
			}, behavior.RovingItem{Current: func() bool { return r.IsDragging(key) }})
			// Bind last, so Space and the arrows reach the drag first.
			return r.Bind(cx, v, key, behavior.ReorderItem{})
		}),
		rf.Keys(),
		r.Keys(), // Escape cancels a pointer drag
		behavior.DragPreview{Drag: r.Drag(), Content: func(cx *core.Scope) core.Node {
			keys, _ := r.Dragging()
			return core.Text{Content: keys[0]}
		}},
	}}
}

func TestTasksReorder(t *testing.T) {
	var saved []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		order := core.NewSignalFunc(cx, []string{"a", "b", "c"}, slices.Equal[[]string])
		return Tasks(cx, order.Get, func(o []string) { saved = o; order.Set(o) })
	}, contract.Desktop)
	app.Focus("id:a")
	app.Key("space")
	app.Key("down")
	app.Key("space")
	contract.Drag(app, "id:c", contract.By(core.Point{Y: -70}))
	if !slices.Equal(saved, []string{"c", "b", "a"}) {
		t.Fatalf("saved %v", saved)
	}
}
