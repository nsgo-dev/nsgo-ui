package command_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/command"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func row(id, label string) core.View {
	return core.View{TestID: id, Label: label, Style: core.Style{Height: core.Pt(24)}, Children: text(label)}
}

func act(app *nsgotest.App, bridge *agent.Bridge, action string, args ...any) agent.ActResult {
	var res agent.ActResult
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Commands", Action: action, Args: args}})
	})
	app.Settle()
	return res
}

func chain2[A, B any](fns ...func(A, B)) func(A, B) {
	return func(a A, b B) {
		for _, fn := range fns {
			if fn != nil {
				fn(a, b)
			}
		}
	}
}

func isShown(app *nsgotest.App, id string) bool { return len(app.Query("id:"+id)) == 1 }

func isHighlighted(app *nsgotest.App, id string) bool {
	v := app.Query("id:" + id)
	return len(v) == 1 && v[0].Props.Selected
}

// states styles the data states the tests read through hasData.
const states = "data-pending:opacity-50 data-error:opacity-25 data-loading:opacity-75 data-mirror:opacity-10"

func hasData(app *nsgotest.App, id, data string) bool {
	want := map[string]float32{"pending": 0.5, "error": 0.25, "loading": 0.75, "mirror": 0.1}[data]
	return app.Find("id:"+id).Style.Opacity == want
}

// pagesPalette is a palette whose "Theme…" item opens a theme page.
type pagesPalette struct {
	app    *nsgotest.App
	bridge *agent.Bridge
	ran    []string
	pages  []string
	query  []string
}

func startPages(t *testing.T, root command.Root, setup ...func(*core.Scope)) *pagesPalette {
	p := &pagesPalette{}
	record := func(v string, d *primitive.Details) { p.ran = append(p.ran, v+":"+d.Reason.String()) }
	root.View.Label = "Commands"
	root.OnPagesChange = chain2(root.OnPagesChange, func(pages []string, d *primitive.Details) {
		p.pages = append(p.pages, strings.Join(pages, "/")+":"+d.Reason.String())
	})
	root.OnQueryChange = chain2(root.OnQueryChange, func(q string, d *primitive.Details) {
		p.query = append(p.query, q+":"+d.Reason.String())
	})
	root.View.Children = []core.Node{
		command.Input{View: core.Input{TestID: "input"}},
		command.List{View: core.View{TestID: "list", Children: []core.Node{
			command.Empty{View: core.View{TestID: "empty", Children: text("No results")}},
			command.Page{View: core.View{TestID: "home", Children: []core.Node{
				command.Item{Value: "new", OnSelect: record, View: row("new", "New file")},
				command.Item{Value: "theme", Page: "theme", View: row("theme", "Theme…")},
				command.Separator{View: core.View{TestID: "sep", Style: core.Style{Height: core.Pt(1)}}},
				command.Item{Value: "quit", OnSelect: record, View: row("quit", "Quit")},
			}}},
			command.Page{Value: "theme", View: core.View{TestID: "theme-page", Label: "Theme", Children: []core.Node{
				command.Item{Value: "light", OnSelect: record, View: row("light", "Light")},
				command.Item{Value: "dark", OnSelect: record, View: row("dark", "Dark")},
			}}},
		}}},
	}
	p.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		p.bridge = agent.New(cx, agent.Options{})
		for _, fn := range setup {
			fn(cx)
		}
		return root
	}, contract.Desktop)
	return p
}

