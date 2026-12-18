package contract_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/field"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// roving is a composite of role holding buttons whose arrow keys move the
// focus; home adds Home and End.
type roving struct {
	role core.Role
	home bool
	ids  []string
}

func (r roving) Render(cx *core.Scope) core.Node {
	g := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: r.home})
	var children []core.Node
	for _, id := range r.ids {
		children = append(children, g.Bind(cx, core.View{TestID: id, Label: id, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text(id)}, behavior.RovingItem{}))
	}
	children = append(children, g.Keys())
	return core.View{Role: r.role, Label: "Tools", Style: core.Style{Direction: core.Row}, Children: children}
}

func TestStricterPatternChecks(t *testing.T) {
	tab := func(id string) core.Node {
		return tabs.Tab{Value: id, View: core.View{TestID: id, Label: id, Children: text(id)}}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			tabs.Root{DefaultValue: "a", View: core.View{Children: []core.Node{
				tabs.List{View: core.View{Children: []core.Node{tab("a"), tab("b")}}},
			}}},
			roving{role: core.RoleToolbar, ids: []string{"x", "y", "z"}},
			popover.Root{Label: "Info", Children: []core.Node{
				popover.Trigger{View: core.View{TestID: "trigger", Children: text("Info")}},
				popover.Content{View: core.View{TestID: "panel", Children: []core.Node{
					nsgoui.Button{Label: "OK", Text: "OK", OnPress: func() {}},
				}}},
			}},
		}}
	}, contract.Desktop)

	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternTabs, contract.PatternOptions{Items: []string{"id:a", "id:b"}})
	}), "has no name")
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternToolbar, contract.PatternOptions{Items: []string{"id:x", "id:y", "id:z"}})
	}), `expected "id:z" focused after end`)
	// A popover's panel is no modal dialog: Tab leaves it.
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})
	}), "Tab moved focus out")

	// The same toolbar with Home and End passes.
	app2 := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return roving{role: core.RoleToolbar, home: true, ids: []string{"x", "y", "z"}}
	}, contract.Desktop)
	contract.CheckPattern(t, app2, contract.PatternToolbar, contract.PatternOptions{Items: []string{"id:x", "id:y", "id:z"}})

	// Tabs outside a tab list are reported.
	app3 := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		g := behavior.NewRovingFocus(cx, behavior.RovingOptions{Axis: behavior.AxisHorizontal, HomeKeys: true})
		var tabs []core.Node
		for _, id := range []string{"a", "b"} {
			tabs = append(tabs, g.Bind(cx, core.View{TestID: id, Label: id, Role: core.RoleTab, OnPress: func(core.PressEvent) {}, Children: text(id)}, behavior.RovingItem{}))
		}
		return core.View{Style: core.Style{Direction: core.Row}, Children: append(tabs, g.Keys())}
	}, contract.Desktop)
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app3, contract.PatternTabs, contract.PatternOptions{Items: []string{"id:a", "id:b"}})
	}), "not inside a tab list")
}

func TestNewPatterns(t *testing.T) {
	item := func(id string) core.Node {
		return menu.Item{Value: id, View: core.View{TestID: id, Label: id, Children: text(id)}}
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			popover.Root{Label: "Options", Children: []core.Node{
				popover.Trigger{View: core.View{TestID: "options", Children: text("Options")}},
				popover.Content{View: core.View{TestID: "options-panel", Children: []core.Node{
					menu.Root{Label: "Actions", Children: []core.Node{
						menu.Trigger{View: core.View{TestID: "actions", Children: text("Actions")}},
						menu.Content{View: core.View{TestID: "actions-menu", Children: []core.Node{item("copy"), item("paste")}}},
					}},
				}}},
			}},
			menu.Root{Label: "Share", Children: []core.Node{
				menu.Trigger{View: core.View{TestID: "share", Children: text("Share")}},
				menu.Content{Presentation: behavior.PresentSheet, View: core.View{TestID: "share-menu", Children: []core.Node{item("mail"), item("print")}}},
			}},
			menu.Root{Label: "Popup", Children: []core.Node{
				menu.Trigger{View: core.View{TestID: "popup", Children: text("Popup")}},
				menu.Content{View: core.View{TestID: "popup-menu", Children: []core.Node{item("one"), item("two")}}},
			}},
			form.Root{View: core.View{Label: "Profile", Children: []core.Node{
				field.Root{Label: "Name", Required: func() bool { return true }, View: core.View{Children: []core.Node{
					nsgoui.Input{TestID: "name"},
				}}},
				field.Root{Label: "Nickname", View: core.View{Children: []core.Node{
					nsgoui.Input{TestID: "nickname"},
				}}},
				form.Submit{View: core.View{TestID: "save", Label: "Save", Children: text("Save")}},
			}}},
		}}
	}, contract.Desktop)

	app.Press("id:options")
	nested := contract.PatternOptions{Trigger: "id:actions", Content: "id:actions-menu", Parent: "id:options-panel", Items: []string{"id:copy", "id:paste"}}
	contract.CheckPattern(t, app, contract.PatternNestedMenu, nested)
	app.Key("escape")
	wantFailure(t, failures(t, func(tb testing.TB) { contract.CheckPattern(tb, app, contract.PatternNestedMenu, nested) }), "must be open")

	sheet := contract.PatternOptions{Trigger: "id:share", Content: "id:share-menu", Items: []string{"id:mail", "id:print"}}
	contract.CheckPattern(t, app, contract.PatternSheetMenu, sheet)
	// A popup menu is no sheet: nothing marks it modal.
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternSheetMenu, contract.PatternOptions{Trigger: "id:popup", Content: "id:popup-menu", Items: []string{"id:one", "id:two"}})
	}), "not marked modal")
	app.Key("escape")

	// The name is named by its field, though no field.Label shows.
	contract.CheckPattern(t, app, contract.PatternFormControl, contract.PatternOptions{Selector: "id:name", Trigger: "id:save", Text: "Ada"})
	// An optional field passes a submit: its value does not start invalid.
	wantFailure(t, failures(t, func(tb testing.TB) {
		contract.CheckPattern(tb, app, contract.PatternFormControl, contract.PatternOptions{Selector: "id:nickname", Trigger: "id:save", Text: "Ada"})
	}), "must start invalid")
	for _, p := range []contract.Pattern{contract.PatternNestedMenu, contract.PatternSheetMenu, contract.PatternFormControl} {
		if p.String() == "" || p.String()[0] == 'P' {
			t.Errorf("%d has no name: %q", p, p.String())
		}
	}
}

