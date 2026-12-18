package triggermenu_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/triggermenu"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var people = []triggermenu.Suggestion{
	{Value: "alice", Label: "Alice", Group: "Team"},
	{Value: "albert", Label: "Albert", Group: "Team"},
	{Value: "bob", Label: "Bob", Group: "Team", Disabled: true},
	{Value: "carol", Label: "Carol", Group: "Guests"},
}

var channels = []triggermenu.Suggestion{
	{Value: "general", Label: "general"},
	{Value: "random", Label: "random"},
}

func parts(extra ...core.Node) []core.Node {
	return []core.Node{
		triggermenu.Input{View: core.Input{TestID: "input"}},
		triggermenu.Hint{View: core.View{TestID: "hint"}},
		triggermenu.Content{View: core.Overlay{TestID: "content", Children: append([]core.Node{
			triggermenu.List{
				View: core.View{TestID: "list"},
				Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
					it := s()
					return triggermenu.Item{Value: it.Value, View: core.View{
						TestID:   "item-" + it.Value,
						Children: []core.Node{triggermenu.ItemText{}},
					}}
				},
			},
		}, extra...)}},
	}
}

func shown(app *nsgotest.App, list []triggermenu.Suggestion) []string {
	var out []string
	for _, s := range list {
		if app.Exists("id:item-" + s.Value) {
			out = append(out, s.Value)
		}
	}
	return out
}

func text(app *nsgotest.App) string { return app.Find("id:input").Text }

func TestTypingOpensFiltersAndInserts(t *testing.T) {
	var (
		opens   []string
		queries []string
		selects []triggermenu.Selection
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{
				{Char: "@", Items: people},
				{Char: "#", Items: channels},
			},
			OnOpenChange: func(open bool, d *primitive.Details) {
				opens = append(opens, map[bool]string{true: "open", false: "close"}[open]+":"+d.Reason.String())
			},
			OnQueryChange: func(q triggermenu.Query, reason behavior.Reason) {
				queries = append(queries, q.Trigger+q.Text)
			},
			OnSelect: func(sel triggermenu.Selection, d *primitive.Details) { selects = append(selects, sel) },
			View:     core.View{Label: "Message", Children: parts()},
		}
	}, contract.Desktop)

	in := app.Find("id:input")
	if in.Props.Role != core.RoleCombobox || in.Props.Label != "Message" {
		t.Fatalf("input props = %+v", in.Props)
	}
	app.Type("id:input", "hi ")
	if app.Exists("id:content") {
		t.Fatal("content open without a trigger")
	}
	app.Type("id:input", "@")
	if !app.Exists("id:content") || !slices.Equal(shown(app, people), []string{"alice", "albert", "bob", "carol"}) {
		t.Fatalf("@ should open every person: %v", shown(app, people))
	}
	if !app.Find("id:input").Props.Expanded {
		t.Fatal("input should be expanded while open")
	}
	if app.Find("id:list").Props.Role != core.RoleListbox || app.Find("id:item-alice").Props.Role != core.RoleOption {
		t.Fatal("list and item roles")
	}
	app.Type("id:input", "al")
	if got := shown(app, people); !slices.Equal(got, []string{"alice", "albert"}) {
		t.Fatalf("@al shows %v", got)
	}
	if !app.Find("id:item-alice").Props.Selected {
		t.Fatal("the first suggestion should be highlighted")
	}
	app.Key("down")
	app.Key("enter")
	if text(app) != "hi @Albert " || app.Exists("id:content") {
		t.Fatalf("enter: text=%q open=%v", text(app), app.Exists("id:content"))
	}
	if len(selects) != 1 || selects[0].Value != "albert" || selects[0].Trigger != "@" || selects[0].Query != "al" {
		t.Fatalf("selects = %+v", selects)
	}
	if !app.Find("id:input").Focused {
		t.Fatal("focus should stay in the input")
	}
	// Typing after the insertion does not reopen the match.
	app.Type("id:input", "x")
	if app.Exists("id:content") {
		t.Fatal("typing after an insertion reopened the menu")
	}
	// Another trigger opens its own suggestions; a press chooses one.
	app.Type("id:input", " #")
	if got := shown(app, channels); !slices.Equal(got, []string{"general", "random"}) {
		t.Fatalf("# shows %v", got)
	}
	app.Press("id:item-random")
	if text(app) != "hi @Albert x #random " || app.Exists("id:content") {
		t.Fatalf("press: %q", text(app))
	}
	if !app.Find("id:input").Focused {
		t.Fatal("focus should stay in the input after a press")
	}
	if !slices.Contains(queries, "@al") || !slices.Contains(queries, "#") {
		t.Fatalf("queries = %v", queries)
	}
	if !slices.Contains(opens, "open:inputChange") {
		t.Fatalf("opens = %v", opens)
	}
}