func TestPagesOpenEscapeAndBackspace(t *testing.T) {
	p := startPages(t, command.Root{})
	app := p.app
	log := contract.Changes(app, p.bridge)
	if isShown(app, "theme-page") || !isShown(app, "home") {
		t.Fatal("the first page should show alone")
	}
	app.Focus("id:input")
	app.Type("id:input", "them")
	if !isHighlighted(app, "theme") {
		t.Fatal("typing should highlight Theme…")
	}
	app.Key("enter")
	if !isShown(app, "theme-page") || isShown(app, "home") {
		t.Fatal("Enter on Theme… should open the theme page")
	}
	if app.Find("id:input").Text != "" || !isHighlighted(app, "light") {
		t.Fatalf("a page opens with an empty query and its first item highlighted: %q", app.Find("id:input").Text)
	}
	if !isShown(app, "light") || !isShown(app, "dark") || isShown(app, "new") {
		t.Fatal("the theme page lists its items alone")
	}

	// Escape clears the query first, then goes back.
	app.Type("id:input", "dk")
	if isShown(app, "light") || !isShown(app, "dark") {
		t.Fatal("fuzzy \"dk\" should match Dark alone")
	}
	app.Key("escape")
	if app.Find("id:input").Text != "" || !isShown(app, "theme-page") {
		t.Fatal("Escape should clear the query and stay on the page")
	}
	app.Key("escape")
	if !isShown(app, "home") || app.Find("id:input").Text != "them" {
		t.Fatalf("Escape on an empty query should go back and restore %q, got %q", "them", app.Find("id:input").Text)
	}
	if !isHighlighted(app, "theme") {
		t.Fatal("going back should highlight the item that opened the page")
	}

	// Backspace in the empty query goes back and restores the query.
	app.Key("enter")
	app.Key("backspace")
	if !isShown(app, "home") || app.Find("id:input").Text != "them" {
		t.Fatalf("Backspace should go back with the query restored, got %q", app.Find("id:input").Text)
	}

	// Backspace with text only edits it.
	app.Key("enter")
	app.Type("id:input", "l")
	app.KeyPress("id:input", "Backspace")
	if !isShown(app, "theme-page") {
		t.Fatal("Backspace with a query should not go back")
	}

	want := []string{"theme:itemPress", ":escapeKey", "theme:itemPress", ":back", "theme:itemPress"}
	if !slices.Equal(p.pages, want) {
		t.Fatalf("pages changes = %v, want %v", p.pages, want)
	}
	if !slices.Contains(p.query, ":itemPress") || !slices.Contains(p.query, ":escapeKey") || !slices.Contains(p.query, "them:back") {
		t.Fatalf("query changes = %v", p.query)
	}
	log.Expect(t,
		contract.ChangeCheck{Key: "pages", After: []string{"theme"}, Reason: "itemPress", Source: "keyboard"},
		contract.ChangeCheck{Key: "pages", After: []string{}, Reason: "escapeKey", Source: "keyboard"},
	)
}

func TestPagesControlledAndAgents(t *testing.T) {
	var pages *core.Signal[[]string]
	allow := true
	p := startPages(t, command.Root{
		Pages: func() []string { return pages.Get() },
		OnPagesChange: func(next []string, d *primitive.Details) {
			if !allow {
				d.Cancel()
				return
			}
			pages.Set(next)
		},
	}, func(cx *core.Scope) { pages = core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string]) })
	app := p.app
	contract.CheckAgentReady(t, app, p.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Commands", Kind: "command", Actions: []string{"back", "run"},
			Items: []string{"new", "theme", "quit", "light", "dark"},
		}},
	})

	allow = false
	app.Press("id:theme")
	if isShown(app, "theme-page") {
		t.Fatal("a canceled page change should keep the first page")
	}
	allow = true
	if res := act(app, p.bridge, "run", "Theme…"); !res.OK {
		t.Fatalf("run Theme…: %+v", res.Error)
	}
	if !isShown(app, "theme-page") || !slices.Equal(pages.GetUntracked(), []string{"theme"}) {
		t.Fatalf("agent run should open the page: %v", pages.GetUntracked())
	}
	// Commands on other pages run by name, without moving there.
	if res := act(app, p.bridge, "run", "Quit"); !res.OK || !isShown(app, "theme-page") {
		t.Fatalf("run Quit from the theme page: %+v", res.Error)
	}
	if res := act(app, p.bridge, "run", "theme > dark"); !res.OK {
		t.Fatalf("run Theme > Dark: %+v", res.Error)
	}
	if res := act(app, p.bridge, "back"); !res.OK || isShown(app, "theme-page") {
		t.Fatalf("back: %+v", res.Error)
	}
	if res := act(app, p.bridge, "back"); res.OK {
		t.Fatal("back on the first page should fail")
	}
	if !slices.Equal(p.ran, []string{"quit:imperative", "dark:imperative"}) {
		t.Fatalf("ran %v", p.ran)
	}

	// Pages set from outside show at once.
	app.Post(func() { pages.Set([]string{"theme"}) })
	app.Settle()
	if !isShown(app, "theme-page") || !isHighlighted(app, "light") {
		t.Fatal("a controlled page shows with its first item highlighted")
	}
}