func TestAnnouncedChangesDragAndPlatform(t *testing.T) {
	var (
		bridge *agent.Bridge
		moved  []core.Point
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		mv := behavior.NewMove(cx, behavior.MoveOptions{OnEnd: func(e behavior.MoveEvent) { moved = append(moved, e.Offset) }})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(400)}, Children: []core.Node{
			segmented.Root{DefaultValue: "a", View: core.View{Label: "Mode", Style: core.Style{Direction: core.Row}, Children: []core.Node{
				segmented.Item{Value: "a", View: core.View{TestID: "a", Label: "A", Children: text("A")}},
				segmented.Item{Value: "b", View: core.View{TestID: "b", Label: "B", Children: text("B")}},
			}}},
			mv.Bind(core.View{TestID: "handle", Label: "Handle", Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}}),
			core.View{TestID: "target", Style: core.Style{Width: core.Pt(40), Height: core.Pt(40), Margin: core.Edges{Left: 200}}},
			core.Text{TestID: "hint", ContentFunc: func() string { return behavior.FormatShortcut(cx, "mod+k") }},
		}}
	}, contract.Desktop)

	// Announced checks what was said since the previous call, in order.
	app.Announced = []string{"one", "noise", "two"}
	contract.Announced(t, app, "one", "two")
	contract.Announced(t, app)
	app.Announced = []string{"two", "one"}
	wantFailure(t, failures(t, func(tb testing.TB) { contract.Announced(tb, app, "one", "two") }), `"two" not announced in order`)
	app.Announced = []string{"late"}
	wantFailure(t, failures(t, func(tb testing.TB) { contract.Announced(tb, app) }), "want nothing announced")

	// Changes checks the reason and the source of each change.
	changes := contract.Changes(app, bridge)
	app.Focus("id:a")
	app.Key("right")
	changes.Expect(t, contract.ChangeCheck{Label: "Mode", Key: "value", After: "b", Reason: "listNavigation", Source: "keyboard"})
	changes.Expect(t)
	app.Press("id:a")
	if got := changes.All(); len(got) != 1 || got[0].Source != "touch" {
		t.Fatalf("changes = %+v", got)
	}
	wantFailure(t, failures(t, func(tb testing.TB) {
		changes.Expect(tb, contract.ChangeCheck{Label: "Mode", Source: "mouse"})
	}), "no change {label=Mode source=mouse}")
	app.Press("id:b")
	wantFailure(t, failures(t, func(tb testing.TB) { changes.Expect(tb) }), "want no change")

	// Drag moves by a distance or onto another view.
	contract.Drag(app, "id:handle", contract.By(core.Point{X: 30, Y: 10}))
	if len(moved) != 1 || moved[0] != (core.Point{X: 30, Y: 10}) {
		t.Fatalf("moved %v, want by 30,10", moved)
	}
	contract.Drag(app, "id:handle", contract.To("id:target"))
	if len(moved) != 2 || moved[1].X < 150 {
		t.Fatalf("moved %v, want onto the target 200 points right", moved)
	}

	// The platform decides how shortcuts read.
	if got := app.Find("id:hint").Text; got != "⌘K" {
		t.Fatalf("Apple hint = %q", got)
	}
	contract.SetPlatform(app, contract.PlatformOther)
	if got := app.Find("id:hint").Text; got != "Ctrl+K" {
		t.Fatalf("other hint = %q", got)
	}
	if contract.PlatformOther.Env().OS != core.OSWindows || contract.PlatformApple.Env().OS != core.OSMacOS {
		t.Fatal("platform environments")
	}
}
