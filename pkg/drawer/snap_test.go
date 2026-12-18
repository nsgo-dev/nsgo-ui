package drawer_test

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// sheet is a bottom drawer 600 points tall, in a window 844 tall, resting
// at 200 points, half the window (422) or whole.
type sheet struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	changes []string
	pressed int
	scroll  bool
}

var sheetSnaps = []drawer.SnapPoint{drawer.Pt(200), drawer.Fraction(0.5), drawer.Pt(600)}

func startSheet(t *testing.T, root drawer.Root, extra ...core.Node) *sheet {
	t.Helper()
	s := &sheet{}
	root.Label = "Comments"
	if root.SnapPoints == nil {
		root.SnapPoints = sheetSnaps
	}
	log := func(kind string, reason, source string) { s.changes = append(s.changes, kind+":"+reason+":"+source) }
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		log(state, d.Reason.String(), d.Source.String())
	}
	own := root.OnSnapPointChange
	root.OnSnapPointChange = func(p drawer.SnapPoint, d *primitive.Details) {
		log("snap "+p.String(), d.Reason.String(), d.Source.String())
		if own != nil {
			own(p, d)
		}
	}
	body := []core.Node{
		drawer.Handle{View: core.View{TestID: "handle", Style: core.Style{Height: core.Pt(20)}}},
		drawer.Title{View: core.View{Children: text("Comments")}},
	}
	var rows []core.Node
	for i := range 40 {
		rows = append(rows, core.View{TestID: "row", Style: core.Style{Height: core.Pt(40)}, Children: text("Comment " + string(rune('A'+i%26)))})
	}
	body = append(body, core.Scroll{TestID: "scroll", Style: core.Style{FlexGrow: 1}, Children: rows})
	root.Children = append([]core.Node{
		drawer.Trigger{View: core.View{TestID: "trigger", Children: text("Comments")}},
		drawer.Backdrop{View: core.View{TestID: "backdrop"}},
		drawer.Content{Side: drawer.SideBottom, View: core.View{TestID: "panel", Style: core.Style{Height: core.Pt(600)}, Children: body}},
	}, extra...)
	s.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
			core.View{TestID: "page", Role: core.RoleButton, Style: core.Style{Height: core.Pt(100)}, OnPress: func(core.PressEvent) { s.pressed++ }, Children: text("Page")},
			root,
		}}
	}, contract.Desktop)
	return s
}

func (s *sheet) offset() core.Points { return s.app.Find("id:panel").Style.Transform.TranslateY }

func (s *sheet) expect(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(s.changes, want) {
		t.Fatalf("changes = %v, want %v", s.changes, want)
	}
	s.changes = nil
}

func TestDrawerSnapPointsDragBetweenAndClose(t *testing.T) {
	s := startSheet(t, drawer.Root{})
	app := s.app
	app.Press("id:trigger")
	if got := s.offset(); got != 400 {
		t.Fatalf("resting at 200pt, the panel is moved down %v, want 400", got)
	}
	// Let go slowly 430 points up: nearest is half the window.
	app.Pan("id:handle", core.Point{Y: -20}, core.Point{Y: -230})
	if got := s.offset(); got != 600-422 {
		t.Fatalf("at 50%%, the panel is moved down %v, want %v", got, 600-422)
	}
	// Past the largest it stretches and settles back.
	app.Pan("id:handle", core.Point{Y: -20}, core.Point{Y: -400})
	if got := s.offset(); got != 0 {
		t.Fatalf("at 600pt the panel is moved %v", got)
	}
	app.Pan("id:handle", core.Point{Y: 20}, core.Point{Y: 380})
	// 30 points below the smallest stays open there.
	app.Pan("id:handle", core.Point{Y: 20}, core.Point{Y: 30})
	if !app.Exists("id:panel") || s.offset() != 400 {
		t.Fatalf("30 points below the smallest: open %v, offset %v", app.Exists("id:panel"), s.offset())
	}
	// Past a quarter below it closes.
	app.Pan("id:handle", core.Point{Y: 20}, core.Point{Y: 80})
	if app.Exists("id:panel") {
		t.Fatal("dragging 80 points below the smallest snap point did not close")
	}
	s.expect(t, "open:triggerPress:touch", "snap 50%:drag:touch", "snap 600pt:drag:touch", "snap 200pt:drag:touch", "closed:swipe:touch")
}

