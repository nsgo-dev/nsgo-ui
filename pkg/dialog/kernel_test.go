package dialog_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// nested renders a dialog holding a second dialog, recording both
// dialogs' changes and the states their parts read.
type nested struct {
	app            *nsgotest.App
	changes        []string
	outer, inner   primitive.PopupState
	outerC, innerC *dialog.Controller
}

func startNested(t *testing.T) *nested {
	n := &nested{outerC: dialog.NewController(), innerC: dialog.NewController()}
	record := func(name string) func(bool, *primitive.Details) {
		return func(open bool, d *primitive.Details) {
			state := "closed"
			if open {
				state = "open"
			}
			n.changes = append(n.changes, name+":"+state+":"+d.Reason.String())
		}
	}
	n.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			dialog.Root{Label: "Outer", Controller: n.outerC, OnOpenChange: record("outer"), Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "outer-trigger", Children: text("Outer")}},
				dialog.Backdrop{View: core.View{TestID: "outer-backdrop"}},
				dialog.Content{View: core.View{TestID: "outer", Class: "data-nested-open:opacity-50", Style: core.Style{Width: core.Pt(300), Height: core.Pt(200)}, Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node { n.outer = dialog.StateOf(cx); return nil }),
					dialog.Root{Label: "Inner", Controller: n.innerC, OnOpenChange: record("inner"), Children: []core.Node{
						dialog.Trigger{View: core.View{TestID: "inner-trigger", Children: text("Inner")}},
						dialog.Content{View: core.View{TestID: "inner", Class: "data-nested:opacity-25", Style: core.Style{Width: core.Pt(100), Height: core.Pt(80)}, Children: []core.Node{
							core.Dynamic(func(cx *core.Scope) core.Node { n.inner = dialog.StateOf(cx); return nil }),
							dialog.Close{View: core.View{TestID: "inner-close", Children: text("Done")}},
						}}},
					}},
				}}},
			}},
		}}
	}, contract.Desktop)
	return n
}

func (n *nested) shown(id string) bool { return n.app.Exists("id:" + id) }

func TestNestedDialogsEscapeClosesTopmostOnly(t *testing.T) {
	n := startNested(t)
	app := n.app
	app.Press("id:outer-trigger")
	app.Press("id:inner-trigger")
	if !n.shown("outer") || !n.shown("inner") {
		t.Fatal("nested dialogs did not open")
	}
	if !n.inner.Nested() || n.outer.Nested() || n.outer.NestedOpen() != 1 || n.inner.NestedOpen() != 0 {
		t.Fatalf("nested=%v/%v nestedOpen=%d/%d", n.outer.Nested(), n.inner.Nested(), n.outer.NestedOpen(), n.inner.NestedOpen())
	}
	if n.outer.StackIndex() != 0 || n.inner.StackIndex() != 1 {
		t.Fatalf("stack index = %d, %d", n.outer.StackIndex(), n.inner.StackIndex())
	}
	if o, i := app.Find("id:outer").Style.Opacity, app.Find("id:inner").Style.Opacity; o != 0.5 || i != 0.25 {
		t.Fatalf("nested-open and nested data states: opacity %v, %v", o, i)
	}
	app.Key("escape")
	if !n.shown("outer") || n.shown("inner") {
		t.Fatal("Escape should close the inner dialog only")
	}
	if n.outer.NestedOpen() != 0 || n.inner.StackIndex() != -1 {
		t.Fatalf("after Escape nestedOpen=%d index=%d", n.outer.NestedOpen(), n.inner.StackIndex())
	}
	app.Key("escape")
	if n.shown("outer") {
		t.Fatal("second Escape did not close the outer dialog")
	}
}

func TestClosingParentDialogClosesChild(t *testing.T) {
	n := startNested(t)
	app := n.app
	var inner []dialog.Result
	app.Post(func() {
		_ = n.outerC.Open(nil, nil)
		_ = n.innerC.Open(nil, func(r dialog.Result) { inner = append(inner, r) })
	})
	app.Settle()
	if !n.shown("inner") {
		t.Fatal("controller did not open the inner dialog")
	}
	app.Post(func() { _ = n.outerC.Close("done") })
	app.Settle()
	if n.shown("outer") || n.shown("inner") || n.innerC.IsOpen() {
		t.Fatal("closing the outer dialog left the inner one open")
	}
	want := []string{"outer:open:imperative", "inner:open:imperative", "outer:closed:imperative", "inner:closed:imperative"}
	if !slices.Equal(n.changes, want) {
		t.Fatalf("changes = %v, want %v", n.changes, want)
	}
	if len(inner) != 1 || inner[0].Reason != behavior.ReasonImperative {
		t.Fatalf("inner results = %+v", inner)
	}
}

// harnessWith renders one dialog configured by root with a page button
// beside it and no Backdrop unless backdrop.
type single struct {
	app        *nsgotest.App
	changes    []string
	attempts   []string
	pressed    int
	name, page *core.Ref
}

func startSingle(t *testing.T, root dialog.Root, backdrop bool) *single {
	return startWith(t, &single{name: new(core.Ref), page: new(core.Ref)}, root, backdrop)
}

