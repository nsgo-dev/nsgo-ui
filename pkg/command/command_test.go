package command_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/command"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func text(s string) []core.Node { return []core.Node{core.Text{Content: s}} }

type harness struct {
	app    *nsgotest.App
	bridge *agent.Bridge
	ran    []string
	open   bool
	cancel bool
}

func (h *harness) item(id, label string, opts ...func(*command.Item)) command.Item {
	it := command.Item{
		OnSelect: func(v string, d *primitive.Details) {
			h.ran = append(h.ran, v)
			if h.cancel {
				d.Cancel()
			}
		},
		View: core.View{TestID: id, Label: label, Children: text(label)},
	}
	for _, o := range opts {
		o(&it)
	}
	return it
}

func disabled(it *command.Item) { it.View.Disabled = func() bool { return true } }

func keywords(k ...string) func(*command.Item) {
	return func(it *command.Item) { it.Keywords = k }
}

// palette is a Root with a "File" and an "Edit" group, both holding "Copy".
func (h *harness) palette(root command.Root) command.Root {
	root.View.Label = "Commands"
	root.View.TestID = "root"
	root.View.Children = []core.Node{
		command.Input{View: core.Input{TestID: "input", Placeholder: "Search"}},
		command.List{View: core.View{TestID: "list", Children: []core.Node{
			command.Empty{View: core.View{TestID: "empty", Children: text("No results")}},
			command.Group{View: core.View{TestID: "file", Label: "File", Children: []core.Node{
				h.item("new", "New file", keywords("create")),
				h.item("open", "Open file"),
				h.item("copy-file", "Copy"),
			}}},
			command.Group{View: core.View{TestID: "edit", Label: "Edit", Children: []core.Node{
				h.item("cut", "Cut", disabled),
				h.item("copy-edit", "Copy"),
				h.item("paste", "Paste"),
			}}},
		}}},
	}
	return root
}

var ids = []string{"new", "open", "copy-file", "cut", "copy-edit", "paste"}

func shown(app *nsgotest.App, sels ...string) []string {
	var out []string
	for _, id := range sels {
		if len(app.Query("id:"+id)) == 1 {
			out = append(out, id)
		}
	}
	return out
}

func highlighted(app *nsgotest.App) []string {
	var out []string
	for _, id := range ids {
		if v := app.Query("id:" + id); len(v) == 1 && v[0].Props.Selected {
			out = append(out, id)
		}
	}
	return out
}

func startInline(t *testing.T, root command.Root) *harness {
	h := &harness{}
	root = h.palette(root)
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return root
	}, contract.Desktop)
	return h
}

func TestFilterGroupsAndEmpty(t *testing.T) {
	h := startInline(t, command.Root{})
	app := h.app

	if in := app.Find("id:input"); in.Props.Role != core.RoleCombobox || in.Props.Label != "Commands" || !in.Props.Expanded {
		t.Fatalf("input props = %+v", in.Props)
	}
	if app.Find("id:list").Props.Role != core.RoleListbox || app.Find("id:file").Props.Role != core.RoleGroup {
		t.Fatal("list and group roles")
	}
	if got := shown(app, ids...); !slices.Equal(got, ids) {
		t.Fatalf("empty query shows %v", got)
	}
	if app.Exists("id:empty") {
		t.Fatal("empty shown while commands match")
	}

	app.Type("id:input", "past")
	if got := shown(app, ids...); !slices.Equal(got, []string{"paste"}) {
		t.Fatalf("\"past\" shows %v", got)
	}
	if got := shown(app, "file", "edit"); !slices.Equal(got, []string{"edit"}) {
		t.Fatalf("groups shown = %v, want the File group hidden", got)
	}

	// Keywords match too.
	app.Clear("id:input")
	app.Type("id:input", "create")
	if got := shown(app, ids...); !slices.Equal(got, []string{"new"}) {
		t.Fatalf("keyword shows %v", got)
	}

	app.Clear("id:input")
	app.Type("id:input", "zzz")
	if got := shown(app, append([]string{"file", "edit"}, ids...)...); len(got) != 0 {
		t.Fatalf("no match still shows %v", got)
	}
	if !app.Exists("id:empty") || app.Find("id:empty").Props.Role != core.RoleStatus {
		t.Fatal("empty should show with RoleStatus")
	}

	app.Clear("id:input")
	if app.Exists("id:empty") || len(shown(app, ids...)) != len(ids) {
		t.Fatal("clearing the query should show every command")
	}
}

