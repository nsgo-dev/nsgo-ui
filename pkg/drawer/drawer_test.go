package drawer_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app     *nsgotest.App
	bridge  *agent.Bridge
	changes []string
	saved   int
}

func start(t *testing.T, root drawer.Root, side drawer.Side) *harness {
	h := &harness{}
	root.Label = "Settings"
	root.OnOpenChange = func(open bool, d *primitive.Details) {
		state := "closed"
		if open {
			state = "open"
		}
		h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
	}
	size := core.Style{Width: core.Pt(120)}
	if side == drawer.SideTop || side == drawer.SideBottom {
		size = core.Style{Height: core.Pt(80)}
	}
	root.Children = []core.Node{
		drawer.Trigger{View: core.View{TestID: "trigger", Children: text("Settings")}},
		drawer.Backdrop{View: core.View{TestID: "backdrop"}},
		drawer.Content{Side: side, View: core.View{TestID: "panel", Style: size, Children: []core.Node{
			drawer.Title{View: core.View{TestID: "title", Children: text("App settings")}},
			drawer.Description{View: core.View{Children: text("Change how the app works.")}},
			nsgoui.Button{Label: "Save", Text: "Save", OnPress: func() { h.saved++ }},
			drawer.Close{View: core.View{TestID: "close", Children: text("Done")}},
		}}},
	}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			core.View{TestID: "page", Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
			root,
		}}
	}, contract.Desktop)
	return h
}