func TestSeparatorHidesWithNothingToSeparate(t *testing.T) {
	p := startPages(t, command.Root{})
	app := p.app
	if !isShown(app, "sep") || !app.Find("id:sep").Props.ElementsHidden {
		t.Fatal("the separator shows between items, hidden from assistive technology")
	}
	app.Type("id:input", "quit")
	if isShown(app, "sep") {
		t.Fatal("a separator with nothing before it should hide")
	}
}

func dataItems(ran *[]string) []command.Entry {
	sel := func(v string, d *primitive.Details) { *ran = append(*ran, v+":"+d.Reason.String()) }
	return []command.Entry{
		{Group: true, Label: "File", Children: []command.Entry{
			{Value: "new", Label: "New file", Shortcut: "mod+shift+n", OnSelect: sel},
			{Value: "open", Label: "Open folder", OnSelect: sel},
		}},
		{Separator: true},
		{Group: true, Label: "View", Children: []command.Entry{
			{Value: "theme", Label: "Theme", Children: []command.Entry{
				{Value: "light", Label: "Light", OnSelect: sel},
				{Value: "dark", Label: "Dark", Shortcut: "mod+shift+d", OnSelect: sel},
			}},
			{Value: "zen", Label: "Zen mode", Disabled: true, OnSelect: sel},
		}},
	}
}

type dataPalette struct {
	app    *nsgotest.App
	bridge *agent.Bridge
	ran    []string
}

func startData(t *testing.T, root command.Root) *dataPalette {
	d := &dataPalette{}
	if root.Items == nil && root.ItemsFunc == nil {
		root.Items = dataItems(&d.ran)
	}
	root.View.Label = "Commands"
	root.View.Children = []core.Node{
		command.Input{View: core.Input{TestID: "input"}},
		command.List{View: core.View{TestID: "list", Children: []core.Node{
			command.Empty{View: core.View{TestID: "empty", Children: text("No results")}},
			command.Status{View: core.View{TestID: "status"}},
			command.Entries{
				Item: func(e command.Entry) core.View {
					return core.View{TestID: e.Value, Children: []core.Node{
						command.ItemIcon{View: core.View{TestID: "icon-" + e.Value}},
						command.ItemText{Text: core.Text{TestID: "text-" + e.Value}},
						command.Shortcut{View: core.View{TestID: "keys-" + e.Value}},
					}}
				},
				Heading:   func(label string) core.View { return core.View{TestID: "heading-" + label, Children: text(label)} },
				Separator: func() core.View { return core.View{TestID: "separator", Style: core.Style{Height: core.Pt(1)}} },
			},
		}}},
	}
	d.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		d.bridge = agent.New(cx, agent.Options{})
		return root
	}, contract.Desktop)
	return d
}

func spans(app *nsgotest.App, id string) string {
	v := app.Find("id:" + id)
	runes := []rune(v.Text)
	var b strings.Builder
	at := 0
	for _, s := range v.Spans {
		if s.Style.Font.Weight != core.FontWeightBold {
			continue
		}
		b.WriteString(string(runes[at:s.Start]) + "[" + string(runes[s.Start:s.End]) + "]")
		at = s.End
	}
	b.WriteString(string(runes[at:]))
	return b.String()
}

