package popover_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// placed renders a popover whose trigger sits at top, left, sized 40x20,
// with a 100x50 Content placed as c says and an Arrow inside it.
type placed struct {
	app     *nsgotest.App
	st      primitive.PopupState
	changes []string
	pressed int
	show    *core.Signal[bool]
	query   *core.Ref
}

func startPlaced(t *testing.T, root popover.Root, c popover.Content, top, left core.Points) *placed {
	h := &placed{query: new(core.Ref)}
	root.Label = "Placed"
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		h.changes = append(h.changes, state+":"+d.Reason.String())
	}
	c.View = core.View{TestID: "panel", Style: core.Style{Width: core.Pt(100), Height: core.Pt(50)}, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node { h.st = popover.StateOf(cx); return nil }),
		popover.Arrow{View: core.View{TestID: "arrow", Style: core.Style{Width: core.Pt(10), Height: core.Pt(5)}}},
		core.Input{TestID: "query", Ref: h.query, Label: "Query"},
		popover.Close{View: core.View{TestID: "close", Children: text("Done")}},
	}}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.show = core.NewSignal(cx, true)
		trigger := core.Dynamic(func(cx *core.Scope) core.Node {
			if !h.show.Get() {
				return nil
			}
			return popover.Trigger{View: core.View{TestID: "trigger", Style: core.Style{Width: core.Pt(40), Height: core.Pt(20)}}}
		})
		root.Children = []core.Node{
			core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(top), Left: core.Pt(left)}, Children: []core.Node{trigger}},
			c,
		}
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			core.View{TestID: "page", Style: core.Style{Position: core.Absolute, Top: core.Pt(380), Left: core.Pt(0), Width: core.Pt(40), Height: core.Pt(20)},
				Role: core.RoleButton, OnPress: func(core.PressEvent) { h.pressed++ }},
			root,
		}}
	}, contract.Desktop)
	return h
}

func (h *placed) open(t *testing.T) {
	t.Helper()
	h.app.Focus("id:trigger")
	h.app.Key("enter")
	if !h.app.Exists("id:panel") {
		t.Fatal("popover did not open")
	}
}

func TestPopoverSideAlignAndFlip(t *testing.T) {
	h := startPlaced(t, popover.Root{}, popover.Content{Side: behavior.SideBottom, Align: core.AlignStart, SideOffset: 4}, 100, 100)
	h.open(t)
	pos := h.st.Position()
	panel, trigger := h.app.Find("id:panel").Bounds(), h.app.Find("id:trigger").Bounds()
	if !pos.Placed || pos.Side != behavior.SideBottom || pos.Align != core.AlignStart {
		t.Fatalf("position = %+v", pos)
	}
	if panel.Origin.Y != trigger.Origin.Y+trigger.Size.Height+4 || panel.Origin.X != trigger.Origin.X {
		t.Fatalf("panel %+v beside trigger %+v", panel, trigger)
	}
	if pos.AnchorWidth != 40 || pos.AnchorHeight != 20 || pos.AvailableHeight <= 0 || pos.AvailableWidth <= 0 {
		t.Fatalf("sizes = %+v", pos)
	}
	// The transform origin is the anchor's center on the top edge.
	if pos.TransformOrigin != (core.Point{X: 20, Y: 0}) {
		t.Fatalf("transform origin = %+v", pos.TransformOrigin)
	}

	// No room above a trigger at the window's top: the content flips below.
	h = startPlaced(t, popover.Root{}, popover.Content{Side: behavior.SideTop}, 0, 100)
	h.open(t)
	if pos := h.st.Position(); pos.Side != behavior.SideBottom {
		t.Fatalf("flipped side = %v", pos.Side)
	}
	if o := h.app.Find("id:arrow").Style.Opacity; o == 0 {
		t.Fatal("arrow hidden")
	}

	// AlignOffset moves the content along its side.
	h = startPlaced(t, popover.Root{}, popover.Content{Align: core.AlignStart, AlignOffset: 8}, 100, 100)
	h.open(t)
	if x := h.app.Find("id:panel").Parent.Style.Transform.TranslateX; x != 8 {
		t.Fatalf("AlignOffset: translate = %v", x)
	}
	if pos := h.st.Position(); pos.TransformOrigin.X != 12 {
		t.Fatalf("AlignOffset: transform origin = %+v", pos.TransformOrigin)
	}
}

