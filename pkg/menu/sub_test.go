package menu_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// editor is a menu with a submenu, checkbox and radio items.
type editor struct {
	app      *nsgotest.App
	bridge   *agent.Bridge
	selected []string
	changes  []string
	subOpen  []string
	wrap     *core.Signal[bool]
	size     string
}

func row(id, label string, extra ...core.Node) core.View {
	return core.View{TestID: id, Label: label, Style: core.Style{Height: core.Pt(20)}, Children: append(text(label), extra...),
		Class: "data-destructive:opacity-50 data-checked:opacity-75 data-unchecked:opacity-25"}
}

func startEditor(t *testing.T, sheet bool) *editor {
	t.Helper()
	e := &editor{size: "small"}
	e.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		e.bridge = agent.New(cx, agent.Options{})
		e.wrap = core.NewSignal(cx, false)
		content := menu.Content{Align: core.AlignStart, View: core.View{TestID: "menu", Style: core.Style{Width: core.Pt(120)}, Children: []core.Node{
			menu.Item{Value: "new", Shortcut: "mod+n", View: row("new", "New", menu.Shortcut{View: core.View{TestID: "new-keys"}})},
			menu.Sub{OnOpenChange: func(open bool, d *primitive.Details) {
				e.subOpen = append(e.subOpen, map[bool]string{true: "open", false: "closed"}[open]+":"+d.Reason.String())
			}, Children: []core.Node{
				menu.SubTrigger{Value: "share", View: row("share", "Share")},
				menu.SubContent{View: core.View{TestID: "share-menu", Style: core.Style{Width: core.Pt(100)}, Children: []core.Node{
					menu.Item{Value: "email", View: row("email", "Email")},
					menu.Item{Value: "link", View: row("link", "Copy link")},
					menu.CheckboxItem{Value: "public", View: row("public", "Public")},
				}}},
			}},
			menu.CheckboxItem{Value: "wrap", Checked: e.wrap.Get,
				OnCheckedChange: func(v bool, d *primitive.Details) {
					e.changes = append(e.changes, "wrap:"+map[bool]string{true: "on", false: "off"}[v]+":"+d.Reason.String()+":"+source(d))
					e.wrap.Set(v)
				},
				View: row("wrap", "Word wrap", menu.ItemIndicator{View: core.View{TestID: "wrap-check", Children: text("✓")}})},
			menu.Separator{},
			menu.RadioGroup{DefaultValue: "small", OnValueChange: func(v string, d *primitive.Details) {
				e.size = v
				e.changes = append(e.changes, "size:"+v+":"+d.Reason.String())
			}, View: core.View{TestID: "sizes", Children: []core.Node{
				menu.GroupLabel{View: core.View{TestID: "sizes-label", Children: text("Text size")}},
				menu.RadioItem{Value: "small", View: row("small", "Small", menu.ItemIndicator{View: core.View{TestID: "small-check", Children: text("•")}})},
				menu.RadioItem{Value: "large", View: row("large", "Large", menu.ItemIndicator{View: core.View{TestID: "large-check", Children: text("•")}})},
				menu.RadioItem{Value: "huge", CloseOnSelect: true, View: row("huge", "Huge")},
			}}},
			menu.Item{Value: "delete", Destructive: true, View: row("delete", "Delete", menu.ItemIcon{View: core.View{TestID: "delete-icon"}})},
		}}}
		if sheet {
			content.Presentation = behavior.PresentSheet
		}
		return core.View{Style: core.Style{Width: core.Pt(390), Height: core.Pt(500), AlignItems: core.AlignStart}, Children: []core.Node{
			menu.Root{
				Label: "Edit",
				OnSelect: func(v string, d *primitive.Details) {
					e.selected = append(e.selected, v+":"+d.Reason.String()+":"+source(d))
				},
				Children: []core.Node{
					menu.Trigger{View: core.View{TestID: "trigger", Style: core.Style{Width: core.Pt(60)}, Children: text("Edit")}},
					content,
				},
			},
			core.View{TestID: "page", Style: core.Style{Margin: core.Edges{Top: 400}}, Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
		}}
	}, contract.Desktop)
	return e
}

func (e *editor) shown(id string) bool { return e.app.Exists("id:" + id) }

var editorItems = []string{"id:new", "id:share", "id:wrap", "id:small", "id:large", "id:huge", "id:delete"}