func TestDataItemsGroupsSeparatorsAndNestedPages(t *testing.T) {
	d := startData(t, command.Root{})
	app := d.app
	for _, id := range []string{"heading-File", "new", "open", "separator", "heading-View", "theme", "zen"} {
		if !isShown(app, id) {
			t.Fatalf("%s should show", id)
		}
	}
	if !app.Find("id:zen").Props.Disabled {
		t.Fatal("zen mode is disabled")
	}
	app.Focus("id:input")
	app.Type("id:input", "of")
	if !isShown(app, "open") || isShown(app, "theme") || isShown(app, "separator") || isShown(app, "heading-View") {
		t.Fatal("\"of\" should list Open folder alone, without the separator and the empty group")
	}
	if got := spans(app, "text-open"); got != "[O]pen [f]older" {
		t.Fatalf("ItemText spans = %q", got)
	}
	// Fuzzy ranks the better match first.
	app.Clear("id:input")
	app.Type("id:input", "e")
	if !isHighlighted(app, "theme") && !isHighlighted(app, "new") && !isHighlighted(app, "open") {
		t.Fatal("typing highlights the best match")
	}

	app.Clear("id:input")
	app.Type("id:input", "them")
	app.Key("enter")
	if !isShown(app, "light") || !isShown(app, "dark") || isShown(app, "new") {
		t.Fatal("Theme should open its page")
	}
	app.Key("down")
	app.Key("enter")
	if !slices.Equal(d.ran, []string{"dark:itemPress"}) {
		t.Fatalf("ran %v", d.ran)
	}
	app.Key("escape")
	if !isShown(app, "theme") || isShown(app, "dark") || app.Find("id:input").Text != "them" || !isHighlighted(app, "theme") {
		t.Fatal("Escape goes back to the first page with its query")
	}

	contract.CheckAgentReady(t, app, d.bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{
			Ref: "Commands", Kind: "command",
			Items: []string{"new", "open", "theme", "light", "dark", "zen"},
		}},
	})
	if res := act(app, d.bridge, "run", "Light"); !res.OK {
		t.Fatalf("run Light: %+v", res.Error)
	}
	if res := act(app, d.bridge, "run", "zen"); res.OK || !strings.Contains(res.Error.Message, "disabled") {
		t.Fatalf("run zen: %+v", res)
	}
}

func TestShortcutsRunWhileFilteredOrOnAnotherPage(t *testing.T) {
	d := startData(t, command.Root{})
	app := d.app
	if got := app.Find("id:keys-new").Props.ElementsHidden; !got {
		t.Fatal("the Shortcut part is hidden from assistive technology")
	}
	if txt := app.Texts(); !slices.Contains(txt, "⇧⌘N") {
		t.Fatalf("the Shortcut part should show ⇧⌘N, texts %q", txt)
	}
	app.Focus("id:input")
	app.Type("id:input", "zzz")
	app.Key("mod+shift+n")
	// Dark is on a page that is not open.
	app.Key("mod+shift+d")
	if !slices.Equal(d.ran, []string{"new:keyboard", "dark:keyboard"}) {
		t.Fatalf("shortcuts ran %v", d.ran)
	}

	app.Clear("id:input")
	contract.SetPlatform(app, contract.PlatformOther)
	if txt := app.Texts(); !slices.Contains(txt, "Ctrl+Shift+N") {
		t.Fatalf("other platforms write Ctrl+Shift+N, texts %q", txt)
	}
}

func TestMarkupShortcutRunsWhileHidden(t *testing.T) {
	var ran []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return command.Root{View: core.View{Label: "Commands", Children: []core.Node{
			command.Input{View: core.Input{TestID: "input"}},
			command.List{View: core.View{Children: []core.Node{
				command.Item{Value: "save", Shortcut: "mod+s", OnSelect: func(v string, d *primitive.Details) { ran = append(ran, v+":"+d.Reason.String()) },
					View: core.View{TestID: "save", Label: "Save", Children: []core.Node{command.Shortcut{View: core.View{TestID: "keys"}}}}},
				command.Item{View: row("other", "Other")},
			}}},
		}}}
	}, contract.Desktop)
	app.Type("id:input", "other")
	if isShown(app, "save") {
		t.Fatal("save should be filtered out")
	}
	app.Key("mod+s")
	if !slices.Equal(ran, []string{"save:keyboard"}) {
		t.Fatalf("ran %v", ran)
	}
}

