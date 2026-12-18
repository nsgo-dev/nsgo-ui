package hovercard_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/hovercard"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHoverCardTabMovesIntoOpenCard(t *testing.T) {
	// The trigger is the link itself, one Tab stop.
	h := start(t, func(h *harness) core.Node {
		return hovercard.Root{Label: "Ada Lovelace", OnOpenChange: func(open bool, d *primitive.Details) {
			state := "closed"
			if open {
				state = "open"
			}
			h.changes = append(h.changes, state+":"+d.Reason.String()+":"+d.Source.String())
		}, Children: []core.Node{
			hovercard.Trigger{View: core.View{TestID: "trigger", Role: core.RoleLink, Label: "@ada", OnPress: func(core.PressEvent) {}, Children: text("@ada")}},
			hovercard.Content{View: core.View{TestID: "card", Style: core.Style{Width: core.Pt(160)}, Children: []core.Node{
				core.Text{Content: "Ada Lovelace"},
				nsgoui.Button{Label: "Follow", Text: "Follow", OnPress: func() { h.followed++ }},
			}}},
		}}
	})
	app := h.app
	app.Focus("label:@ada")
	if !h.shown() {
		t.Fatal("focus did not open the card")
	}
	app.Key("tab")
	if !h.shown() || !app.Find("label:Follow").Focused {
		t.Fatalf("Tab did not move into the open card: shown=%v changes=%v", h.shown(), h.changes)
	}
	app.Key("enter")
	if h.followed != 1 {
		t.Fatalf("followed = %d", h.followed)
	}
	// Shift+Tab goes back to the trigger, and the card stays open.
	app.Key("shift+tab")
	if !h.shown() || !app.Find("label:@ada").Focused {
		t.Fatalf("Shift+Tab: shown=%v trigger focused=%v", h.shown(), app.Find("label:@ada").Focused)
	}
	// Escape inside the card closes it and gives the focus back to the
	// trigger, which does not open it again.
	app.Key("tab")
	app.Key("escape")
	app.Settle()
	if h.shown() || !app.Find("label:@ada").Focused {
		t.Fatalf("Escape in the card: shown=%v trigger focused=%v %v\n%s", h.shown(), app.Find("label:@ada").Focused, h.changes, app.Dump())
	}
	// Tab past the card's last control closes it.
	app.Focus("id:away")
	app.Focus("label:@ada")
	app.Key("tab")
	app.Key("tab")
	if h.shown() || !app.Find("id:away").Focused {
		t.Fatalf("Tab out of the card: shown=%v away focused=%v", h.shown(), app.Find("id:away").Focused)
	}
	want := []string{"open:focus:keyboard", "closed:escapeKey:keyboard", "open:focus:keyboard", "closed:focusOut:keyboard"}
	if !slices.Equal(h.changes, want) {
		t.Fatalf("changes = %v, want %v", h.changes, want)
	}
}

func TestHoverCardTriggersSharePayloadController(t *testing.T) {
	ctl := hovercard.NewController()
	var seen []any
	var st primitive.PopupState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		names := map[any]string{"ada": "Ada Lovelace", "alan": "Alan Turing"}
		user := func(id string) core.Node {
			return hovercard.Trigger{Payload: id, View: core.View{TestID: id, Style: core.Style{Width: core.Pt(80)}, Children: []core.Node{
				nsgoui.Button{Label: "@" + id, Text: "@" + id, OnPress: func() {}},
			}}}
		}
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400), Padding: core.Edges{Top: 40, Left: 40}}, Children: []core.Node{
			hovercard.Root{Label: "Profile", Controller: ctl, OnPayloadChange: func(p any, _ *primitive.Details) { seen = append(seen, p) }, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row}, Children: []core.Node{user("ada"), user("alan")}},
				hovercard.Content{SideOffset: 4, View: core.View{TestID: "card", Style: core.Style{Width: core.Pt(140)}, Children: []core.Node{
					core.Dynamic(func(cx *core.Scope) core.Node { st = hovercard.StateOf(cx); return nil }),
					hovercard.Arrow{View: core.View{TestID: "arrow", Style: core.Style{Width: core.Pt(10), Height: core.Pt(5)}}},
					core.Text{ContentFunc: func() string { return names[ctl.Payload()] }},
				}}},
			}},
			core.View{TestID: "away", OnMouseEnter: func(core.MouseEvent) {}, Style: core.Style{Margin: core.Edges{Top: 200}}, Children: text("Away")},
		}}
	}, contract.Desktop)
	app.Hover("id:ada")
	app.Advance(time.Second)
	if !app.Exists("id:card") || ctl.Payload() != "ada" || !slices.Contains(app.Texts(), "Ada Lovelace") {
		t.Fatalf("ada: shown=%v payload=%v", app.Exists("id:card"), ctl.Payload())
	}
	if pos := st.Position(); pos.Side != behavior.SideBottom || !app.Exists("id:arrow") {
		t.Fatalf("position = %+v", pos)
	}
	// The open card moves to the next user at once.
	app.Hover("id:alan")
	if !app.Exists("id:card") || ctl.Payload() != "alan" || !slices.Contains(app.Texts(), "Alan Turing") {
		t.Fatalf("alan: shown=%v payload=%v", app.Exists("id:card"), ctl.Payload())
	}
	card, alan := app.Find("id:card").Bounds(), app.Find("id:alan").Bounds()
	if card.Origin.Y != alan.Origin.Y+alan.Size.Height+4 || card.Origin.X+card.Size.Width/2 != alan.Origin.X+alan.Size.Width/2 {
		t.Fatalf("card %+v is not below alan %+v", card, alan)
	}
	app.Hover("id:away")
	app.Advance(time.Second)
	if app.Exists("id:card") {
		t.Fatal("the card stayed after the pointer left")
	}
	// The controller opens it from outside with a payload.
	var results []hovercard.Result
	app.Post(func() { _ = ctl.Open("ada", func(r hovercard.Result) { results = append(results, r) }) })
	app.Settle()
	if !app.Exists("id:card") || !slices.Contains(app.Texts(), "Ada Lovelace") {
		t.Fatal("Controller.Open did not show the card")
	}
	app.Key("escape")
	if len(results) != 1 || results[0].Reason != behavior.ReasonEscapeKey {
		t.Fatalf("results = %+v", results)
	}
	if want := []any{"ada", "alan", "ada"}; !slices.Equal(seen, want) {
		t.Fatalf("OnPayloadChange saw %v, want %v", seen, want)
	}
}