func TestSubmenuPattern(t *testing.T) {
	e := startEditor(t, false)
	contract.CheckPattern(t, e.app, contract.PatternMenu, contract.PatternOptions{Trigger: "id:trigger", Content: "id:menu", Items: editorItems})
	contract.CheckPattern(t, e.app, contract.PatternSubmenu, contract.PatternOptions{
		Trigger: "id:trigger", Content: "id:menu", Items: editorItems,
		SubTrigger: "id:share", SubContent: "id:share-menu", SubItems: []string{"id:email", "id:link", "id:public"},
	})
	contract.CheckPattern(t, e.app, contract.PatternMenuCheckItems, contract.PatternOptions{
		Trigger: "id:trigger", Content: "id:menu",
		Checkboxes: []string{"id:wrap"}, Radios: []string{"id:small", "id:large"},
	})
}

func TestSubmenuKeyboardAndActivation(t *testing.T) {
	e := startEditor(t, false)
	app := e.app
	app.Focus("id:trigger")
	app.Key("enter")
	app.Key("down")
	contract.CheckFocus(t, app, "id:share")
	app.Key("right")
	contract.CheckFocus(t, app, "id:email")
	// Up and Down stay in the submenu and loop around.
	app.Key("up")
	contract.CheckFocus(t, app, "id:public")
	app.Key("down")
	contract.CheckFocus(t, app, "id:email")
	// Typeahead keeps to the submenu's items.
	app.Key("c")
	contract.CheckFocus(t, app, "id:link")
	app.Key("enter")
	if e.shown("menu") || e.shown("share-menu") {
		t.Fatal("activating a submenu item did not close the whole menu")
	}
	contract.CheckFocus(t, app, "id:trigger")
	if !slices.Equal(e.selected, []string{"link:itemPress:keyboard"}) {
		t.Fatalf("selected = %v", e.selected)
	}
	if !slices.Equal(e.subOpen, []string{"open:triggerPress", "closed:itemPress"}) {
		t.Fatalf("submenu changes = %v", e.subOpen)
	}

	// A press on the SubTrigger opens the submenu; one outside both closes
	// them.
	app.Press("id:trigger")
	app.Press("id:share")
	if !e.shown("share-menu") {
		t.Fatal("a press on the SubTrigger did not open the submenu")
	}
	app.PressAt("id:page", core.Point{X: 5, Y: 5})
	if e.shown("menu") || e.shown("share-menu") {
		t.Fatal("a press outside left the menus open")
	}
}

// source names d's source, "pointer" for a mouse or a finger: what a
// press is depends on the platform the tests run on.
func source(d *primitive.Details) string {
	switch s := d.Source.String(); s {
	case "mouse", "touch":
		return "pointer"
	default:
		return s
	}
}

func TestSubmenuRTL(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("a platform's window keeps its layout direction when the test switches the environment")
	}
	e := startEditor(t, false)
	app := e.app
	rtl := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, RTL: true}
	app.SetEnvironment(rtl)
	app.Focus("id:trigger")
	app.Key("enter")
	app.Key("down")
	app.Key("right")
	if e.shown("share-menu") {
		t.Fatal("Right opened the submenu in RTL")
	}
	app.Key("left")
	contract.CheckFocus(t, app, "id:email")
	sub, trig := app.Find("id:share-menu").Frame, app.Find("id:share")
	if tb, sb := trig.Frame, sub; windowX(app, "id:share-menu")+sb.Size.Width > windowX(app, "id:share")+0.5 {
		t.Fatalf("the submenu does not lie left of its trigger in RTL: sub %v, trigger %v", sb, tb)
	}
	app.Key("right")
	if e.shown("share-menu") {
		t.Fatal("Right did not close the submenu in RTL")
	}
	contract.CheckFocus(t, app, "id:share")
}

// windowX is the x of sel's view in the window.
func windowX(app *nsgotest.App, sel string) core.Points {
	var x core.Points
	for v := app.Find(sel); v != nil; v = v.Parent {
		x += v.Frame.Origin.X
	}
	return x
}