func TestDialogShortcutsRunWhileOpen(t *testing.T) {
	var ran []string
	open := false
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			core.Input{TestID: "page"},
			command.Dialog{Label: "Palette", OnOpenChange: func(o bool, _ *primitive.Details) { open = o }, Children: []core.Node{
				dialog.Content{View: core.View{Children: []core.Node{
					command.Root{View: core.View{Label: "Commands", Children: []core.Node{
						command.Input{View: core.Input{TestID: "input"}},
						command.List{View: core.View{Children: []core.Node{
							command.Item{Value: "save", Shortcut: "mod+s", OnSelect: func(v string, _ *primitive.Details) { ran = append(ran, v) }, View: row("save", "Save")},
						}}},
					}}},
				}}},
			}},
		}}
	}, contract.Desktop)
	app.Focus("id:page")
	app.Key("mod+s")
	if len(ran) != 0 {
		t.Fatalf("a closed palette's shortcut ran %v", ran)
	}
	app.Key("mod+k")
	app.Key("mod+s")
	if !slices.Equal(ran, []string{"save"}) || open {
		t.Fatalf("shortcut in the open palette: ran %v open %v", ran, open)
	}
}

func TestOnSelectCancelsAction(t *testing.T) {
	var ran []string
	cancel := true
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return command.Root{
			OnAction: func(v string, _ *primitive.Details, done func(error)) { ran = append(ran, "root:"+v); done(nil) },
			View: core.View{Label: "Commands", Children: []core.Node{
				command.Input{View: core.Input{TestID: "input"}},
				command.List{View: core.View{Children: []core.Node{
					command.Item{Value: "a", View: row("a", "Alpha"),
						OnSelect: func(v string, d *primitive.Details) {
							ran = append(ran, "select:"+v)
							if cancel {
								d.Cancel()
							}
						},
						OnAction: func(_ *primitive.Details, done func(error)) { ran = append(ran, "action:a"); done(nil) }},
					command.Item{Value: "b", View: row("b", "Beta")},
				}}},
			}},
		}
	}, contract.Desktop)
	app.Press("id:a")
	cancel = false
	app.Press("id:a")
	app.Press("id:b")
	want := []string{"select:a", "select:a", "action:a", "root:b"}
	if !slices.Equal(ran, want) {
		t.Fatalf("ran %v, want %v", ran, want)
	}
}

func TestPendingActionInDialog(t *testing.T) {
	var finish func(error)
	var open bool
	var bridge *agent.Bridge
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			command.Dialog{Label: "Palette", OnOpenChange: func(o bool, _ *primitive.Details) { open = o }, Children: []core.Node{
				dialog.Content{View: core.View{Children: []core.Node{
					command.Root{PendingAnnouncement: "Deleting", View: core.View{Label: "Commands", Children: []core.Node{
						command.Input{View: core.Input{TestID: "input"}},
						command.List{View: core.View{Children: []core.Node{
							command.Item{Value: "delete", View: core.View{TestID: "delete", Label: "Delete", Class: states, Children: text("Delete")},
								OnAction: func(_ *primitive.Details, done func(error)) { finish = done }},
						}}},
					}}},
				}}},
			}},
		}}
	}, contract.Desktop)
	app.Key("mod+k")
	app.Press("id:delete")
	if !open || !hasData(app, "delete", "pending") || !app.Find("id:delete").Props.Busy {
		t.Fatalf("a running action keeps the dialog open and the item pending: open=%v", open)
	}
	app.Advance(primitive.PendingAnnouncementDelay)
	contract.Announced(t, app, "Deleting")
	calls := 0
	prev := finish
	finish = nil
	app.Press("id:delete")
	if finish != nil {
		calls++
	}
	if calls != 0 {
		t.Fatal("a pending item ignores presses")
	}
	app.Post(func() { prev(errors.New("disk full")) })
	app.Settle()
	if !open || !hasData(app, "delete", "error") || hasData(app, "delete", "pending") {
		t.Fatal("a failed action leaves the dialog open and the item in the error state")
	}
	var snapErr string
	app.Post(func() {
		for _, c := range bridge.Snapshot() {
			if c.Label == "Commands" {
				snapErr = fmt.Sprint(c.State["error"])
			}
		}
	})
	app.Settle()
	if snapErr != "disk full" {
		t.Fatalf("agent error state = %q", snapErr)
	}

	// An agent's run waits for the action, then the dialog closes.
	var res agent.ActResult
	app.Post(func() {
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Commands", Action: "run", Args: []any{"Delete"}}}, func(r agent.ActResult) { res = r })
	})
	app.Settle()
	if res.OK || res.Error != nil || hasData(app, "delete", "error") {
		t.Fatalf("run finished before the action: %+v", res)
	}
	app.Post(func() { finish(nil) })
	app.Settle()
	if !res.OK || open {
		t.Fatalf("after the action: %+v open=%v", res, open)
	}
}