func TestBoundaryMidWordAndSpaces(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{
				{Char: "@", Items: people, Spaces: 1, MaxLength: 8},
				{Char: "/", Boundary: triggermenu.BoundaryStart, Items: channels},
			},
			View: core.View{Label: "Message", Children: parts(triggermenu.Empty{View: core.View{TestID: "empty", Children: []core.Node{core.Text{Content: "No one"}}}})},
		}
	}, contract.Desktop)
	app.Type("id:input", "mail@")
	if app.Exists("id:content") {
		t.Fatal("a trigger mid-word should not open")
	}
	app.Clear("id:input")
	app.Type("id:input", "你好@")
	if !app.Exists("id:content") {
		t.Fatal("a trigger after Han text should open")
	}
	app.Clear("id:input")
	app.Type("id:input", "@ ")
	if app.Exists("id:content") {
		t.Fatal("a trigger followed by a space should not open")
	}
	app.Clear("id:input")
	app.Type("id:input", "@al z")
	if !app.Exists("id:content") || !app.Exists("id:empty") {
		t.Fatal("one space is allowed and Empty keeps the menu open")
	}
	app.Type("id:input", " c")
	if app.Exists("id:content") {
		t.Fatal("a second space ends the match")
	}
	app.Clear("id:input")
	app.Type("id:input", "@abcdefghi")
	if app.Exists("id:content") {
		t.Fatal("a query past MaxLength ends the match")
	}
	app.Clear("id:input")
	app.Type("id:input", " /")
	if app.Exists("id:content") {
		t.Fatal("a start-only trigger after a space should not open")
	}
	app.Clear("id:input")
	app.Type("id:input", "/")
	if !app.Exists("id:content") {
		t.Fatal("a start-only trigger at the start should open")
	}
}

func TestEscapeDismissesShortcutReopensAndCaretMoveCloses(t *testing.T) {
	var reasons []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{{Char: "@", Items: people}},
			OnOpenChange: func(open bool, d *primitive.Details) {
				reasons = append(reasons, d.Reason.String())
			},
			View: core.View{Label: "Message", Children: parts()},
		}
	}, contract.Desktop)
	app.Type("id:input", "hey @a")
	app.Key("escape")
	if app.Exists("id:content") {
		t.Fatal("escape should close")
	}
	app.Type("id:input", "l")
	if app.Exists("id:content") {
		t.Fatal("typing in a dismissed match should not reopen it")
	}
	app.Key("ctrl+space")
	if !app.Exists("id:content") || !slices.Equal(shown(app, people), []string{"alice", "albert"}) {
		t.Fatalf("ctrl+space should reopen: %v", shown(app, people))
	}
	// The caret leaving the match closes it; coming back does not reopen.
	app.Select("id:input", 2, 2)
	if app.Exists("id:content") {
		t.Fatal("caret leaving the match should close")
	}
	app.Select("id:input", 7, 7)
	if app.Exists("id:content") {
		t.Fatal("caret moving into a match should not open it")
	}
	if !slices.Contains(reasons, "escapeKey") || !slices.Contains(reasons, "shortcut") || !slices.Contains(reasons, "caretMove") {
		t.Fatalf("reasons = %v", reasons)
	}
	// Deleting and retyping the trigger opens it.
	app.Clear("id:input")
	app.Type("id:input", "@")
	if !app.Exists("id:content") {
		t.Fatal("a new trigger should open")
	}
}

func TestTabAcceptsUndoRestoresQuery(t *testing.T) {
	submitted := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return triggermenu.Root{
			Triggers: []triggermenu.Trigger{{Char: "@", Items: people, After: triggermenu.AfterSubmit}},
			OnSubmit: func(string) { submitted++ },
			View:     core.View{Label: "Message", Children: parts()},
		}
	}, contract.Desktop)
	app.Type("id:input", "@ca")
	app.Key("tab")
	if text(app) != "@Carol " || submitted != 0 || !app.Find("id:input").Focused {
		t.Fatalf("tab: %q submitted=%d", text(app), submitted)
	}
	app.Key("mod+z")
	if text(app) != "@ca" || !app.Exists("id:content") {
		t.Fatalf("undo: %q open=%v", text(app), app.Exists("id:content"))
	}
	app.Key("enter")
	if text(app) != "@Carol " || submitted != 1 {
		t.Fatalf("enter with AfterSubmit: %q submitted=%d", text(app), submitted)
	}
}
