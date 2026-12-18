package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tokeninput"
	"github.com/nsgo-dev/nsgo-ui/pkg/triggermenu"
	"github.com/nsgo-dev/nsgo/core"
)

// triggersSection showcases triggermenu: @ mentions in groups with icons,
// # channels loaded as the query changes, / commands with arguments and
// hints, and @ in a token input whose picks resolve into tokens.
func triggersSection(t theme) core.Node {
	return agent.Section{
		Label: "Trigger menus",
		Style: t.card(),
		Children: []core.Node{
			title("Trigger menus"),
			core.Func(triggerMenus),
		},
	}
}

var teammates = []triggermenu.Suggestion{
	{Value: "ada", Label: "Ada Lovelace", Group: "Team", Keywords: []string{"math"}},
	{Value: "alan", Label: "Alan Turing", Group: "Team"},
	{Value: "grace", Label: "Grace Hopper", Group: "Team"},
	{Value: "linus", Label: "Linus Torvalds", Group: "Guests", Disabled: true},
	{Value: "zhang", Label: "张三", Group: "Guests", Keywords: []string{"zhang san"}},
}

var slashCommands = []triggermenu.Suggestion{
	{Value: "status", Label: "status", Args: []triggermenu.Arg{
		{Name: "status", Hint: "<status>", Required: true, Items: []string{"available", "busy", "away"}},
		{Name: "until", Hint: "[until]", Items: []string{"30m", "1h", "4h", "today"}},
	}},
	{Value: "remind", Label: "remind", Args: []triggermenu.Arg{{Name: "what", Hint: "<what>", Required: true}}},
	{Value: "shrug", Label: "shrug", After: triggermenu.AfterSubmit},
}

var channelNames = []string{"general", "random", "design", "dev", "dev-ops", "docs", "releases"}

// loadChannels finds the channels starting with the query after a short
// delay, as a server would; "offline" fails.
func loadChannels(ctx context.Context, cx *core.Scope, q string) ([]triggermenu.Suggestion, bool, error) {
	if err := serverDelay(ctx, cx, 150*time.Millisecond); err != nil {
		return nil, false, err
	}
	if q == "offline" {
		return nil, false, errors.New("Channels are offline")
	}
	var out []triggermenu.Suggestion
	for _, c := range channelNames {
		if strings.HasPrefix(c, q) {
			out = append(out, triggermenu.Suggestion{Value: c})
		}
	}
	return out, false, nil
}