func TestDrawerPattern(t *testing.T) {
	h := start(t, drawer.Root{}, drawer.SideEnd)
	opts := contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"}
	contract.CheckPattern(t, h.app, contract.PatternDrawer, opts)
	h.app.Press("id:trigger")
	contract.CheckRTL(t, h.app, opts)
	want := []string{"open:triggerPress:touch", "closed:escapeKey:keyboard", "open:triggerPress:touch", "closed:swipe:touch", "open:triggerPress:touch"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestDrawerBackdropCloseAndLabel(t *testing.T) {
	h := start(t, drawer.Root{}, drawer.SideEnd)
	app := h.app
	app.Press("id:trigger")
	if got := app.Find("id:panel").Props.Label; got != "App settings" {
		t.Fatalf("panel label = %q, want the title", got)
	}
	app.Press("id:backdrop")
	if app.Exists("id:panel") {
		t.Fatal("backdrop press did not close the drawer")
	}
	app.Press("id:trigger")
	app.Press("id:close")
	if app.Exists("id:panel") || !app.Find("id:trigger").Focused {
		t.Fatal("Close did not close the drawer and return focus")
	}
	want := []string{"open:triggerPress:touch", "closed:backdropPress:touch", "open:triggerPress:touch", "closed:closePress:touch"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestDrawerNoCloseOptions(t *testing.T) {
	h := start(t, drawer.Root{DefaultOpen: true, NoCloseOnEscape: true, NoCloseOnBackdropPress: true}, drawer.SideEnd)
	h.app.Key("escape")
	h.app.Press("id:backdrop")
	if !h.app.Exists("id:panel") || len(h.changes) != 0 {
		t.Fatalf("drawer closed: %v", h.changes)
	}
}

func TestDrawerSides(t *testing.T) {
	cases := []struct {
		side     drawer.Side
		ltr, rtl func(f box) bool
	}{
		{drawer.SideStart, left, right},
		{drawer.SideEnd, right, left},
		{drawer.SideTop, top, top},
		{drawer.SideBottom, bottom, bottom},
	}
	for _, c := range cases {
		t.Run(c.side.String(), func(t *testing.T) {
			h := start(t, drawer.Root{DefaultOpen: true}, c.side)
			app := h.app
			if f := frame(app); !c.ltr(f) {
				t.Errorf("LTR %s panel frame = %+v", c.side, f)
			}
			app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
			if f := frame(app); !c.rtl(f) {
				t.Errorf("RTL %s panel frame = %+v", c.side, f)
			}
		})
	}
}

type box struct{ X, Y, Width, Height float64 }

func frame(app *nsgotest.App) box {
	f := app.Find("id:panel").Frame
	return box{float64(f.Origin.X), float64(f.Origin.Y), float64(f.Size.Width), float64(f.Size.Height)}
}

// The drawer's layer covers the test surface, 390 by 844 points.
func left(f box) bool   { return f.X == 0 && f.Width == 120 && f.Height == 844 }
func right(f box) bool  { return f.X == 270 && f.Width == 120 && f.Height == 844 }
func top(f box) bool    { return f.Y == 0 && f.Height == 80 && f.Width == 390 }
func bottom(f box) bool { return f.Y == 764 && f.Height == 80 && f.Width == 390 }

func TestDrawerAgentReadyAndReveals(t *testing.T) {
	h := start(t, drawer.Root{}, drawer.SideStart)
	contract.CheckAgentReady(t, h.app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Settings"},
		HiddenLabels:   []string{"Save"},
		Components: []contract.ComponentCheck{{
			Ref: "Settings", Kind: "drawer", State: map[string]any{"open": false},
			Actions: []string{"close", "open", "setOpen", "toggle"},
		}},
		Reveals: []contract.RevealCheck{{Step: agent.Step{Ref: "Save", Action: "press"}, Shown: []string{"id:panel"}}},
	})
	if h.saved != 1 {
		t.Fatalf("saved = %d after the reveal", h.saved)
	}
}

func TestDrawerSwipeToClose(t *testing.T) {
	h := start(t, drawer.Root{DefaultOpen: true}, drawer.SideEnd)
	app := h.app
	// A swipe away from the side keeps the drawer open.
	app.Drag("id:panel", core.Point{X: -80})
	if !app.Exists("id:panel") {
		t.Fatal("swipe away from the end side closed the drawer")
	}
	app.Drag("id:panel", core.Point{X: 80})
	if app.Exists("id:panel") {
		t.Fatal("swipe toward the end side did not close the drawer")
	}
	// In RTL the end side is the left.
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true})
	app.Press("id:trigger")
	app.Drag("id:panel", core.Point{X: 80})
	if !app.Exists("id:panel") {
		t.Fatal("RTL swipe right closed the end drawer")
	}
	app.Drag("id:panel", core.Point{X: -80})
	if app.Exists("id:panel") {
		t.Fatal("RTL swipe left did not close the end drawer")
	}
	want := []string{"closed:swipe:touch", "open:triggerPress:touch", "closed:swipe:touch"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestDrawerSwipeSidesAndOptOut(t *testing.T) {
	h := start(t, drawer.Root{DefaultOpen: true}, drawer.SideBottom)
	h.app.Drag("id:panel", core.Point{Y: 60})
	if h.app.Exists("id:panel") {
		t.Fatal("swipe down did not close the bottom drawer")
	}
	h = start(t, drawer.Root{DefaultOpen: true, NoCloseOnSwipe: true}, drawer.SideStart)
	h.app.Drag("id:panel", core.Point{X: -80})
	if !h.app.Exists("id:panel") || len(h.changes) != 0 {
		t.Fatalf("NoCloseOnSwipe drawer closed: %v", h.changes)
	}
}

func TestNonDismissibleDrawerRefusesSwipe(t *testing.T) {
	var attempts []string
	h := start(t, drawer.Root{DefaultOpen: true, Dismissible: func() bool { return false },
		OnDismissAttempt: func(r behavior.Reason) { attempts = append(attempts, r.String()) }}, drawer.SideEnd)
	h.app.Drag("id:panel", core.Point{X: 80})
	h.app.Key("escape")
	h.app.Press("id:backdrop")
	if !h.app.Exists("id:panel") || len(h.changes) != 0 {
		t.Fatalf("a non-dismissible drawer closed: %v", h.changes)
	}
	if !slices.Equal(attempts, []string{"swipe", "escapeKey", "backdropPress"}) {
		t.Fatalf("attempts = %v", attempts)
	}
	h.app.Press("id:close")
	if h.app.Exists("id:panel") {
		t.Fatal("Close did not close a non-dismissible drawer")
	}
}