func TestCommandPattern(t *testing.T) {
	h := startInline(t, command.Root{})
	var items []string
	for _, id := range ids {
		items = append(items, "id:"+id)
	}
	contract.CheckPattern(t, h.app, contract.PatternCommand, contract.PatternOptions{
		Trigger: "id:input", Content: "id:list", Items: items, Disabled: []string{"id:cut"},
	})
	if len(h.ran) != 0 {
		t.Fatalf("the pattern ran %v", h.ran)
	}
}

func TestKeyboardHighlightAndEnter(t *testing.T) {
	var values []string
	h := startInline(t, command.Root{
		OnValueChange: func(v string, d *primitive.Details) { values = append(values, v+":"+d.Reason.String()) },
	})
	app := h.app
	app.Focus("id:input")

	if got := highlighted(app); !slices.Equal(got, []string{"new"}) {
		t.Fatalf("initial highlight = %v", got)
	}
	steps := []struct{ key, want string }{
		{"down", "open"},
		{"down", "copy-file"},
		{"down", "copy-edit"}, // the disabled Cut is skipped
		{"end", "paste"},
		{"down", "new"}, // wraps
		{"up", "paste"},
		{"home", "new"},
	}
	for _, s := range steps {
		app.Key(s.key)
		if got := highlighted(app); !slices.Equal(got, []string{s.want}) {
			t.Fatalf("after %s highlight = %v, want %s", s.key, got, s.want)
		}
	}
	if !app.Find("id:input").Focused {
		t.Fatal("focus should stay in the input")
	}

	// Typing resets the highlight to the first match.
	app.Key("down")
	app.Type("id:input", "co")
	if got := highlighted(app); !slices.Equal(got, []string{"copy-file"}) {
		t.Fatalf("typing highlight = %v", got)
	}
	app.Key("down")
	app.Key("enter")
	if !slices.Equal(h.ran, []string{"Edit > Copy"}) {
		t.Fatalf("enter ran %v", h.ran)
	}

	// A query matching only a disabled command highlights nothing.
	app.Clear("id:input")
	app.Type("id:input", "cut")
	app.Key("enter")
	if len(highlighted(app)) != 0 || len(h.ran) != 1 {
		t.Fatalf("disabled cut: highlight=%v ran=%v", highlighted(app), h.ran)
	}
	if !app.Find("id:cut").Props.Disabled {
		t.Fatal("cut should be disabled")
	}

	app.Clear("id:input")
	app.Press("id:open")
	if !slices.Equal(h.ran, []string{"Edit > Copy", "File > Open file"}) {
		t.Fatalf("press ran %v", h.ran)
	}
	if !slices.Contains(values, "copy-file:inputChange") && !slices.Contains(values, "File > Copy:inputChange") {
		t.Fatalf("value changes = %v", values)
	}
}

func TestAgentRunsByLabel(t *testing.T) {
	h := startInline(t, command.Root{})
	app := h.app
	app.Type("id:input", "paste")

	all := []string{"File > New file", "File > Open file", "File > Copy", "Edit > Cut", "Edit > Copy", "Edit > Paste"}
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Commands"},
		Components: []contract.ComponentCheck{{
			Ref:     "Commands",
			Kind:    "command",
			Actions: []string{"back", "run"},
			State:   map[string]any{"query": "paste", "value": "Edit > Paste"},
			Items:   all,
		}},
	})

	act := func(args ...any) agent.ActResult {
		var res agent.ActResult
		app.Post(func() {
			res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Commands", Action: "run", Args: args}})
		})
		app.Settle()
		return res
	}
	if res := act("New file"); !res.OK {
		t.Fatalf("run by a filtered-out label: %+v", res.Error)
	}
	if res := act("edit > copy"); !res.OK {
		t.Fatalf("run by group: %+v", res.Error)
	}
	if res := act("Copy"); res.OK || !strings.Contains(res.Error.Message, "ambiguous") {
		t.Fatalf("ambiguous label: %+v", res)
	}
	if res := act("Cut"); res.OK || !strings.Contains(res.Error.Message, "disabled") {
		t.Fatalf("disabled command: %+v", res)
	}
	if res := act("Nope"); res.OK {
		t.Fatal("unknown command ran")
	}
	if res := act(); !res.OK {
		t.Fatalf("run without arguments runs the highlighted command: %+v", res.Error)
	}
	want := []string{"File > New file", "Edit > Copy", "Edit > Paste"}
	if !slices.Equal(h.ran, want) {
		t.Fatalf("ran %v, want %v", h.ran, want)
	}
}

