package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/triggermenu"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Composer is a message field with @ mentions and / commands.
func Composer(cx *core.Scope, sent *[]triggermenu.Selection) core.Node {
	people := []triggermenu.Suggestion{
		{Value: "ada", Label: "Ada Lovelace", Group: "Team"},
		{Value: "alan", Label: "Alan Turing", Group: "Team"},
	}
	commands := []triggermenu.Suggestion{
		{Value: "status", Label: "status", Args: []triggermenu.Arg{
			{Name: "status", Hint: "<status>", Required: true, Items: []string{"available", "busy", "away"}},
			{Name: "until", Hint: "[until]", Items: []string{"30m", "1h", "today"}},
		}},
	}
	return triggermenu.Root{
		Triggers: []triggermenu.Trigger{
			{Char: "@", Items: people, Spaces: 1},
			{Char: "/", Boundary: triggermenu.BoundaryStart, Items: commands},
		},
		OnSelect: func(sel triggermenu.Selection, _ *primitive.Details) { *sent = append(*sent, sel) },
		View: core.View{Label: "Message", Children: []core.Node{
			triggermenu.Input{View: core.Input{TestID: "message", Placeholder: "Type @ or /"}},
			triggermenu.Hint{View: core.View{Style: core.Style{Opacity: core.Alpha(0.5)}}},
			triggermenu.Content{View: core.Overlay{TestID: "suggestions", Children: []core.Node{
				triggermenu.Status{},
				triggermenu.Empty{View: core.View{Children: text("No match")}},
				triggermenu.List{
					Row: func(cx *core.Scope, s func() triggermenu.Suggestion) core.Node {
						return triggermenu.Item{Value: s().Value, View: core.View{TestID: "s-" + s().Value, Children: []core.Node{
							triggermenu.ItemText{},
						}}}
					},
					Separator: func(cx *core.Scope) core.Node {
						return triggermenu.Separator{View: core.View{Style: core.Style{Height: core.Pt(1)}}}
					},
				},
			}}},
		}},
	}
}

func TestComposer(t *testing.T) {
	var sent []triggermenu.Selection
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return Composer(cx, &sent) }, contract.Desktop)
	app.Type("id:message", "hi @al")
	app.Key("enter")
	if got := app.Find("id:message").Text; got != "hi @Alan Turing " || len(sent) != 1 {
		t.Fatalf("mention: %q %v", got, sent)
	}
	app.Clear("id:message")
	app.Type("id:message", "/st")
	app.Key("enter")
	app.Type("id:message", "aw")
	app.Key("enter")
	if len(sent) != 2 || sent[1].Args["status"] != "away" {
		t.Fatalf("command: %+v", sent)
	}
}