func TestDrawerFlickClosesFromSmallest(t *testing.T) {
	s := startSheet(t, drawer.Root{DefaultOpen: true})
	// A fast 40-point flick down from the smallest closes.
	s.app.Drag("id:handle", core.Point{Y: 40})
	if s.app.Exists("id:panel") {
		t.Fatal("a flick down from the smallest snap point did not close")
	}
	s.expect(t, "closed:swipe:touch")
}

func TestDrawerSnapPointResetsAndDefault(t *testing.T) {
	s := startSheet(t, drawer.Root{DefaultSnapPoint: drawer.Fraction(0.5)})
	app := s.app
	app.Press("id:trigger")
	if got := s.offset(); got != 178 {
		t.Fatalf("default 50%%: offset %v", got)
	}
	app.Press("id:handle")
	app.Key("escape")
	app.Press("id:trigger")
	if got := s.offset(); got != 178 {
		t.Fatalf("reopened at offset %v, want the default's", got)
	}
	s.expect(t, "open:triggerPress:touch", "snap 600pt:triggerPress:touch", "closed:escapeKey:keyboard", "snap 50%:programmatic:programmatic", "open:triggerPress:touch")
}

func TestDrawerHandleKeysAndPress(t *testing.T) {
	s := startSheet(t, drawer.Root{DefaultOpen: true})
	app := s.app
	handle := app.Find("id:handle")
	if handle.Props.Role != core.RoleAdjustable || handle.Props.Label != "Resize" {
		t.Fatalf("handle role %v label %q", handle.Props.Role, handle.Props.Label)
	}
	if got := handle.Props.Value.Text; got != "1 of 3" {
		t.Fatalf("handle value = %q", got)
	}
	app.Press("id:handle")
	app.Press("id:handle")
	app.Press("id:handle")
	app.Focus("id:handle")
	app.Key("up")
	app.Key("up")
	app.Key("up")
	app.Key("down")
	app.Key("home")
	app.Key("end")
	app.Key("left")
	app.AccessibilityAction("id:handle", core.ActionDecrement)
	if got := app.Find("id:handle").Props.Value.Text; got != "2 of 3" {
		t.Fatalf("handle value = %q", got)
	}
	s.expect(t,
		"snap 50%:triggerPress:touch", "snap 600pt:triggerPress:touch", "snap 200pt:triggerPress:touch",
		"snap 50%:stepKey:keyboard", "snap 600pt:stepKey:keyboard", "snap 50%:stepKey:keyboard",
		"snap 200pt:stepKey:keyboard", "snap 600pt:stepKey:keyboard", "snap 50%:stepKey:keyboard")
}

func TestDrawerControlledSnapPoint(t *testing.T) {
	var (
		point  *core.Signal[drawer.SnapPoint]
		refuse bool
		ctrl   = drawer.NewSnapController()
	)
	s := &sheet{}
	s.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		point = core.NewSignal(cx, drawer.Fraction(0.5))
		return drawer.Root{DefaultOpen: true, SnapPoints: sheetSnaps, SnapPoint: point.Get, SnapController: ctrl,
			OnSnapPointChange: func(p drawer.SnapPoint, d *primitive.Details) {
				if refuse {
					d.Cancel()
					return
				}
				point.Set(p)
			},
			Children: []core.Node{
				drawer.Content{Side: drawer.SideBottom, View: core.View{TestID: "panel", Style: core.Style{Height: core.Pt(600)}, Children: []core.Node{
					drawer.Handle{View: core.View{TestID: "handle", Style: core.Style{Height: core.Pt(20)}}},
				}}},
			}}
	}, contract.Desktop)
	if s.offset() != 178 || ctrl.Value() != drawer.Fraction(0.5) {
		t.Fatalf("controlled 50%%: offset %v, controller %v", s.offset(), ctrl.Value())
	}
	s.app.Post(func() { point.Set(drawer.Pt(600)) })
	s.app.Settle()
	if s.offset() != 0 {
		t.Fatalf("owner moved to 600pt: offset %v", s.offset())
	}
	refuse = true
	s.app.Press("id:handle")
	if err := ctrl.SetValue(drawer.Pt(200)); err != primitive.ErrCanceled {
		t.Fatalf("canceled SetValue = %v", err)
	}
	if s.offset() != 0 {
		t.Fatalf("a canceled change moved the panel to %v", s.offset())
	}
	refuse = false
	if err := ctrl.SetValue(drawer.Pt(200)); err != nil {
		t.Fatal(err)
	}
	s.app.Settle()
	if s.offset() != 400 {
		t.Fatalf("controller moved to 200pt: offset %v", s.offset())
	}
}