func TestRootDisabled(t *testing.T) {
	h := startInline(t, command.Root{View: core.View{Disabled: func() bool { return true }}})
	app := h.app
	if !app.Find("id:open").Props.Disabled {
		t.Fatal("commands of a disabled palette should be disabled")
	}
	var res agent.ActResult
	app.Post(func() {
		res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Commands", Action: "run", Args: []any{"Open file"}}})
	})
	app.Settle()
	if res.OK || len(h.ran) != 0 {
		t.Fatalf("disabled palette ran: %v %+v", h.ran, res)
	}
}

func startDialog(t *testing.T, d command.Dialog) *harness {
	h := &harness{}
	d.Label = "Command palette"
	d.OnOpenChange = func(open bool, _ *primitive.Details) { h.open = open }
	d.Children = []core.Node{
		dialog.Trigger{View: core.View{TestID: "trigger", Children: text("Commands")}},
		dialog.Backdrop{View: core.View{TestID: "backdrop"}},
		dialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(300), Height: core.Pt(240)}, Children: []core.Node{
			h.palette(command.Root{}),
		}}},
	}
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		h.bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(600), Height: core.Pt(400)}, Children: []core.Node{
			core.Input{TestID: "page", Label: "Page"},
			d,
		}}
	}, contract.Desktop)
	return h
}

func TestDialogShortcutFocusAndCloseAfterRun(t *testing.T) {
	h := startDialog(t, command.Dialog{})
	app := h.app

	contract.CheckPattern(t, app, contract.PatternDialog, contract.PatternOptions{Trigger: "id:trigger", Content: "id:panel"})

	app.Focus("id:page")
	app.Key("mod+k")
	if !h.open || len(app.Query("id:panel")) != 1 {
		t.Fatal("Mod+K should open the dialog")
	}
	contract.CheckFocus(t, app, "id:input")
	for range 3 {
		app.Key("tab")
	}
	if app.Find("id:page").Focused {
		t.Fatal("focus escaped the dialog")
	}
	app.Focus("id:input")
	app.Type("id:input", "paste")
	app.Key("enter")
	if !slices.Equal(h.ran, []string{"Edit > Paste"}) || h.open {
		t.Fatalf("enter: ran=%v open=%v", h.ran, h.open)
	}
	contract.CheckFocus(t, app, "id:page")

	// Escape closes and returns focus too.
	app.Key("mod+k")
	app.Key("escape")
	if h.open {
		t.Fatal("escape should close")
	}
	contract.CheckFocus(t, app, "id:page")
}

func TestDialogKeepsOpenWhenCanceledOrConfigured(t *testing.T) {
	c := startDialog(t, command.Dialog{})
	c.cancel = true
	c.app.Key("mod+k")
	c.app.Press("id:open")
	if !c.open || len(c.ran) != 1 {
		t.Fatalf("canceled run: open=%v ran=%v", c.open, c.ran)
	}

	h := startDialog(t, command.Dialog{NoCloseOnSelect: true})
	app := h.app
	app.Key("mod+k")
	app.Press("id:open")
	if !h.open || len(h.ran) != 1 {
		t.Fatalf("NoCloseOnSelect: open=%v ran=%v", h.open, h.ran)
	}
}

func TestDialogAgentRunsWithoutOpening(t *testing.T) {
	h := startDialog(t, command.Dialog{})
	app := h.app
	contract.CheckAgentReady(t, app, h.bridge, contract.AgentReadyOptions{
		RequiredLabels: []string{"Commands", "Command palette"},
		Components: []contract.ComponentCheck{
			{Ref: "Commands", Kind: "command", Actions: []string{"back", "run"}, State: map[string]any{"query": ""}},
			{Ref: "Command palette", Kind: "dialog", State: map[string]any{"open": false}},
		},
	})
	var res agent.ActResult
	app.Post(func() {
		res = h.bridge.Act(context.Background(), []agent.Step{{Ref: "Commands", Action: "run", Args: []any{"File > Open file"}}})
	})
	app.Settle()
	if !res.OK || !slices.Equal(h.ran, []string{"File > Open file"}) {
		t.Fatalf("run: %+v ran=%v", res.Error, h.ran)
	}
	if h.open || len(app.Query("id:panel")) != 0 {
		t.Fatal("running a command should not open the dialog")
	}
}
