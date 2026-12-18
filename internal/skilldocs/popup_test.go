package skilldocs

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Editor holds a filter popover with an arrow, a share menu that becomes a
// sheet on phones, and a dialog that refuses to be dismissed while there
// are unsaved changes and opens a confirm dialog nested in it.
func Editor(cx *core.Scope, dirty func() bool, attempts *[]string) core.Node {
	return core.View{Style: core.Style{Gap: 8, Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
		popover.Root{Label: "Filters", Modal: behavior.ModalityTrapFocus, Children: []core.Node{
			popover.Trigger{Shortcut: "mod+f", View: core.View{TestID: "filters", Children: text("Filters")}},
			popover.Content{Side: behavior.SideEnd, Align: core.AlignStart, SideOffset: 8, CollisionPadding: 8, ArrowPadding: 6,
				View: core.View{TestID: "filters-panel", Class: "transition-opacity duration-150 data-starting-style:opacity-0 data-ending-style:opacity-0",
					Children: []core.Node{
						popover.Arrow{View: core.View{Class: "size-2 bg-white data-clamped:hidden"}},
						popover.Close{View: core.View{Children: text("Done")}},
					}}},
		}},
		menu.Root{Label: "Share", Children: []core.Node{
			menu.Trigger{View: core.View{TestID: "share", Children: text("Share")}},
			menu.Content{Presentation: behavior.PresentAuto, View: core.View{TestID: "share-menu", Children: []core.Node{
				menu.Item{Value: "link", View: core.View{Label: "Copy link", Children: text("Copy link")}},
			}}},
		}},
		dialog.Root{Label: "Edit", Dismissible: func() bool { return !dirty() },
			OnDismissAttempt: func(r behavior.Reason) { *attempts = append(*attempts, r.String()) },
			Children: []core.Node{
				dialog.Trigger{View: core.View{TestID: "edit", Children: text("Edit")}},
				dialog.Backdrop{},
				// data-nested-open: dims the dialog while the confirm is open.
				dialog.Content{View: core.View{TestID: "edit-panel", Class: "data-nested-open:opacity-50", Children: []core.Node{
					dialog.Root{Label: "Discard changes", Children: []core.Node{
						dialog.Trigger{View: core.View{TestID: "discard", Children: text("Discard…")}},
						dialog.Content{View: core.View{TestID: "discard-panel", Children: []core.Node{
							dialog.Close{View: core.View{TestID: "keep", Children: text("Keep editing")}},
						}}},
					}},
					dialog.Close{View: core.View{TestID: "save", Children: text("Save")}},
				}}},
			}},
	}}
}

func TestEditorPopupKernel(t *testing.T) {
	var attempts []string
	var dirty *core.Signal[bool]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		dirty = core.NewSignal(cx, true)
		return Editor(cx, dirty.Get, &attempts)
	}, contract.Desktop)

	contract.CheckPattern(t, app, contract.PatternPopover, contract.PatternOptions{Trigger: "id:filters", Content: "id:filters-panel"})
	app.Key("mod+f")
	if !app.Exists("id:filters-panel") {
		t.Fatal("the shortcut did not open the popover")
	}
	app.Key("escape")

	app.Press("id:edit")
	app.Key("escape")
	if !app.Exists("id:edit-panel") || !slices.Equal(attempts, []string{"escapeKey"}) {
		t.Fatalf("a dirty dialog was dismissed: %v", attempts)
	}
	app.Press("id:discard")
	if o := app.Find("id:edit-panel").Style.Opacity; o != 0.5 {
		t.Fatalf("nested-open opacity = %v", o)
	}
	app.Key("escape")
	if app.Exists("id:discard-panel") || !app.Exists("id:edit-panel") {
		t.Fatal("Escape should close the nested dialog only")
	}
	app.Press("id:save")
	if app.Exists("id:edit-panel") {
		t.Fatal("Save did not close the dialog")
	}
	app.Post(func() { dirty.Set(false) })
	app.Press("id:edit")
	app.Key("escape")
	if app.Exists("id:edit-panel") {
		t.Fatal("a clean dialog was not dismissed")
	}
}
