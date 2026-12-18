package behavior_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestUndoStackUndoesAndRedoes(t *testing.T) {
	var u *behavior.UndoStack[[]string]
	var shapes *core.Signal[[]string]
	var restored []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		shapes = core.NewSignalFunc(cx, []string{}, slices.Equal[[]string])
		u = behavior.NewUndoStack(cx, behavior.UndoOptions[[]string]{
			Initial: []string{},
			Equal:   slices.Equal[[]string],
			OnRestore: func(s []string, r behavior.Reason) {
				shapes.Set(s)
				restored = append(restored, r.String())
			},
		})
		return core.View{TestID: "canvas", Focusable: func() bool { return true }, Style: core.Style{Height: core.Pt(100)},
			Children: []core.Node{u.Keys()}}
	}, contract.Desktop)
	add := func(name string) {
		next := append(slices.Clone(shapes.GetUntracked()), name)
		shapes.Set(next)
		u.Record(next, "Add "+name)
	}
	app.Post(func() { add("circle"); add("square") })
	app.Settle()
	if !u.CanUndo() || u.CanRedo() || u.UndoLabel() != "Add square" {
		t.Fatalf("after two adds: undo %v redo %v %q", u.CanUndo(), u.CanRedo(), u.UndoLabel())
	}
	// Mod+Z undoes and announces the step.
	app.Focus("id:canvas")
	app.Key("mod+z")
	if got := shapes.GetUntracked(); !slices.Equal(got, []string{"circle"}) {
		t.Fatalf("undo: %v", got)
	}
	contract.Announced(t, app, "Undo Add square")
	if u.RedoLabel() != "Add square" {
		t.Fatalf("redo label %q", u.RedoLabel())
	}
	// Mod+Shift+Z redoes.
	app.Key("mod+shift+z")
	if got := shapes.GetUntracked(); !slices.Equal(got, []string{"circle", "square"}) {
		t.Fatalf("redo: %v", got)
	}
	contract.Announced(t, app, "Redo Add square")
	// A record after an undo drops what could be redone.
	app.Key("mod+z")
	app.Post(func() { add("star") })
	app.Settle()
	if u.CanRedo() || u.UndoLabel() != "Add star" {
		t.Fatal("a new record kept the redo")
	}
	app.Key("mod+z")
	app.Key("mod+z")
	if got := shapes.GetUntracked(); len(got) != 0 || u.CanUndo() {
		t.Fatalf("undo to the start: %v", got)
	}
	// With nothing left Mod+Z does nothing.
	app.Key("mod+z")
	if want := []string{"undo", "redo", "undo", "undo", "undo"}; !slices.Equal(restored, want) {
		t.Fatalf("restores %v, want %v", restored, want)
	}
}

func TestUndoStackMergesAGroupAndCaps(t *testing.T) {
	var u *behavior.UndoStack[int]
	var got []int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		u = behavior.NewUndoStack(cx, behavior.UndoOptions[int]{
			Max: 2, MergeWithin: time.Second,
			Equal:     func(a, b int) bool { return a == b },
			OnRestore: func(v int, _ behavior.Reason) { got = append(got, v) },
		})
		return core.View{}
	})
	// Three nudges within a second make one step.
	app.Post(func() {
		u.RecordGroup(1, "Nudge", "nudge")
		u.RecordGroup(2, "Nudge", "nudge")
	})
	app.Advance(500 * time.Millisecond)
	app.Post(func() { u.RecordGroup(3, "Nudge", "nudge") })
	app.Settle()
	app.Post(func() { u.Undo() })
	app.Settle()
	if !slices.Equal(got, []int{0}) || u.CanUndo() {
		t.Fatalf("merged undo: %v", got)
	}
	// A record equal to the present is dropped.
	app.Post(func() {
		if u.Record(0, "Same") {
			t.Error("recorded an unchanged state")
		}
	})
	app.Settle()
	// Max keeps the latest steps.
	got = nil
	app.Post(func() {
		u.Record(10, "a")
		u.Record(20, "b")
		u.Record(30, "c")
		for u.Undo() {
		}
	})
	app.Settle()
	if !slices.Equal(got, []int{20, 10}) {
		t.Fatalf("capped undo: %v", got)
	}
}

func TestUndoStackRedoKeyOffApple(t *testing.T) {
	var u *behavior.UndoStack[int]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		u = behavior.NewUndoStack(cx, behavior.UndoOptions[int]{OnRestore: func(int, behavior.Reason) {}})
		return core.View{TestID: "c", Focusable: func() bool { return true }, Style: core.Style{Height: core.Pt(10)}, Children: []core.Node{u.Keys()}}
	}, contract.OtherDesktop)
	app.Post(func() { u.Record(1, "One") })
	app.Settle()
	app.Focus("id:c")
	app.Key("ctrl+z")
	app.Key("ctrl+y")
	if u.Present() != 1 {
		t.Fatalf("Control+Y did not redo: %v", u.Present())
	}
}
