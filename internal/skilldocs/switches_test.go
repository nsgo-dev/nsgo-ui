package skilldocs

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/tabs"
	"github.com/nsgo-dev/nsgo-ui/pkg/toggle"
	"github.com/nsgo-dev/nsgo-ui/pkg/toolbar"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// EditorChrome is a tab strip with a sliding underline, a formatting
// toolbar and a view switch with a sliding thumb, all in one form.
func EditorChrome(cx *core.Scope, onSubmit func(form.Values, *primitive.Details)) core.Node {
	tab := func(value, label string) core.Node {
		return tabs.Tab{Value: value, View: core.View{TestID: "tab-" + value, Label: label, Class: "px-3 py-2",
			Children: []core.Node{core.Text{Content: label}, tabs.TabIcon{Mirror: true, View: core.View{Children: text("›")}}}}}
	}
	format := func(value, label string) core.Node {
		return toggle.Item{Value: value, View: core.View{TestID: value, Label: label, Children: []core.Node{
			// One glyph per state, picked by data-pressed and data-unpressed.
			toggle.Icon{View: core.View{Class: "opacity-40 data-pressed:opacity-100", Children: text(label[:1])}},
		}}}
	}
	return form.Root{OnSubmit: onSubmit, View: core.View{Label: "Editor", Children: []core.Node{
		tabs.Root{DefaultValue: "draft", View: core.View{Label: "Document", Children: []core.Node{
			tabs.List{View: core.View{Class: "flex-row", Children: []core.Node{
				tab("draft", "Draft"), tab("review", "Review"),
				// Takes the selected tab's box and slides; its child is the line.
				tabs.Indicator{View: core.View{TestID: "underline", Class: "justify-end transition-all duration-200",
					Children: []core.Node{core.View{Class: "h-[2px] bg-blue-600"}}}},
			}}},
			// Lazy, yet an agent switching tabs keeps what was typed here.
			tabs.Panel{Value: "draft", Lazy: true, View: core.View{Children: []core.Node{
				toolbar.Root{View: core.View{Label: "Formatting", Class: "flex-row gap-1", Children: []core.Node{
					toggle.Group{Name: "format", Multiple: true, View: core.View{Label: "Style", Class: "flex-row", Children: []core.Node{
						format("bold", "Bold"), format("italic", "Italic"),
					}}},
					toolbar.Separator{View: core.View{Class: "w-px bg-gray-300"}},
					toolbar.Input{View: core.Input{TestID: "find", Label: "Find"}},
					menu.Root{Label: "Insert", Children: []core.Node{
						// Down opens the menu from the toolbar.
						toolbar.Item{View: core.View{TestID: "insert", Children: text("Insert")},
							As: func(v core.View) core.Node { return menu.Trigger{View: v} }},
						menu.Content{View: core.View{Children: []core.Node{
							menu.Item{Value: "table", View: core.View{Label: "Table", Children: text("Table")}},
						}}},
					}},
					toolbar.Link{URL: "https://example.com/help", View: core.View{Label: "Help", Children: text("Help")}},
				}}},
			}}},
			tabs.Panel{Value: "review", View: core.View{Children: text("Comments")}},
		}}},
		segmented.Root{Name: "layout", DefaultValue: "page", View: core.View{Label: "Layout", Class: "flex-row", Children: []core.Node{
			segmented.Indicator{FollowHover: true, View: core.View{Class: "rounded bg-white shadow transition-all duration-200"}},
			segmented.Item{Value: "page", View: core.View{TestID: "page", Label: "Page", Children: text("Page")}},
			segmented.Item{Value: "web", View: core.View{TestID: "web", Label: "Web", Children: text("Web")}},
		}}},
	}}}
}

func TestEditorChrome(t *testing.T) {
	var (
		bridge *agent.Bridge
		got    form.Values
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return EditorChrome(cx, func(v form.Values, _ *primitive.Details) { got = v })
	}, contract.Desktop)
	app.Press("id:bold")
	app.Press("id:web")
	app.Focus("id:bold")
	app.Key("right")
	contract.CheckFocus(t, app, "id:italic")
	app.Post(func() {
		if res := bridge.Act(context.Background(), []agent.Step{{Ref: "Editor", Action: "submit"}}); !res.OK {
			t.Fatalf("submit: %+v", res)
		}
	})
	app.Settle()
	if !slices.Equal(got.All("format"), []any{"bold"}) || got.String("layout") != "web" {
		t.Fatalf("submitted %v", got)
	}
	app.Press("id:tab-review")
	if !app.Find("id:tab-review").Props.Selected || len(app.QueryMounted("id:underline")) != 1 {
		t.Fatal("the review tab is selected under its underline")
	}
}