func TestDrawerModalAbove(t *testing.T) {
	s := startSheet(t, drawer.Root{DefaultOpen: true, ModalAbove: drawer.Fraction(0.5)})
	app := s.app
	// Resting at 200pt the page stays usable and nothing covers it.
	if app.Exists("id:backdrop") {
		t.Fatal("the backdrop shows below ModalAbove")
	}
	app.Press("id:page")
	if s.pressed != 1 || !app.Exists("id:panel") {
		t.Fatalf("page press below ModalAbove: pressed %d, open %v", s.pressed, app.Exists("id:panel"))
	}
	app.Press("id:handle")
	if !app.Exists("id:backdrop") {
		t.Fatal("no backdrop at ModalAbove")
	}
	app.Focus("id:handle")
	for range 3 {
		app.Key("tab")
	}
	if !app.Find("id:panel").Focused && !focusedIn(app.Find("id:panel")) {
		t.Fatal("Tab left the drawer resting at ModalAbove")
	}
	app.Press("id:backdrop")
	if app.Exists("id:panel") || s.pressed != 1 {
		t.Fatalf("backdrop press at ModalAbove: open %v, page pressed %d", app.Exists("id:panel"), s.pressed)
	}
}

func focusedIn(v *nsgotest.View) bool {
	if v.Focused {
		return true
	}
	for _, c := range v.Children {
		if focusedIn(c) {
			return true
		}
	}
	return false
}

func TestDrawerScrollsBeforeItMoves(t *testing.T) {
	s := startSheet(t, drawer.Root{DefaultOpen: true, DefaultSnapPoint: drawer.Pt(600)})
	app := s.app
	app.Scroll("id:scroll", 200)
	if got := app.Find("id:scroll").Offset.Y; got != 200 {
		t.Fatalf("scroll offset = %v", got)
	}
	// Dragging down scrolls back to the top first.
	app.Drag("id:scroll", core.Point{Y: 150})
	if !app.Exists("id:panel") || s.offset() != 0 {
		t.Fatalf("a drag the content could take moved the drawer: open %v offset %v", app.Exists("id:panel"), s.offset())
	}
	if got := app.Find("id:scroll").Offset.Y; got >= 200 {
		t.Fatalf("the content did not scroll: offset %v", got)
	}
	app.ScrollTo("id:scroll", core.Point{})
	app.Drag("id:scroll", core.Point{Y: 150})
	if s.offset() != 400 {
		t.Fatalf("a drag down with the content at its top left the drawer at %v, want it settled at 200pt", s.offset())
	}
	if !app.Find("id:panel").Props.PanScrollHandoff {
		t.Fatal("the bottom panel does not hand iOS drags over from its scroll view")
	}
}

func TestDrawerEdgeSwipeOpensWithProgress(t *testing.T) {
	var progress []float64
	probe := core.Func(func(cx *core.Scope) core.Node {
		o := drawer.OutletOf(cx)
		cx.Effect(func() { progress = append(progress, o.Progress()) })
		return drawer.Indent{View: core.View{TestID: "indent", Style: core.Style{Height: core.Pt(10)}, Class: "data-active:opacity-50"}}
	})
	s := &sheet{}
	s.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		s.bridge = agent.New(cx, agent.Options{})
		return drawer.Provider{Children: []core.Node{core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
			probe,
			drawer.Root{Label: "Comments", SnapPoints: sheetSnaps,
				OnOpenChange: func(open bool, d *primitive.Details) {
					s.changes = append(s.changes, map[bool]string{true: "open", false: "closed"}[open]+":"+d.Reason.String()+":"+d.Source.String())
				},
				Children: []core.Node{
					drawer.SwipeArea{View: core.View{TestID: "edge"}},
					drawer.Content{Side: drawer.SideBottom, View: core.View{TestID: "panel", Style: core.Style{Height: core.Pt(600)}, Children: []core.Node{
						drawer.Title{View: core.View{Children: text("Comments")}},
					}}},
				}},
		}}}}
	}, contract.Desktop)
	app := s.app
	edge := app.Find("id:edge").Frame
	if edge.Size.Height != 24 || edge.Origin.Y != 844-24 {
		t.Fatalf("swipe area frame = %+v", edge)
	}
	// A short pull slides back.
	app.Pan("id:edge", core.Point{Y: -20}, core.Point{Y: -100})
	if app.Exists("id:panel") || len(s.changes) != 0 {
		t.Fatalf("a short pull opened the drawer: %v", s.changes)
	}
	progress = nil
	app.Pan("id:edge", core.Point{Y: -20}, core.Point{Y: -300}, core.Point{Y: -420})
	if !app.Exists("id:panel") || app.Exists("id:edge") {
		t.Fatalf("a long pull: open %v, edge shown %v", app.Exists("id:panel"), app.Exists("id:edge"))
	}
	if got := s.offset(); got != 600-422 {
		t.Fatalf("opened by a pull to 420 at offset %v, want 50%%'s", got)
	}
	if got := app.Find("id:indent").Style.Opacity; got != 0.5 {
		t.Fatalf("indent opacity = %v, want its active style", got)
	}
	if len(progress) < 3 || math.Abs(progress[len(progress)-1]-422.0/600) > 1e-6 || !slices.IsSorted(progress) {
		t.Fatalf("progress = %v", progress)
	}
	if !slices.Equal(s.changes, []string{"open:swipe:touch"}) {
		t.Fatalf("changes = %v", s.changes)
	}
}