func TestSubmenuHoverAndSafeArea(t *testing.T) {
	e := startEditor(t, false)
	app := e.app
	app.Press("id:trigger")
	app.Hover("id:share")
	contract.CheckFocus(t, app, "id:share")
	if e.shown("share-menu") {
		t.Fatal("the submenu opened before the hover delay")
	}
	app.Advance(menu.DefaultSubOpenDelay)
	if !e.shown("share-menu") {
		t.Fatal("resting on the SubTrigger did not open the submenu")
	}
	contract.CheckFocus(t, app, "id:share") // the pointer leaves the focus on the trigger
	if got := e.subOpen[len(e.subOpen)-1]; got != "open:hover" {
		t.Fatalf("last submenu change = %q", got)
	}

	// Leaving the trigger toward the submenu, across the next item, keeps
	// it open; the next item does not take the hover.
	share := app.Find("id:share").Frame
	app.HoverAt("id:share", core.Point{X: share.Size.Width - 2, Y: share.Size.Height - 1})
	app.HoverAt("id:wrap", core.Point{X: share.Size.Width - 1, Y: 2})
	if !e.shown("share-menu") {
		t.Fatal("crossing the safe area closed the submenu")
	}
	contract.CheckFocus(t, app, "id:share")
	app.Hover("id:link")
	app.Advance(time.Second)
	if !e.shown("share-menu") {
		t.Fatal("the submenu closed with the pointer on it")
	}
	contract.CheckFocus(t, app, "id:link")

	// Straight down, off the safe area, closes it and the item takes the
	// hover.
	app.HoverAt("id:share", core.Point{X: 5, Y: share.Size.Height - 1})
	app.HoverAt("id:wrap", core.Point{X: 5, Y: 10})
	if e.shown("share-menu") {
		t.Fatal("moving off the safe area left the submenu open")
	}
	contract.CheckFocus(t, app, "id:wrap")

	// A pointer resting in the safe area closes it after the timeout.
	app.Hover("id:share")
	app.Advance(menu.DefaultSubOpenDelay)
	app.HoverAt("id:share", core.Point{X: share.Size.Width - 2, Y: share.Size.Height - 1})
	app.HoverAt("id:wrap", core.Point{X: share.Size.Width - 1, Y: 2})
	app.Advance(behavior.DefaultSafeAreaTimeout)
	if e.shown("share-menu") {
		t.Fatal("the safe area did not expire")
	}

	// Leaving before the delay opens nothing.
	app.Hover("id:share")
	app.Hover("id:new")
	app.Advance(time.Second)
	if e.shown("share-menu") {
		t.Fatal("a pointer that left the trigger before the delay opened the submenu")
	}
}

func TestCheckboxAndRadioItems(t *testing.T) {
	e := startEditor(t, false)
	app := e.app
	app.Press("id:trigger")
	if app.Exists("id:wrap-check") || !app.Exists("id:small-check") || app.Exists("id:large-check") {
		t.Fatal("indicators do not follow the checked state")
	}
	app.Press("id:wrap")
	if !e.shown("menu") || !app.Find("id:wrap").Props.Checked || !app.Exists("id:wrap-check") {
		t.Fatal("a checkbox item did not check and stay open")
	}
	app.Hover("id:wrap") // the pointer focuses the item
	app.Key("space")
	if e.wrap.GetUntracked() {
		t.Fatal("Space did not uncheck the checkbox item")
	}
	app.Press("id:large")
	if !e.shown("menu") || e.size != "large" || !app.Exists("id:large-check") || app.Exists("id:small-check") {
		t.Fatalf("radio item: shown=%v size=%v", e.shown("menu"), e.size)
	}
	app.Press("id:large") // the chosen item stays chosen
	app.Press("id:huge")  // CloseOnSelect
	if e.shown("menu") || e.size != "huge" {
		t.Fatalf("CloseOnSelect radio: shown=%v size=%v", e.shown("menu"), e.size)
	}
	want := []string{"wrap:on:itemPress:pointer", "wrap:off:itemPress:keyboard", "size:large:itemPress", "size:huge:itemPress"}
	if !slices.Equal(e.changes, want) {
		t.Fatalf("changes = %v, want %v", e.changes, want)
	}
	p := "pointer"
	if !slices.Equal(e.selected, []string{"wrap:itemPress:" + p, "wrap:itemPress:keyboard", "large:itemPress:" + p, "large:itemPress:" + p, "huge:itemPress:" + p}) {
		t.Fatalf("selected = %v", e.selected)
	}
}

