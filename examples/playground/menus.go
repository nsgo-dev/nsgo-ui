package main

import (
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// menusSection shows menus: a menu bar button with a submenu, checkbox and
// radio items and a slow delete, a menu declared as data with shortcuts,
// files with context menus, and a sheet whose submenu replaces its level.
func menusSection(t theme) core.Node {
	return agent.Section{
		Label: "Menus",
		Style: t.card(),
		Children: []core.Node{
			title("Menus"),
			core.Func(menus),
		},
	}
}

func menus(cx *core.Scope) core.Node {
	t := newTheme(cx)
	last := core.NewSignal(cx, "")
	wrap := core.NewSignal(cx, true)
	size := core.NewSignal(cx, "medium")
	ruler := core.NewSignal(cx, false)
	files := []string{"Report.pdf", "Budget.xlsx", "Notes.txt"}
	ctl := menu.NewController()
	chose := func(v string, d *primitive.Details) { last.Set(v + " · " + d.Reason.String()) }

	panel := func(id string, children ...core.Node) core.View {
		return core.View{TestID: id, Class: "transition-opacity duration-100 data-starting-style:opacity-0 data-ending-style:opacity-0",
			Style: t.panel().Merge(core.Style{Width: core.Pt(220), Padding: core.All(4), Gap: 0}), Children: children}
	}
	sheetPanel := func(id string, children ...core.Node) core.View {
		return core.View{TestID: id, Style: t.panel().Merge(core.Style{Padding: core.All(space3), Gap: 0, CornerRadius: radiusPopup}), Children: children}
	}
	line := func() core.View {
		return core.View{Style: core.Style{Height: core.Pt(1), Background: t.LineFaint(), Margin: core.Symmetric(space1, 0)}}
	}
	row := func(id, label string, more ...core.Node) core.View {
		return core.View{TestID: id, Label: label, Class: "data-destructive:text-red-600 data-pending:opacity-60",
			Style:    t.row().Merge(core.Style{Gap: 8, Expanded: &core.Style{Background: t.Tint()}}),
			Children: append([]core.Node{core.Text{Content: label, Style: core.Style{FlexGrow: 1}}}, more...)}
	}
	keys := func() core.Node {
		return menu.Shortcut{View: core.View{Style: t.caption()}}
	}
	check := func() core.Node {
		return menu.ItemIndicator{View: core.View{Children: []core.Node{core.Text{Content: "✓", Style: ui.TypeBody}}}}
	}
	more := core.Text{Content: "›", Style: t.caption()}

	// Edit: a submenu, toggles, a choice and a delete that takes a second.
	edit := menu.Root{Label: "Edit", OnSelect: chose, Children: []core.Node{
		menu.Trigger{View: core.View{TestID: "edit-menu", Style: t.control(), Children: text("Edit ▾")}},
		menu.Content{Align: core.AlignStart, SideOffset: 4, View: panel("edit-list",
			menu.Item{Value: "undo", Shortcut: "mod+z", View: row("edit-undo", "Undo", keys())},
			menu.Sub{Children: []core.Node{
				menu.SubTrigger{View: row("edit-share", "Share", more)},
				menu.SubContent{View: panel("edit-share-list",
					menu.Item{Value: "email", View: row("edit-email", "Email")},
					menu.Item{Value: "link", View: row("edit-link", "Copy link")},
					menu.Sub{Children: []core.Node{
						menu.SubTrigger{View: row("edit-apps", "Apps", more)},
						menu.SubContent{View: panel("edit-apps-list",
							menu.Item{Value: "messages", View: row("edit-messages", "Messages")},
							menu.Item{Value: "notes", View: row("edit-notes", "Notes")},
						)},
					}},
				)},
			}},
			menu.Separator{View: line()},
			menu.CheckboxItem{Value: "wrap", Checked: wrap.Get, OnCheckedChange: func(v bool, _ *primitive.Details) { wrap.Set(v) },
				View: row("edit-wrap", "Word wrap", check())},
			menu.RadioGroup{Value: size.Get, OnValueChange: func(v string, _ *primitive.Details) { size.Set(v) }, View: core.View{Children: []core.Node{
				menu.GroupLabel{View: core.View{Style: t.caption().Merge(core.Style{Padding: core.Symmetric(4, 10)}), Children: text("Text size")}},
				menu.RadioItem{Value: "small", View: row("edit-small", "Small", check())},
				menu.RadioItem{Value: "medium", View: row("edit-medium", "Medium", check())},
				menu.RadioItem{Value: "large", View: row("edit-large", "Large", check())},
			}}},
			menu.Separator{View: line()},
			menu.Item{Value: "delete", Destructive: true, Shortcut: "mod+backspace",
				OnAction: func(_ *primitive.Details, done func(error)) {
					cx.Run(func() { cx.AfterFunc(time.Second, func() { done(nil) }) })
				},
				View: row("edit-delete", "Delete…", keys())},
		)},
	}}

	// View: declared as data, its shortcuts working while it is closed.
	view := menu.Root{Label: "View", OnSelect: chose, Items: []menu.Entry{
		{Value: "zoom-in", Label: "Zoom in", Shortcut: "mod+shift+=", OnSelect: chose},
		{Value: "zoom-out", Label: "Zoom out", Shortcut: "mod+shift+-", OnSelect: chose},
		{Value: "ruler", Label: "Ruler", Shortcut: "mod+shift+r", Checked: ruler.Get, OnCheckedChange: func(v bool, _ *primitive.Details) { ruler.Set(v) }},
		{Separator: true},
		{Value: "layout", Label: "Layout", Children: []menu.Entry{
			{Value: "list", Label: "As list", OnSelect: chose},
			{Value: "grid", Label: "As grid", OnSelect: chose},
		}},
	}, Children: []core.Node{
		menu.Trigger{View: core.View{TestID: "view-menu", Style: t.control(), Children: text("View ▾")}},
		menu.Content{Align: core.AlignStart, SideOffset: 4, View: panel("view-list",
			menu.Entries{
				Item: func(e menu.Entry) core.View {
					var extra []core.Node
					switch {
					case e.Checked != nil:
						extra = append(extra, check())
					case len(e.Children) > 0:
						extra = append(extra, more)
					}
					if e.Shortcut != "" {
						extra = append(extra, keys())
					}
					return row("view-"+e.Value, e.Label, extra...)
				},
				Separator: func(menu.Entry) core.View { return line() },
				Sub:       func(e menu.Entry) core.View { return panel("view-" + e.Value + "-list") },
			},
		)},
	}}

	// Files: each row opens the same context menu with its name.
	var rows []core.Node
	for _, name := range files {
		rows = append(rows, menu.ContextTrigger{Payload: name, View: core.View{
			TestID: "ctx-file-" + name, Label: name, Role: core.RoleButton, OnPress: func(core.PressEvent) { last.Set("open " + name) },
			Style:    t.row().Merge(core.Style{Background: t.Surface1(), BorderWidth: 1, BorderColor: t.LineFaint()}),
			Children: text(name),
		}})
	}
	fileAction := func(verb, suffix string) {
		if name, _ := ctl.Payload().(string); name != "" {
			last.Set(verb + " " + name + suffix)
			return
		}
		last.Set(verb + suffix)
	}
	fileMenu := menu.Root{Label: "File", Controller: ctl, Children: append(rows,
		menu.Content{View: panel("file-list",
			menu.Item{Value: "rename", OnSelect: func(_ string, _ *primitive.Details) { fileAction("rename", "") }, View: row("file-rename", "Rename")},
			menu.Item{Value: "duplicate", OnSelect: func(_ string, _ *primitive.Details) { fileAction("duplicate", "") }, View: row("file-duplicate", "Duplicate")},
			menu.Item{Value: "trash", Destructive: true, OnSelect: func(_ string, d *primitive.Details) {
				fileAction("trash", " · "+d.Reason.String())
			}, View: row("file-trash", "Move to trash")},
		)},
	)}

	// Sheet: a submenu takes its parent's place.
	sheet := menu.Root{Label: "Send", OnSelect: chose, Children: []core.Node{
		menu.Trigger{View: core.View{TestID: "send-menu", Style: t.control(), Children: text("Send (sheet)")}},
		menu.Content{Presentation: behavior.PresentSheet, View: sheetPanel("send-list",
			menu.Item{Value: "airdrop", View: row("send-airdrop", "Nearby")},
			menu.Sub{Children: []core.Node{
				menu.SubTrigger{View: row("send-people", "People", more)},
				menu.SubContent{View: sheetPanel("send-people-list",
					menu.Item{Value: "ana", View: row("send-ana", "Ana")},
					menu.Item{Value: "ben", View: row("send-ben", "Ben")},
				)},
			}},
		)},
	}}

	return core.View{Style: core.Style{Gap: 10}, Children: []core.Node{
		hstack(8, edit, view, sheet),
		core.View{Style: core.Style{Gap: 4, MaxWidth: core.Pt(320)}, Children: []core.Node{fileMenu}},
		core.Text{TestID: "menus-state", Style: t.caption(), ContentFunc: func() string {
			out := "wrap " + map[bool]string{true: "on", false: "off"}[wrap.Get()] + " · " + size.Get()
			if ruler.Get() {
				out += " · ruler"
			}
			if l := last.Get(); l != "" {
				out += " · " + l
			}
			return out
		}},
	}}
}
