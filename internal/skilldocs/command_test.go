package skilldocs

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/command"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Palette lists commands declared as data: a group, a nested Theme page,
// a shortcut that runs whatever the query, and a sync that finishes later.
func Palette(cx *core.Scope, ran *core.Signal[string], sync primitive.AsyncAction) core.Node {
	pick := func(v string, _ *primitive.Details) { ran.Set(v) }
	return command.Root{
		Items: []command.Entry{
			{Group: true, Label: "File", Children: []command.Entry{
				{Value: "new", Label: "New file", Shortcut: "mod+alt+n", OnSelect: pick},
				// Opens a page; Escape, or Backspace in the empty query, goes back.
				{Value: "theme", Label: "Theme", Children: []command.Entry{
					{Value: "light", Label: "Light", OnSelect: pick},
					{Value: "dark", Label: "Dark", OnSelect: pick},
				}},
			}},
			{Separator: true},
			// Pending until sync calls done; OnSelect may cancel it first.
			{Value: "sync", Label: "Sync settings", OnAction: sync},
		},
		View: core.View{Label: "Commands", Children: []core.Node{
			command.Input{View: core.Input{TestID: "query", Placeholder: "Type a command"}},
			command.List{View: core.View{Children: []core.Node{
				command.Empty{View: core.View{Children: text("No results")}},
				command.Entries{
					Item: func(e command.Entry) core.View {
						return core.View{TestID: e.Value, Class: "flex-row gap-2 data-pending:opacity-50", Children: []core.Node{
							command.ItemText{}, // the label, the letters typed in bold
							command.Shortcut{},
						}}
					},
					Heading:   func(label string) core.View { return core.View{Children: text(label)} },
					Separator: func() core.View { return core.View{Style: core.Style{Height: core.Pt(1)}} },
				},
			}}},
		}},
	}
}

// IssueSearch loads issues as the query changes, a page at a time, into a
// virtual list with a status line.
func IssueSearch(cx *core.Scope, load behavior.AsyncLoad[command.Entry]) core.Node {
	query := core.NewSignal(cx, "")
	issues := behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[command.Entry]{Query: query.Get, Load: load})
	return command.Root{
		ItemsFunc:     issues.Items,
		FilterMode:    command.FilterNone, // the server filtered them
		Loading:       issues.Loading,
		Error:         issues.Err,
		OnLoadMore:    issues.LoadMore,
		Query:         query.Get,
		OnQueryChange: func(q string, _ *primitive.Details) { query.Set(q) },
		View: core.View{Label: "Issues", Children: []core.Node{
			command.Input{View: core.Input{TestID: "search"}},
			command.Status{View: core.View{TestID: "status"}}, // "Loading", then the error
			command.List{View: core.View{Children: []core.Node{
				command.Empty{View: core.View{Children: text("No issues")}},
				command.VirtualList{
					View: core.List{Style: core.Style{Height: core.Pt(200)}},
					Row: func(cx *core.Scope, e command.Entry, row behavior.VirtualRow) core.View {
						return core.View{TestID: e.Value, Style: core.Style{Height: core.Pt(30)}, Children: []core.Node{command.ItemText{}}}
					},
				},
			}}},
		}},
	}
}

func TestCommandSnippets(t *testing.T) {
	var ran *core.Signal[string]
	var finish func(error)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		ran = core.NewSignal(cx, "")
		return Palette(cx, ran, func(_ *primitive.Details, done func(error)) { finish = done })
	}, contract.Desktop)
	app.Focus("id:query")
	app.Type("id:query", "them")
	app.Key("enter")
	app.Key("down")
	app.Key("enter")
	if ran.GetUntracked() != "dark" {
		t.Fatalf("ran %q", ran.GetUntracked())
	}
	app.Key("backspace")
	if app.Find("id:query").Text != "them" || !app.Exists("id:theme") {
		t.Fatal("Backspace goes back with the query")
	}
	app.Key("mod+alt+n")
	if ran.GetUntracked() != "new" {
		t.Fatalf("shortcut ran %q", ran.GetUntracked())
	}
	app.Clear("id:query")
	app.Press("id:sync")
	if !app.Find("id:sync").Props.Busy {
		t.Fatal("sync is pending")
	}
	app.Post(func() { finish(nil) })
	app.Settle()
	if app.Find("id:sync").Props.Busy {
		t.Fatal("sync finished")
	}

	load := func(ctx context.Context, q string, page int) ([]command.Entry, bool, error) {
		var out []command.Entry
		for i := page * 10; i < page*10+10; i++ {
			out = append(out, command.Entry{Value: fmt.Sprint("issue-", i), Label: fmt.Sprint(q, " issue ", i)})
		}
		return out, page < 2, nil
	}
	search := nsgotest.Start(t, func(cx *core.Scope) core.Node { return IssueSearch(cx, load) }, contract.Desktop)
	search.Type("id:search", "crash")
	search.WaitUntil(2*time.Second, func() bool { return search.Exists("id:issue-0") })
	search.Focus("id:search")
	search.Key("end")
	// The next page loads below the rows shown, and End goes on to its
	// last issue once it is there.
	search.WaitUntil(2*time.Second, func() bool {
		search.Key("end")
		return search.Exists("id:issue-19")
	})
}
