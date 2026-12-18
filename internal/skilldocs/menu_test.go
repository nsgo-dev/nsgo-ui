package skilldocs

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// FileList is a row whose context menu has a submenu, a toggle, a choice
// of sort order and a delete that finishes later.
func FileList(cx *core.Scope, hidden *core.Signal[bool], sort *core.Signal[string], remove primitive.AsyncAction) core.Node {
	row := func(id, label string, more ...core.Node) core.View {
		return core.View{TestID: id, Label: label, Class: "flex-row gap-2 data-destructive:text-red-600",
			Children: append([]core.Node{core.Text{Content: label}}, more...)}
	}
	check := menu.ItemIndicator{View: core.View{Children: text("✓")}}
	return menu.Root{Label: "File actions", Children: []core.Node{
		// A secondary click, a long press or Shift+F10 opens the menu.
		menu.ContextTrigger{View: core.View{TestID: "file", Children: text("Report.pdf")}},
		menu.Content{View: core.View{TestID: "file-menu", Children: []core.Node{
			menu.Sub{Children: []core.Node{
				menu.SubTrigger{View: row("open-with", "Open with")},
				menu.SubContent{View: core.View{TestID: "apps", Children: []core.Node{
					menu.Item{Value: "preview", View: row("preview", "Preview")},
					menu.Item{Value: "browser", View: row("browser", "Browser")},
				}}},
			}},
			menu.Separator{},
			menu.CheckboxItem{Value: "hidden", Checked: hidden.Get, OnCheckedChange: func(v bool, _ *primitive.Details) { hidden.Set(v) },
				View: row("show-hidden", "Show hidden files", check)},
			menu.RadioGroup{Value: sort.Get, OnValueChange: func(v string, _ *primitive.Details) { sort.Set(v) }, View: core.View{Children: []core.Node{
				menu.GroupLabel{View: core.View{Children: text("Sort by")}},
				menu.RadioItem{Value: "name", View: row("by-name", "Name", check)},
				menu.RadioItem{Value: "date", View: row("by-date", "Date", check)},
			}}},
			menu.Separator{},
			// Pending until remove calls done; the menu then closes.
			menu.Item{Value: "delete", Destructive: true, OnAction: remove, Shortcut: "mod+backspace",
				View: row("delete", "Delete", menu.Shortcut{})},
		}}},
	}}
}

func TestFileListMenu(t *testing.T) {
	var (
		hidden *core.Signal[bool]
		sort   *core.Signal[string]
		done   func(error)
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		hidden, sort = core.NewSignal(cx, false), core.NewSignal(cx, "name")
		return core.View{Style: core.Style{Width: core.Pt(390), Height: core.Pt(400)}, Children: []core.Node{
			FileList(cx, hidden, sort, func(_ *primitive.Details, d func(error)) { done = d }),
		}}
	}, contract.Desktop)
	app.RightClick("id:file")
	app.Hover("id:open-with")
	app.Advance(menu.DefaultSubOpenDelay)
	if !app.Exists("id:apps") {
		t.Fatal("resting on Open with did not open the submenu")
	}
	app.Press("id:show-hidden")
	app.Press("id:by-date")
	if !hidden.GetUntracked() || sort.GetUntracked() != "date" || !app.Exists("id:file-menu") {
		t.Fatal("the toggle and the choice did not change or closed the menu")
	}
	app.Press("id:delete")
	if !app.Exists("id:file-menu") || !app.Find("id:delete").Props.Busy {
		t.Fatal("a pending delete closed the menu")
	}
	app.Post(func() { done(nil) })
	app.Settle()
	if app.Exists("id:file-menu") {
		t.Fatal("the menu stayed open after the delete")
	}
}