func TestItemParts(t *testing.T) {
	e := startEditor(t, false)
	app := e.app
	app.Press("id:trigger")
	if v := app.Find("id:wrap"); v.Props.Role != core.RoleMenuItemCheckbox {
		t.Fatalf("checkbox item role %v", v.Props.Role)
	}
	if v := app.Find("id:small"); v.Props.Role != core.RoleMenuItemRadio || !v.Props.Checked {
		t.Fatalf("radio item role %v checked %v", v.Props.Role, v.Props.Checked)
	}
	if v := app.Find("id:sizes"); v.Props.Role != core.RoleGroup {
		t.Fatalf("radio group role %v", v.Props.Role)
	}
	if o := app.Find("id:delete").Style.Opacity; o != 0.5 {
		t.Fatalf("a destructive item lacks its data state: opacity %v", o)
	}
	if s, l := app.Find("id:small").Style.Opacity, app.Find("id:large").Style.Opacity; s != 0.75 || l != 0.25 {
		t.Fatalf("radio items lack their checked data states: opacity %v, %v", s, l)
	}
	keys := func() string { return app.Find("id:new-keys").Children[0].Text }
	if got := keys(); got != "⌘N" && got != "Ctrl+N" {
		t.Fatalf("Shortcut part shows %q", got)
	}
	if nsgotest.Target() == "" {
		// A platform writes its own shortcuts whatever the environment.
		contract.SetPlatform(app, contract.PlatformOther)
		if got := keys(); got != "Ctrl+N" {
			t.Fatalf("Shortcut part shows %q off Apple platforms", got)
		}
	}
	if v := app.Find("id:share"); v.Props.Role != core.RoleMenuItem || v.Props.Expanded {
		t.Fatalf("SubTrigger role %v expanded %v", v.Props.Role, v.Props.Expanded)
	}
}

func TestMenuAgentSubmenusAndCheckItems(t *testing.T) {
	e := startEditor(t, false)
	app := e.app
	contract.CheckAgentReady(t, app, e.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Edit"},
		Components: []contract.ComponentCheck{{
			Ref: "Edit", Kind: "menu", State: map[string]any{"open": false},
			Actions: []string{"activate", "close", "open", "setOpen", "toggle"},
			Items:   []string{"new", "wrap", "small", "large", "huge", "delete"},
		}},
		Reveals: []contract.RevealCheck{
			{Step: agent.Step{Ref: "Word wrap", Action: "setChecked", Args: []any{true}}, Shown: []string{"id:menu"}},
			{Step: agent.Step{Ref: "Public", Action: "toggle"}, Shown: []string{"id:menu", "id:share-menu"}},
		},
	})
	if !e.wrap.GetUntracked() {
		t.Fatal("setChecked did not check the item")
	}
	app.Post(func() {
		act := func(steps ...agent.Step) agent.ActResult { return e.bridge.Act(context.Background(), steps) }
		if res := act(agent.Step{Ref: "Text size", Action: "setValue", Args: []any{"Large"}}); !res.OK {
			t.Errorf("setValue: %+v", res)
		}
		// The menu reaches its submenu's items; the submenu is a menu too.
		if res := act(agent.Step{Ref: "Edit", Action: "activate", Args: []any{"Copy link"}}); !res.OK {
			t.Errorf("activate a submenu item from the menu: %+v", res)
		}
		if res := act(agent.Step{Ref: "Share", Action: "activate", Args: []any{"email"}}); !res.OK {
			t.Errorf("activate on the submenu: %+v", res)
		}
	})
	app.Settle()
	if e.size != "large" || !slices.Equal(e.selected, []string{"link:imperative:agent", "email:imperative:agent"}) {
		t.Fatalf("size=%v selected=%v", e.size, e.selected)
	}
	app.Post(func() {
		for _, c := range e.bridge.Snapshot() {
			if c.Label == "Share" && (c.Component != "menu" || len(c.Items) != 3) {
				t.Errorf("submenu component = %+v", c)
			}
		}
	})
	app.Settle()
}

func TestSheetSubmenuReplacesLevel(t *testing.T) {
	e := startEditor(t, true)
	app := e.app
	app.Press("id:trigger")
	app.Press("id:share")
	if !e.shown("share-menu") || e.shown("menu") {
		t.Fatalf("sheet submenu: sub shown=%v, parent shown=%v; want the submenu in its parent's place", e.shown("share-menu"), e.shown("menu"))
	}
	contract.CheckFocus(t, app, "id:email")
	app.Key("escape")
	if e.shown("share-menu") || !e.shown("menu") {
		t.Fatal("Escape did not go back to the parent level")
	}
	contract.CheckFocus(t, app, "id:share")
	app.Press("id:share")
	app.Press("id:link")
	if e.shown("menu") || e.shown("share-menu") {
		t.Fatal("activating a sheet submenu's item left the menu open")
	}
}