func TestStatusAsyncAndLoadMore(t *testing.T) {
	var (
		load    *core.Signal[bool]
		fail    *core.Signal[error]
		items   *core.Signal[[]command.Entry]
		loadsAt []int
	)
	page := func(from, n int) []command.Entry {
		var out []command.Entry
		for i := from; i < from+n; i++ {
			out = append(out, command.Entry{Value: fmt.Sprint("issue-", i), Label: fmt.Sprint("Issue ", i)})
		}
		return out
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		load = core.NewSignal(cx, true)
		fail = core.NewSignalFunc[error](cx, nil, func(a, b error) bool { return a == b })
		items = core.NewSignalFunc[[]command.Entry](cx, nil, func(a, b []command.Entry) bool { return false })
		return command.Root{
			ItemsFunc:  items.Get,
			FilterMode: command.FilterNone,
			Loading:    load.Get,
			Error:      fail.Get,
			OnLoadMore: func() { loadsAt = append(loadsAt, len(items.GetUntracked())) },
			View: core.View{TestID: "root", Class: states, Label: "Issues", Children: []core.Node{
				command.Input{View: core.Input{TestID: "input"}},
				command.List{View: core.View{TestID: "list", Children: []core.Node{
					command.Empty{View: core.View{TestID: "empty", Children: text("No issues")}},
					command.Status{View: core.View{TestID: "status", Class: states}},
					command.Entries{Item: func(e command.Entry) core.View { return core.View{TestID: e.Value} }},
				}}},
			}},
		}
	}, contract.Desktop)
	if !app.Find("id:list").Props.Busy || !hasData(app, "status", "loading") || !hasData(app, "root", "loading") {
		t.Fatal("loading: the list is busy, the status and root show loading")
	}
	if !slices.Contains(app.Texts(), "Loading") || isShown(app, "empty") {
		t.Fatal("loading shows the status text and no empty state")
	}
	app.Post(func() {
		load.Set(false)
		fail.Set(errors.New("offline"))
	})
	app.Settle()
	if !hasData(app, "status", "error") || !slices.Contains(app.Texts(), "offline") || !isShown(app, "empty") {
		t.Fatal("a failure shows in the status")
	}
	app.Post(func() {
		fail.Set(nil)
		items.Set(page(0, 3))
	})
	app.Settle()
	app.Focus("id:input")
	app.Key("end")
	app.Key("end")
	if !slices.Equal(loadsAt, []int{3}) {
		t.Fatalf("OnLoadMore ran at %v, want once at 3", loadsAt)
	}
	app.Post(func() { items.Set(append(page(0, 3), page(3, 3)...)) })
	app.Settle()
	app.Key("end")
	if !slices.Equal(loadsAt, []int{3, 6}) || !isHighlighted(app, "issue-5") {
		t.Fatalf("OnLoadMore ran at %v", loadsAt)
	}

	// New results in the same places show as themselves.
	app.Post(func() { items.Set(page(10, 6)) })
	app.Settle()
	if isShown(app, "issue-0") || !isShown(app, "issue-10") || !isHighlighted(app, "issue-10") {
		t.Fatal("rows should follow the new results")
	}
}