func triggerMenus(cx *core.Scope) core.Node {
	t := newTheme(cx)
	last := core.NewSignal(cx, "")
	sent := core.NewSignal(cx, "")
	draft := core.NewSignal(cx, "")

	menu := func(prefix string, extra ...core.Node) core.Node {
		return triggermenu.Content{View: core.Overlay{TestID: prefix + "-menu", Placement: core.PlaceBottom, Offset: 4, Children: []core.Node{
			core.View{Style: t.list().Merge(core.Style{Width: core.Pt(220)}), Children: append([]core.Node{
				triggermenu.Status{View: core.View{TestID: prefix + "-status", Style: t.caption()}},
				triggermenu.Empty{View: core.View{TestID: prefix + "-empty", Style: t.row().Merge(t.caption()), Children: text("No match")}},
				triggermenu.List{
					View: core.View{TestID: prefix + "-list", Style: core.Style{Gap: 2}},
					Heading: func(cx *core.Scope, group string) core.Node {
						return triggermenu.GroupLabel{View: core.View{Style: t.row().Merge(t.caption()), Children: text(group)}}
					},
					Separator: func(cx *core.Scope) core.Node {
						return triggermenu.Separator{View: core.View{Style: core.Style{Height: core.Pt(1), Background: t.Border()}}}
					},
					Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
						it := s()
						children := []core.Node{triggermenu.ItemText{}}
						if it.Group != "" {
							children = append([]core.Node{triggermenu.ItemIcon{View: core.View{Children: text("●")}}}, children...)
						}
						if len(it.Args) > 0 {
							children = append(children, core.Text{Content: "…", Style: t.caption()})
						}
						return triggermenu.Item{Value: it.Value, View: core.View{
							TestID:   prefix + "-item-" + it.Value,
							Style:    t.row().Merge(core.Style{Gap: 6}),
							Children: children,
						}}
					},
				},
			}, extra...)},
		}}}
	}

	composer := triggermenu.Root{
		Triggers: []triggermenu.Trigger{
			{Char: "@", Items: teammates, Spaces: 1, MaxLength: 24},
			{Char: "#", Load: func(ctx context.Context, q string, _ int) ([]triggermenu.Suggestion, bool, error) {
				return loadChannels(ctx, cx, q)
			}, Pattern: nil, Filter: behavior.FilterStartsWith},
			{Char: "/", Boundary: triggermenu.BoundaryStart, Items: slashCommands, Filter: behavior.FilterStartsWith},
		},
		Value:         draft.Get,
		OnValueChange: func(v string, _ *primitive.Details) { draft.Set(v) },
		OnSelect: func(sel triggermenu.Selection, d *primitive.Details) {
			args := ""
			for _, a := range sel.Suggestion.Args {
				if v, ok := sel.Args[a.Name]; ok {
					args += " " + a.Name + "=" + v
				}
			}
			last.Set(fmt.Sprintf("%s%s%s (%s)", sel.Trigger, sel.Value, args, d.Reason))
		},
		OnSubmit: func(text string) {
			sent.Set(strings.TrimSpace(text))
			draft.Set("")
		},
		View: core.View{Label: "Message", Style: core.Style{Gap: 6}, Children: []core.Node{
			core.Text{Content: "Message (@ people, # channels, / commands at the start)"},
			triggermenu.Input{View: core.Input{TestID: "tm-input", Placeholder: "Type @, # or /", Style: t.control()}},
			triggermenu.Hint{View: core.View{TestID: "tm-hint", Style: t.caption().Merge(core.Style{Padding: core.Symmetric(0, 2)})}},
			menu("tm"),
		}},
	}

	recipients := tokeninput.Root{
		View: core.View{Label: "Recipients", Style: core.Style{Gap: 6}, Children: []core.Node{
			core.Text{Content: "Recipients (@ adds a person as a token)"},
			hstack(6,
				tokeninput.List{
					View: core.View{TestID: "tm-tokens", Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 4}},
					Row: func(cx *core.Scope, token func() string) core.Node {
						tok := token()
						return tokeninput.Token{View: core.View{
							TestID:   "tm-tok-" + tok,
							Class:    "data-pending:opacity-50",
							Style:    t.control(),
							Children: []core.Node{core.Text{ContentFunc: token}},
						}}
					},
				},
				triggermenu.Root{
					Triggers: []triggermenu.Trigger{{
						Char:  "@",
						Items: teammates,
						Insert: func(s triggermenu.Suggestion, _ triggermenu.InsertDetails) string {
							return s.Label
						},
					}},
					Resolve: func(sel triggermenu.Selection, _ *primitive.Details, done func(string, error)) {
						cx.AfterFunc(300*time.Millisecond, func() { done(sel.Suggestion.Label+" <"+sel.Value+"@example.com>", nil) })
					},
					View: core.View{Label: "Recipient", Style: core.Style{FlexGrow: 1}, Children: []core.Node{
						triggermenu.Input{View: core.Input{TestID: "tm-tok-input", Placeholder: "@name", Style: t.control().Merge(core.Style{Width: core.Pt(180)})}},
						menu("tr"),
					}},
				},
			),
		}},
	}

	return core.View{Style: core.Style{Gap: 14}, Children: []core.Node{
		composer,
		core.Text{TestID: "tm-last", Style: t.caption(), ContentFunc: func() string { return "Last pick: " + last.Get() }},
		core.Text{TestID: "tm-sent", Style: t.caption(), ContentFunc: func() string { return "Sent: " + sent.Get() }},
		recipients,
	}}
}