func TestPopoverLogicalSides(t *testing.T) {
	h := startPlaced(t, popover.Root{}, popover.Content{Side: behavior.SideEnd}, 100, 150)
	h.open(t)
	if pos := h.st.Position(); pos.Side != behavior.SideRight {
		t.Fatalf("end side in LTR = %v", pos.Side)
	}
	h.app.Key("escape")
	h.app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	h.open(t)
	if pos := h.st.Position(); pos.Side != behavior.SideLeft {
		t.Fatalf("end side in RTL = %v", pos.Side)
	}
}

func TestPopoverAnchorPointAndArrow(t *testing.T) {
	h := startPlaced(t, popover.Root{}, popover.Content{Anchor: behavior.AnchorPoint(core.Point{X: 200, Y: 200})}, 10, 10)
	h.open(t)
	panel := h.app.Find("id:panel").Bounds()
	if panel.Origin.Y != 200 || panel.Origin.X != 150 {
		t.Fatalf("panel at a point: %+v", panel)
	}
	// Centered on the point, the arrow points at it unclamped.
	pos := h.st.Position()
	if pos.ArrowOffset != 45 || pos.ArrowClamped {
		t.Fatalf("arrow = %v clamped=%v", pos.ArrowOffset, pos.ArrowClamped)
	}
	arrow := h.app.Find("id:arrow").Bounds()
	if arrow.Origin.X != 195 || arrow.Origin.Y != 195 {
		t.Fatalf("arrow bounds = %+v", arrow)
	}

	// A trigger at the window's edge pushes the content in; the arrow is
	// held by ArrowPadding and clamped.
	h = startPlaced(t, popover.Root{}, popover.Content{ArrowPadding: 6, Side: behavior.SideBottom}, 100, 0)
	h.open(t)
	pos = h.st.Position()
	if pos.ArrowOffset != 15 || pos.ArrowClamped {
		t.Fatalf("edge arrow = %v clamped=%v", pos.ArrowOffset, pos.ArrowClamped)
	}
	h = startPlaced(t, popover.Root{}, popover.Content{ArrowPadding: 6, Anchor: behavior.AnchorPoint(core.Point{X: 0, Y: 200})}, 10, 10)
	h.open(t)
	pos = h.st.Position()
	if pos.ArrowOffset != 6 || !pos.ArrowClamped {
		t.Fatalf("clamped arrow = %v clamped=%v", pos.ArrowOffset, pos.ArrowClamped)
	}
}

func TestPopoverTouchFocusesPanel(t *testing.T) {
	var h *placed
	h = startPlaced(t, popover.Root{InitialFocus: func() *core.Ref { return h.query }}, popover.Content{}, 100, 100)
	h.open(t)
	if !h.app.Find("id:query").Focused {
		t.Fatal("InitialFocus did not take the focus")
	}
	h.app.Key("escape")
	h.app.Press("id:trigger")
	if !h.app.Find("id:panel").Focused {
		t.Fatal("a touch should focus the popover's panel")
	}
}