func startWith(t *testing.T, h *single, root dialog.Root, backdrop bool) *single {
	root.Label = "Edit"
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		h.changes = append(h.changes, state+":"+d.Reason.String())
	}
	if root.OnDismissAttempt == nil {
		root.OnDismissAttempt = func(r behavior.Reason) { h.attempts = append(h.attempts, r.String()) }
	}
	children := []core.Node{dialog.Trigger{Shortcut: "mod+j", View: core.View{TestID: "trigger", Children: text("Edit")}}}
	if backdrop {
		children = append(children, dialog.Backdrop{View: core.View{TestID: "backdrop"}})
	}
	children = append(children, dialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(100), Height: core.Pt(60)}, Children: []core.Node{
		core.Input{TestID: "name", Ref: h.name, Label: "Name"},
		dialog.Close{View: core.View{TestID: "close", Children: text("Done")}},
	}}})
	root.Children = children
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			core.View{TestID: "page", Ref: h.page, Role: core.RoleButton, OnPress: func(core.PressEvent) { h.pressed++ }, Children: text("Page")},
			root,
		}}
	}, contract.Desktop)
	return h
}

func (h *single) shown() bool { return h.app.Exists("id:panel") }

func TestNonDismissibleDialog(t *testing.T) {
	ctl := dialog.NewController()
	h := startSingle(t, dialog.Root{Controller: ctl, Dismissible: func() bool { return false }}, true)
	app := h.app
	app.Press("id:trigger")
	app.Key("escape")
	app.Press("id:backdrop")
	if !h.shown() {
		t.Fatal("a non-dismissible dialog closed")
	}
	if !slices.Equal(h.attempts, []string{"escapeKey", "backdropPress"}) {
		t.Fatalf("attempts = %v", h.attempts)
	}
	app.Press("id:close")
	if h.shown() {
		t.Fatal("Close did not close a non-dismissible dialog")
	}
	app.Post(func() { _ = ctl.Open(nil, nil) })
	app.Settle()
	app.Post(func() { _ = ctl.Close(nil) })
	app.Settle()
	if h.shown() {
		t.Fatal("the controller did not close a non-dismissible dialog")
	}
}

func TestModalDialogMakesPageInert(t *testing.T) {
	h := startSingle(t, dialog.Root{}, false)
	app := h.app
	app.Press("id:trigger")
	app.PressAt("id:page", core.Point{X: 2, Y: 2})
	if h.pressed != 0 {
		t.Fatal("a press reached the page under a modal dialog")
	}
	if h.shown() || h.changes[len(h.changes)-1] != "closed:backdropPress" {
		t.Fatalf("a press on the inert page should close as a backdrop press: %v", h.changes)
	}
	h = startSingle(t, dialog.Root{NoCloseOnBackdropPress: true}, false)
	h.app.Press("id:trigger")
	h.app.PressAt("id:page", core.Point{X: 2, Y: 2})
	if !h.shown() || h.pressed != 0 {
		t.Fatal("NoCloseOnBackdropPress dialog closed or let the press through")
	}
}

func TestNonModalDialogOutsidePress(t *testing.T) {
	h := startSingle(t, dialog.Root{Modal: behavior.ModalityNone}, false)
	app := h.app
	app.Press("id:trigger")
	app.PressAt("id:page", core.Point{X: 2, Y: 2})
	if h.pressed != 1 || !h.shown() {
		t.Fatalf("non-modal dialog: pressed=%d shown=%v", h.pressed, h.shown())
	}
	if !slices.Equal(h.attempts, []string{"outsidePress"}) {
		t.Fatalf("attempts = %v", h.attempts)
	}
	h = startSingle(t, dialog.Root{Modal: behavior.ModalityTrapFocus, CloseOnOutsidePress: true}, false)
	h.app.Press("id:trigger")
	h.app.Key("tab")
	h.app.Key("tab")
	h.app.Key("tab")
	if h.app.Find("id:page").Focused || h.app.Find("id:trigger").Focused {
		t.Fatal("Tab left a trap-focus dialog")
	}
	h.app.PressAt("id:page", core.Point{X: 2, Y: 2})
	if h.pressed != 1 || h.shown() {
		t.Fatalf("trap-focus dialog with CloseOnOutsidePress: pressed=%d shown=%v", h.pressed, h.shown())
	}
}