func TestDrawerSnapPointAgent(t *testing.T) {
	s := startSheet(t, drawer.Root{DefaultOpen: true})
	contract.CheckAgentReady(t, s.app, s.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Comments"},
		Components: []contract.ComponentCheck{{
			Ref: "Comments", Kind: "drawer", State: map[string]any{"open": true, "snapPoint": "200pt"},
			Actions: []string{"close", "open", "setOpen", "setSnapPoint", "toggle"},
		}},
	})
	log := contract.Changes(s.app, s.bridge)
	s.app.Post(func() {
		if res := s.bridge.Act(context.Background(), []agent.Step{{Ref: "Comments", Action: "setSnapPoint", Args: []any{"50%"}}}); !res.OK {
			t.Errorf("setSnapPoint 50%%: %+v", res)
		}
		if res := s.bridge.Act(context.Background(), []agent.Step{{Ref: "Comments", Action: "setSnapPoint", Args: []any{"90%"}}}); res.OK {
			t.Error("an unknown snap point did not fail")
		}
	})
	s.app.Settle()
	if s.offset() != 178 {
		t.Fatalf("agent moved to 50%%: offset %v", s.offset())
	}
	log.Expect(t, contract.ChangeCheck{Key: "snapPoint", After: "50%", Reason: "imperative", Source: "agent"})
}

func TestDrawerSideSnapPointsFollowRTL(t *testing.T) {
	var changes []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
			drawer.Root{Label: "Files", SnapPoints: []drawer.SnapPoint{drawer.Pt(80), drawer.SnapContent},
				OnSnapPointChange: func(p drawer.SnapPoint, d *primitive.Details) {
					changes = append(changes, p.String()+":"+d.Reason.String())
				},
				Children: []core.Node{
					drawer.Trigger{View: core.View{TestID: "trigger", Children: text("Files")}},
					drawer.Content{Side: drawer.SideStart, View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(300), AlignItems: core.AlignEnd, Padding: core.Edges{Left: 10}}, Children: []core.Node{
						drawer.Handle{View: core.View{TestID: "handle", Style: core.Style{Width: core.Pt(150), Height: core.Pt(20)}}},
					}}},
				}},
		}}
	}, contract.Desktop)
	opts := contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"}
	contract.CheckPattern(t, app, contract.PatternDrawer, opts)
	app.Press("id:trigger")
	contract.CheckRTL(t, app, opts)
	changes = nil
	x := func() core.Points { return app.Find("id:panel").Style.Transform.TranslateX }
	if got := x(); got != -220 {
		t.Fatalf("start drawer at 80pt moved %v, want -220", got)
	}
	// Dragging right, away from the start side, opens it to its content.
	app.Pan("id:handle", core.Point{X: 20}, core.Point{X: 90})
	if got := x(); got != -140 {
		t.Fatalf("start drawer at its content (160) moved %v, want -140", got)
	}
	app.Focus("id:handle")
	app.Key("left")
	if got := x(); got != -220 {
		t.Fatalf("left toward the start side moved to %v", got)
	}
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	if got := x(); got != 220 {
		t.Fatalf("RTL start drawer at 80pt moved %v, want 220", got)
	}
	app.Key("left")
	if got := x(); got != 140 {
		t.Fatalf("RTL left away from the start side moved to %v, want 140", got)
	}
	want := []string{"content:drag", "80pt:stepKey", "content:stepKey"}
	if !slices.Equal(changes, want) {
		t.Fatalf("changes = %v, want %v", changes, want)
	}
}