func TestTrapFocusPopover(t *testing.T) {
	h := startPlaced(t, popover.Root{Modal: behavior.ModalityTrapFocus}, popover.Content{}, 100, 100)
	h.open(t)
	for range 4 {
		h.app.Key("tab")
		if h.app.Find("id:trigger").Focused || h.app.Find("id:page").Focused {
			t.Fatal("Tab left a trap-focus popover")
		}
	}
	h.app.Press("id:page")
	if h.pressed != 1 || h.app.Exists("id:panel") {
		t.Fatalf("outside press on a trap-focus popover: pressed=%d shown=%v", h.pressed, h.app.Exists("id:panel"))
	}
	if got := h.changes[len(h.changes)-1]; got != "closed:outsidePress" {
		t.Fatalf("last change = %q", got)
	}
	contract.CheckPattern(t, h.app, contract.PatternPopover, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
}

func TestModalPopover(t *testing.T) {
	h := startPlaced(t, popover.Root{Modal: behavior.ModalityModal}, popover.Content{}, 100, 100)
	h.open(t)
	h.app.PressAt("id:page", core.Point{X: 2, Y: 2})
	if h.pressed != 0 || h.app.Exists("id:panel") {
		t.Fatalf("modal popover: pressed=%d shown=%v", h.pressed, h.app.Exists("id:panel"))
	}
}

func TestPopoverClosesWhenAnchorHidden(t *testing.T) {
	h := startPlaced(t, popover.Root{}, popover.Content{}, 100, 100)
	h.open(t)
	h.app.Post(func() { h.show.Set(false) })
	h.app.Settle()
	if h.app.Exists("id:panel") {
		t.Fatal("popover stayed open without its anchor")
	}
	if !slices.Equal(h.changes, []string{"open:triggerPress", "closed:anchorHidden"}) {
		t.Fatalf("changes = %v", h.changes)
	}
}

func TestPopoverSheetPresentation(t *testing.T) {
	var attempts []string
	dismissible := true
	h := startPlaced(t, popover.Root{
		Dismissible:      func() bool { return dismissible },
		OnDismissAttempt: func(r behavior.Reason) { attempts = append(attempts, r.String()) },
	}, popover.Content{Presentation: behavior.PresentSheet}, 100, 100)
	h.open(t)
	if !h.st.Sheet() {
		t.Fatal("popover is not a sheet")
	}
	panel := h.app.Find("id:panel")
	if f, host := panel.Frame, panel.Parent.Frame; f.Origin.Y+f.Size.Height != host.Size.Height || host.Origin.Y != 0 {
		t.Fatalf("sheet frame %+v in %+v", f, host)
	}
	if h.app.Exists("id:arrow") {
		t.Fatal("the arrow shows in a sheet")
	}
	// A sheet is modal: the page is inert.
	h.app.PressAt("id:page", core.Point{X: 2, Y: 2})
	if h.pressed != 0 || h.app.Exists("id:panel") {
		t.Fatalf("sheet page press: pressed=%d shown=%v", h.pressed, h.app.Exists("id:panel"))
	}
	h.open(t)
	dismissible = false
	h.app.Drag("id:panel", core.Point{Y: 80})
	if !h.app.Exists("id:panel") || !slices.Equal(attempts, []string{"swipe"}) {
		t.Fatalf("non-dismissible sheet swipe: shown=%v attempts=%v", h.app.Exists("id:panel"), attempts)
	}
	dismissible = true
	h.app.Drag("id:panel", core.Point{Y: 80})
	if h.app.Exists("id:panel") || h.changes[len(h.changes)-1] != "closed:swipe" {
		t.Fatalf("swipe down: shown=%v changes=%v", h.app.Exists("id:panel"), h.changes)
	}
}

func TestPopoverAutoPresentation(t *testing.T) {
	h := startPlaced(t, popover.Root{}, popover.Content{Presentation: behavior.PresentAuto}, 100, 100)
	h.open(t)
	if h.st.Sheet() {
		t.Fatal("Auto is a sheet on a desktop")
	}
	h.app.Key("escape")
	h.app.SetEnvironment(core.Environment{OS: core.OSIOS, Idiom: core.IdiomPhone})
	h.app.Resize(390, 800)
	h.app.Press("id:trigger")
	if !h.st.Sheet() {
		t.Fatal("Auto is not a sheet on a phone")
	}
}
