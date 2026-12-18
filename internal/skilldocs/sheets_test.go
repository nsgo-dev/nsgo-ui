package skilldocs

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/alertdialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Comments is a bottom sheet resting at a third of the window or almost
// whole: the page stays usable beside the small one, a pull from the
// bottom edge brings it in, and the page fades as it opens.
func Comments(cx *core.Scope, snap *core.Signal[drawer.SnapPoint], rows []core.Node) core.Node {
	return drawer.Provider{Children: []core.Node{
		core.Func(func(cx *core.Scope) core.Node {
			outlet := drawer.OutletOf(cx)
			return drawer.Indent{View: core.View{TestID: "page", Class: "data-active:rounded-xl", StyleFunc: func() core.Style {
				return core.Style{Opacity: core.Alpha(1 - 0.3*float32(outlet.Progress()))}
			}, Children: []core.Node{
				core.View{Role: core.RoleButton, OnPress: func(core.PressEvent) {}, Children: text("Page")},
			}}}
		}),
		drawer.Root{Label: "Comments",
			SnapPoints: []drawer.SnapPoint{drawer.Fraction(0.35), drawer.Fraction(0.9)},
			SnapPoint:  snap.Get, OnSnapPointChange: func(p drawer.SnapPoint, _ *primitive.Details) { snap.Set(p) },
			// Below 90% the page stays usable.
			ModalAbove: drawer.Fraction(0.9),
			Children: []core.Node{
				drawer.Trigger{View: core.View{TestID: "comments", Children: text("Comments")}},
				drawer.SwipeArea{View: core.View{TestID: "edge"}},
				drawer.Backdrop{},
				drawer.Content{Side: drawer.SideBottom, View: core.View{TestID: "sheet",
					// No transition while a finger drags it.
					Class: "h-[90%] transition-transform duration-300 data-dragging:duration-0 data-starting-style:translate-y-full data-ending-style:translate-y-full",
					Children: []core.Node{
						drawer.Handle{View: core.View{TestID: "handle", Class: "h-6 self-center w-12"}},
						drawer.Title{View: core.View{Children: text("Comments")}},
						// Scrolls first; at its top a drag moves the sheet.
						core.Scroll{TestID: "list", Style: core.Style{FlexGrow: 1}, Children: rows},
					}}},
			}},
	}}
}

func TestCommentSheet(t *testing.T) {
	var snap *core.Signal[drawer.SnapPoint]
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		snap = core.NewSignal(cx, drawer.Fraction(0.35))
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}, Children: []core.Node{
			Comments(cx, snap, []core.Node{core.View{Style: core.Style{Height: core.Pt(2000)}}}),
		}}
	}, contract.Desktop)
	app.Press("id:comments")
	app.Press("text:Page")
	if !app.Exists("id:sheet") {
		t.Fatal("a press on the page beside the small sheet closed it")
	}
	app.Press("id:handle")
	if snap.GetUntracked() != drawer.Fraction(0.9) {
		t.Fatalf("handle press: at %v", snap.GetUntracked())
	}
	if got := app.Find("id:page").Style.Opacity; got > 0.71 {
		t.Fatalf("page opacity %v with the sheet at 90%%", got)
	}
	app.Drag("id:handle", core.Point{Y: 700})
	if app.Exists("id:sheet") {
		t.Fatal("a drag far down did not close the sheet")
	}
	app.Pan("id:edge", core.Point{Y: -20}, core.Point{Y: -320})
	if !app.Exists("id:sheet") || snap.GetUntracked() != drawer.Fraction(0.35) {
		t.Fatalf("a pull from the edge: open %v at %v", app.Exists("id:sheet"), snap.GetUntracked())
	}
}

// Cleanup asks before deleting each file, one dialog at a time; a confirm
// that removes the file keeps its dialog pending until remove is done.
func Cleanup(cx *core.Scope, files []string, remove func(name string) primitive.AsyncAction, kept *[]string) core.Node {
	c := alertdialog.NewConfirmer(cx)
	return core.View{Children: []core.Node{
		core.View{TestID: "clean", Role: core.RoleButton, Label: "Clean up", OnPress: func(core.PressEvent) {
			for _, name := range files {
				c.Confirm(alertdialog.Request{
					Title: "Delete " + name + "?", ConfirmLabel: "Delete", CancelLabel: "Keep",
					OnConfirm: remove(name),
				}, func(ok bool) {
					if !ok {
						*kept = append(*kept, name)
					}
				})
			}
		}, Children: text("Clean up")},
		// The parts of the request showing; DefaultConfirmation when nil.
		alertdialog.Confirmations{Confirmer: c, Dialog: func(cx *core.Scope, req alertdialog.Request) core.Node {
			return core.Group{
				alertdialog.Backdrop{},
				alertdialog.Content{View: core.View{TestID: "confirm", Children: []core.Node{
					alertdialog.Title{View: core.View{Children: text(req.Title)}},
					alertdialog.Cancel{View: core.View{TestID: "keep", Children: text(req.CancelLabel)}},
					alertdialog.Action{View: core.View{TestID: "delete", Children: text(req.ConfirmLabel)}, OnAction: req.OnConfirm},
				}}},
			}
		}},
	}}
}

func TestCleanupConfirmations(t *testing.T) {
	var (
		kept    []string
		removed []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Cleanup(cx, []string{"a.txt", "b.txt"}, func(name string) primitive.AsyncAction {
			return func(_ *primitive.Details, done func(error)) {
				removed = append(removed, name)
				done(nil)
			}
		}, &kept)
	}, contract.Desktop)
	app.Press("id:clean")
	if !app.Find("id:keep").Focused || !strings.Contains(strings.Join(app.Texts(), " "), "Delete a.txt?") {
		t.Fatalf("first confirmation: %v", app.Texts())
	}
	app.Press("id:delete")
	app.Press("id:keep")
	if app.Exists("id:confirm") || strings.Join(removed, ",") != "a.txt" || strings.Join(kept, ",") != "b.txt" {
		t.Fatalf("removed %v kept %v", removed, kept)
	}
}