func TestDialogFocusOptionsAndShortcut(t *testing.T) {
	// Opened from the keyboard, InitialFocus takes the focus; by touch the
	// panel does, so no software keyboard comes up.
	refs := &single{name: new(core.Ref), page: new(core.Ref)}
	h := startWith(t, refs, dialog.Root{InitialFocus: func() *core.Ref { return refs.name }}, true)
	app := h.app
	app.Focus("id:trigger")
	app.Key("enter")
	if !app.Find("id:name").Focused {
		t.Fatal("InitialFocus did not take the focus")
	}
	app.Key("escape")
	app.Press("id:trigger")
	if !app.Find("id:panel").Focused {
		t.Fatal("a touch should focus the panel")
	}
	app.Key("escape")

	// FinalFocus returning nil leaves the focus where it is.
	h = startSingle(t, dialog.Root{FinalFocus: func() *core.Ref { return nil }}, true)
	h.app.Focus("id:trigger")
	h.app.Key("enter")
	h.app.Key("escape")
	if h.app.Find("id:trigger").Focused {
		t.Fatal("FinalFocus nil moved the focus to the trigger")
	}
	refs = &single{name: new(core.Ref), page: new(core.Ref)}
	h = startWith(t, refs, dialog.Root{FinalFocus: func() *core.Ref { return refs.page }}, true)
	h.app.Focus("id:trigger")
	h.app.Key("enter")
	h.app.Key("escape")
	if !h.app.Find("id:page").Focused {
		t.Fatal("FinalFocus did not take the focus")
	}

	// The trigger's Shortcut toggles the dialog and the focus returns to
	// where it was.
	h = startSingle(t, dialog.Root{}, true)
	h.app.Focus("id:page")
	h.app.Key("mod+j")
	if !h.shown() || h.changes[0] != "open:keyboard" {
		t.Fatalf("Shortcut: shown=%v changes=%v", h.shown(), h.changes)
	}
	h.app.Key("escape")
	if !h.app.Find("id:page").Focused {
		t.Fatal("focus did not return to the page after a shortcut opened the dialog")
	}
}

func TestDialogPayloadChange(t *testing.T) {
	ctl := dialog.NewController()
	var seen []any
	veto := false
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			dialog.Root{Label: "Rows", Controller: ctl, Modal: behavior.ModalityNone,
				OnPayloadChange: func(p any, d *primitive.Details) {
					seen = append(seen, p)
					if veto {
						d.Cancel()
					}
				},
				Children: []core.Node{
					dialog.Trigger{Payload: "a", View: core.View{TestID: "a", Children: text("A")}},
					dialog.Trigger{Payload: "b", View: core.View{TestID: "b", Children: text("B")}},
					dialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(100), Height: core.Pt(60)}}},
				}},
		}}
	}, contract.Desktop)
	app.Press("id:a")
	app.Press("id:b")
	if ctl.Payload() != "b" || !app.Exists("id:panel") {
		t.Fatalf("payload = %v", ctl.Payload())
	}
	veto = true
	app.Press("id:a")
	if ctl.Payload() != "b" {
		t.Fatal("a canceled payload change switched the payload")
	}
	if !slices.Equal(seen, []any{"a", "b", "a"}) {
		t.Fatalf("OnPayloadChange saw %v", seen)
	}
}

func TestDialogMotionPhases(t *testing.T) {
	var complete []bool
	var st primitive.PopupState
	ctl := dialog.NewController()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			dialog.Root{Label: "Animated", Controller: ctl, OnOpenChangeComplete: func(open bool) { complete = append(complete, open) }, Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Open")}},
				dialog.Backdrop{View: core.View{TestID: "backdrop"}},
				dialog.Content{View: core.View{TestID: "panel", Class: "transition-opacity duration-200 data-starting-style:opacity-0 data-ending-style:opacity-0",
					Style: core.Style{Width: core.Pt(100), Height: core.Pt(60)},
					Children: []core.Node{
						core.Dynamic(func(cx *core.Scope) core.Node { st = dialog.StateOf(cx); return nil }),
						dialog.Close{View: core.View{TestID: "close", Children: text("Done")}},
					}}},
			}},
		}}
	}, contract.Desktop)
	// A step waits for the transitions it starts; a change made outside
	// one shows the phases.
	app.Post(func() { _ = ctl.Open(nil, nil) })
	app.Settle()
	if st.Phase() != behavior.MotionStarting && st.Phase() != behavior.MotionIdle || len(complete) != 0 {
		t.Fatalf("opening: phase=%v complete=%v", st.Phase(), complete)
	}
	app.Advance(300 * time.Millisecond)
	if !slices.Equal(complete, []bool{true}) || st.Phase() != behavior.MotionIdle {
		t.Fatalf("after opening: complete=%v phase=%v", complete, st.Phase())
	}
	app.Post(func() { _ = ctl.Close(nil) })
	app.Settle()
	if !app.Exists("id:panel") || st.Phase() != behavior.MotionEnding || st.Open() {
		t.Fatalf("closing dialog: shown=%v phase=%v", app.Exists("id:panel"), st.Phase())
	}
	if o := app.Find("id:panel").Style.Opacity; o != 0 {
		t.Fatalf("ending data state: opacity %v", o)
	}
	app.Advance(300 * time.Millisecond)
	if app.Exists("id:panel") || st.Phase() != behavior.MotionIdle || !slices.Equal(complete, []bool{true, false}) {
		t.Fatalf("after closing: shown=%v phase=%v complete=%v", app.Exists("id:panel"), st.Phase(), complete)
	}
	// A step waits for the exit to end.
	app.Press("id:trigger")
	app.Press("id:close")
	if app.Exists("id:panel") || !slices.Equal(complete, []bool{true, false, true, false}) {
		t.Fatalf("after pressing Close: shown=%v complete=%v", app.Exists("id:panel"), complete)
	}
}