func TestEmptyItemsWhileQueryEmpty(t *testing.T) {
	d := startData(t, command.Root{
		EmptyItems: []command.Entry{{Group: true, Label: "Recent", Children: []command.Entry{{Value: "recent-open", Label: "Open folder"}}}},
	})
	app := d.app
	if !isShown(app, "recent-open") || isShown(app, "new") || !isShown(app, "heading-Recent") {
		t.Fatal("an empty query lists EmptyItems")
	}
	app.Type("id:input", "new")
	if isShown(app, "recent-open") || !isShown(app, "new") {
		t.Fatal("a query lists Items")
	}
}

func TestNoAutoHighlightNoLoopAndHover(t *testing.T) {
	var reasons []string
	h := startInline(t, command.Root{
		NoAutoHighlight: true,
		NoLoop:          true,
		OnValueChange:   func(v string, d *primitive.Details) { reasons = append(reasons, d.Reason.String()) },
	})
	app := h.app
	app.Focus("id:input")
	if len(highlighted(app)) != 0 {
		t.Fatal("NoAutoHighlight highlights nothing at first")
	}
	app.Type("id:input", "co")
	if len(highlighted(app)) != 0 {
		t.Fatal("NoAutoHighlight highlights nothing as the query changes")
	}
	app.Key("down")
	if got := highlighted(app); !slices.Equal(got, []string{"copy-file"}) {
		t.Fatalf("down highlights %v", got)
	}
	app.Key("down")
	app.Key("down")
	if got := highlighted(app); !slices.Equal(got, []string{"copy-edit"}) {
		t.Fatalf("NoLoop stops at the last: %v", got)
	}
	app.Clear("id:input")
	app.Hover("id:paste")
	if got := highlighted(app); !slices.Equal(got, []string{"paste"}) {
		t.Fatalf("hover highlights %v", got)
	}
	if !slices.Contains(reasons, behavior.ReasonHover.String()) {
		t.Fatalf("reasons %v", reasons)
	}
	app.Hover("id:cut")
	if got := highlighted(app); !slices.Equal(got, []string{"paste"}) {
		t.Fatal("hovering a disabled item keeps the highlight")
	}
}

func TestTouchRunsAndSources(t *testing.T) {
	h := startInline(t, command.Root{})
	app := h.app
	log := contract.Changes(app, h.bridge)
	app.Touch("id:paste", core.Point{X: 2, Y: 2}).Lift()
	if !slices.Equal(h.ran, []string{"Edit > Paste"}) {
		t.Fatalf("a tap ran %v", h.ran)
	}
	app.Type("id:input", "op")
	log.Expect(t, contract.ChangeCheck{Key: "query", After: "op", Reason: "inputChange", Source: "keyboard"})
	if res := act(app, h.bridge, "run"); !res.OK {
		t.Fatalf("run: %+v", res.Error)
	}
}

func TestControlledQueryAndValue(t *testing.T) {
	var query, value *core.Signal[string]
	h := &harness{}
	root := h.palette(command.Root{
		Query:         func() string { return query.Get() },
		OnQueryChange: func(q string, _ *primitive.Details) { query.Set(strings.ToLower(q)) },
		Value:         func() string { return value.Get() },
		OnValueChange: func(v string, _ *primitive.Details) { value.Set(v) },
	})
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		query, value = core.NewSignal(cx, ""), core.NewSignal(cx, "")
		return root
	}, contract.Desktop)
	app := h.app
	app.Type("id:input", "PASTE")
	if query.GetUntracked() != "paste" || app.Find("id:input").Text != "paste" {
		t.Fatalf("controlled query = %q", query.GetUntracked())
	}
	if got := value.GetUntracked(); got != "Edit > Paste" {
		t.Fatalf("controlled value = %q", got)
	}
	app.Post(func() { value.Set("") })
	app.Settle()
	if got := value.GetUntracked(); got != "Edit > Paste" {
		t.Fatalf("an emptied controlled value goes back to the best match, got %q", got)
	}
}

