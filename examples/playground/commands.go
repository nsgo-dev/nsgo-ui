package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/command"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// palettesSection shows command palettes: commands declared as data with
// groups, a nested page, shortcuts, recent commands and a slow sync, and
// issues that load as the query changes, a page at a time, in a virtual
// list.
func palettesSection(t theme) core.Node {
	return agent.Section{
		Label: "Palettes",
		Style: t.card(),
		Children: []core.Node{
			title("Palettes"),
			core.Func(palettes),
		},
	}
}

const issueCount = 120

// searchIssues finds the issues whose title holds query, a page of 20 at a
// time after a short delay on cx's clock; "offline" fails.
func searchIssues(ctx context.Context, cx *core.Scope, query string, page int) ([]command.Entry, bool, error) {
	if err := serverDelay(ctx, cx, 150*time.Millisecond); err != nil {
		return nil, false, err
	}
	if query == "offline" {
		return nil, false, errors.New("Could not reach the server")
	}
	var all []command.Entry
	for i := 1; i <= issueCount; i++ {
		title := fmt.Sprintf("Issue %d", i)
		if behavior.MatchText(query, title, behavior.FilterContains) {
			all = append(all, command.Entry{Value: fmt.Sprint("issue-", i), Label: title})
		}
	}
	from := min(page*20, len(all))
	to := min(from+20, len(all))
	return all[from:to], to < len(all), nil
}

func palettes(cx *core.Scope) core.Node {
	t := newTheme(cx)
	last := core.NewSignal(cx, "")
	syncs := 0
	ran := func(v string, d *primitive.Details) { last.Set(v + " · " + d.Reason.String()) }
	items := []command.Entry{
		{Group: true, Label: "File", Children: []command.Entry{
			{Value: "new-file", Label: "New file", Keywords: []string{"create"}, Shortcut: "mod+alt+n", OnSelect: ran},
			{Value: "open-folder", Label: "Open folder", OnSelect: ran},
		}},
		{Separator: true},
		{Group: true, Label: "Preferences", Children: []command.Entry{
			{Value: "theme", Label: "Theme", Children: []command.Entry{
				{Value: "theme-light", Label: "Light", OnSelect: ran},
				{Value: "theme-dark", Label: "Dark", Shortcut: "mod+alt+d", OnSelect: ran},
			}},
			// Sync takes a second, and fails every other time.
			{Value: "sync", Label: "Sync settings", OnAction: func(d *primitive.Details, done func(error)) {
				syncs++
				fail := syncs%2 == 0
				cx.Run(func() {
					cx.AfterFunc(time.Second, func() {
						if fail {
							done(errors.New("sync failed"))
							return
						}
						last.Set("sync · done")
						done(nil)
					})
				})
			}},
			{Value: "telemetry", Label: "Telemetry", Disabled: true},
		}},
	}
	recent := []command.Entry{{Group: true, Label: "Recent", Children: []command.Entry{
		{Value: "recent-open", Label: "Open folder", OnSelect: ran},
	}}}

	rowView := func(id string, extra ...core.Node) core.View {
		return core.View{TestID: id, Class: "data-pending:opacity-60 data-error:text-red-600",
			Style:    t.row().Merge(core.Style{Gap: 8, Focus: &core.Style{Background: t.Hover()}}),
			Children: extra}
	}
	commandsPalette := command.Root{
		Items:      items,
		EmptyItems: recent,
		View: core.View{TestID: "command-list-root", Label: "Command list", Style: core.Style{Gap: 6, Width: core.Pt(300)}, Children: []core.Node{
			command.Input{View: core.Input{TestID: "actions-input", Placeholder: "Type a command", Style: core.Style{Padding: core.Symmetric(6, 8)}}},
			command.List{View: core.View{TestID: "actions-list", Style: core.Style{Gap: 2}, Children: []core.Node{
				command.Empty{View: core.View{Style: t.row().Merge(t.caption()), Children: text("No command matches")}},
				command.Entries{
					View: core.View{Style: core.Style{Gap: 2}},
					Item: func(e command.Entry) core.View {
						icon := "•"
						if len(e.Children) > 0 {
							icon = "›"
						}
						return rowView("actions-"+e.Value,
							command.ItemIcon{Mirror: len(e.Children) > 0, View: core.View{Style: core.Style{Width: core.Pt(12)}, Children: text(icon)}},
							command.ItemText{Text: core.Text{Style: core.Style{FlexGrow: 1}}, Match: core.Style{FontWeight: core.FontWeightBold, Color: t.Accent()}},
							command.Shortcut{View: core.View{Style: t.caption()}},
						)
					},
					Heading: func(label string) core.View {
						return core.View{Style: t.caption().Merge(core.Style{Padding: core.Symmetric(4, 10)}), Children: text(label)}
					},
					Separator: func() core.View {
						return core.View{Style: core.Style{Height: core.Pt(1), Background: t.Border(), Margin: core.Symmetric(4, 0)}}
					},
				},
			}}},
		}},
	}

	query := core.NewSignal(cx, "")
	issues := behavior.NewAsyncOptions(cx, behavior.AsyncOptionsConfig[command.Entry]{
		Query: query.Get,
		Load: func(ctx context.Context, q string, page int) ([]command.Entry, bool, error) {
			return searchIssues(ctx, cx, q, page)
		},
	})
	issuesPalette := command.Root{
		ItemsFunc:     issues.Items,
		FilterMode:    command.FilterNone,
		Loading:       issues.Loading,
		Error:         issues.Err,
		OnLoadMore:    issues.LoadMore,
		Query:         query.Get,
		OnQueryChange: func(q string, _ *primitive.Details) { query.Set(q) },
		OnSelect:      ran,
		View: core.View{TestID: "issues", Label: "Issue search", Style: core.Style{Gap: 6, Width: core.Pt(260)}, Children: []core.Node{
			command.Input{View: core.Input{TestID: "issues-input", Placeholder: "Search issues", Style: core.Style{Padding: core.Symmetric(6, 8)}}},
			command.Status{View: core.View{TestID: "issues-status", Style: t.caption()}, Text: func(st command.StatusState) string {
				switch {
				case st.Loading:
					return "Loading…"
				case st.Err != nil:
					return st.Err.Error()
				}
				return fmt.Sprintf("%d issues", st.Count)
			}},
			command.List{View: core.View{TestID: "issues-list", Children: []core.Node{
				command.Empty{View: core.View{Style: t.row().Merge(t.caption()), Children: text("No issue matches")}},
				command.VirtualList{
					View:          core.List{TestID: "issues-virtual", Style: core.Style{Height: core.Pt(180)}},
					EstimatedSize: 28,
					Row: func(cx *core.Scope, e command.Entry, row behavior.VirtualRow) core.View {
						id := e.Value
						if row.Kept {
							id += "-kept"
						}
						return core.View{TestID: id, Style: t.row().Merge(core.Style{Height: core.Pt(28), Focus: &core.Style{Background: t.Hover()}}),
							Children: []core.Node{command.ItemText{}}}
					},
				},
			}}},
		}},
	}

	return core.View{Style: core.Style{Gap: 10}, Children: []core.Node{
		hstack(16, commandsPalette, issuesPalette),
		core.Text{TestID: "palettes-state", Style: t.caption(), ContentFunc: func() string {
			if l := last.Get(); l != "" {
				return "Last: " + l
			}
			return "No command yet"
		}},
	}}
}