func TestCountAnnouncement(t *testing.T) {
	h := startInline(t, command.Root{})
	app := h.app
	app.Announced = nil
	app.Type("id:input", "co")
	app.Advance(command.CountAnnounceDelay)
	contract.Announced(t, app, "2 results")
	app.Type("id:input", "zz")
	app.Advance(command.CountAnnounceDelay)
	contract.Announced(t, app, "No results")

	quiet := startInline(t, command.Root{NoCountAnnouncement: true})
	quiet.app.Announced = nil
	quiet.app.Type("id:input", "co")
	quiet.app.Advance(command.CountAnnounceDelay)
	contract.Announced(t, quiet.app)
}

func TestVirtualListMovesThroughEveryCommand(t *testing.T) {
	var all []command.Entry
	for i := range 1000 {
		all = append(all, command.Entry{Value: fmt.Sprint("c", i), Label: fmt.Sprint("Command ", i)})
	}
	var loads int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return command.Root{Items: all, OnLoadMore: func() { loads++ }, View: core.View{Label: "Commands", Children: []core.Node{
			command.Input{View: core.Input{TestID: "input"}},
			command.List{View: core.View{Children: []core.Node{
				command.VirtualList{
					View:          core.List{TestID: "virtual", Style: core.Style{Height: core.Pt(200)}},
					EstimatedSize: 20,
					Row: func(cx *core.Scope, e command.Entry, row behavior.VirtualRow) core.View {
						id := e.Value
						if row.Kept {
							id += "-kept"
						}
						return core.View{TestID: id, Style: core.Style{Height: core.Pt(20)}}
					},
				},
			}}},
		}}}
	}, contract.Desktop)
	if isShown(app, "c999") {
		t.Fatal("rows far from the viewport should not render")
	}
	if got := app.Find("id:c0").Props.Description; got != "1 of 1000" {
		t.Fatalf("description = %q", got)
	}
	app.Focus("id:input")
	app.Key("end")
	app.Settle()
	if !isHighlighted(app, "c999") && !isHighlighted(app, "c999-kept") {
		t.Fatal("End highlights and reveals the last command")
	}
	if loads == 0 {
		t.Fatal("reaching the end runs OnLoadMore")
	}
	app.Type("id:input", "Command 5")
	if !isHighlighted(app, "c5") {
		t.Fatal("typing highlights the best match")
	}
}

func TestItemIconMirrorsInRTL(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return command.Root{Items: []command.Entry{{Value: "back", Label: "Back"}}, View: core.View{Label: "Commands", Children: []core.Node{
			command.Input{View: core.Input{TestID: "input"}},
			command.List{View: core.View{Children: []core.Node{
				command.Entries{Item: func(e command.Entry) core.View {
					return core.View{TestID: e.Value, Style: core.Style{Direction: core.Row, Width: core.Pt(200)}, Children: []core.Node{
						command.ItemIcon{Mirror: true, View: core.View{TestID: "icon", Class: states, Style: core.Style{Width: core.Pt(16), Height: core.Pt(16)}}},
						command.ItemText{Text: core.Text{TestID: "label"}},
					}}
				}},
			}}},
		}}}
	}, contract.Desktop)
	if !app.Find("id:icon").Props.ElementsHidden || hasData(app, "icon", "mirror") {
		t.Fatal("ItemIcon is hidden from assistive technology and not mirrored left to right")
	}
	contract.CheckRTL(t, app, contract.PatternOptions{LayoutOnly: true, Items: []string{"id:icon", "id:label"}})
	rtl := contract.PlatformApple.Env()
	rtl.RTL = true
	app.SetEnvironment(rtl)
	if !hasData(app, "icon", "mirror") || app.Find("id:icon").Style.Transform.ScaleX != -1 {
		t.Fatal("ItemIcon with Mirror flips in RTL")
	}
}
