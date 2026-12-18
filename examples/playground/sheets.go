package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/alertdialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/drawer"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// sheetsSection shows a bottom sheet with snap points, a handle, an edge
// to pull it in from and a page that shrinks back as it opens, and
// confirmations: queued ones, a slow one and one with a third choice.
func sheetsSection(t theme) core.Node {
	return agent.Section{
		Label: "Sheets and confirmations",
		Style: t.card(),
		Children: []core.Node{
			title("Sheets and confirmations"),
			core.Func(sheets),
		},
	}
}

var commentSnaps = []drawer.SnapPoint{drawer.Fraction(0.35), drawer.Fraction(0.9)}

func sheets(cx *core.Scope) core.Node {
	t := newTheme(cx)
	snap := core.NewSignal(cx, drawer.Fraction(0.35))
	answers := core.NewSignal(cx, "")
	confirmer := alertdialog.NewConfirmer(cx)
	answer := func(what string) func(bool) {
		return func(ok bool) {
			word := "kept"
			if ok {
				word = "done"
			}
			answers.Update(func(s string) string { return strings.TrimPrefix(s+" · "+what+" "+word, " · ") })
		}
	}

	var comments []core.Node
	for i := range 30 {
		comments = append(comments, core.View{TestID: fmt.Sprintf("comment-%d", i), Style: t.row(), Children: text(fmt.Sprintf("Comment %d — looks good to me", i+1))})
	}
	sheet := drawer.Root{
		Label:      "Comments",
		SnapPoints: commentSnaps,
		SnapPoint:  snap.Get,
		OnSnapPointChange: func(p drawer.SnapPoint, _ *primitive.Details) {
			snap.Set(p)
		},
		// At a third of the window the page stays usable beside the sheet.
		ModalAbove: drawer.Fraction(0.9),
		Children: []core.Node{
			drawer.Trigger{View: core.View{TestID: "comments", Style: t.control(), Children: text("Comments (sheet)")}},
			drawer.SwipeArea{View: core.View{TestID: "comments-edge"}},
			drawer.Backdrop{View: core.View{Style: t.backdrop()}},
			drawer.Content{Side: drawer.SideBottom, View: core.View{
				TestID: "comments-sheet",
				Class:  "transition-transform duration-300 data-dragging:duration-0 data-starting-style:translate-y-full data-ending-style:translate-y-full",
				Style:  t.panel().Merge(core.Style{Height: core.Pct(90), Padding: core.Edges{Top: 8, Right: 16, Bottom: 16, Left: 16}, Gap: 8}),
				Children: []core.Node{
					drawer.Handle{View: core.View{TestID: "comments-handle", Style: core.Style{AlignSelf: core.AlignCenter, Width: core.Pt(48), Height: core.Pt(20), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter, FocusVisible: t.focusRing()},
						Children: []core.Node{core.View{Style: core.Style{Width: core.Pt(40), Height: core.Pt(4), CornerRadius: 999, Background: t.LineFaint()}}}}},
					drawer.Title{View: core.View{Style: ui.TypeTitle, Children: text("Comments")}},
					drawer.Description{View: core.View{Style: t.caption(), Children: text("Drag the handle, press it or use the arrow keys. The list scrolls before the sheet moves.")}},
					core.Scroll{TestID: "comments-list", Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}, Children: comments},
				},
			}},
		},
	}
	return drawer.Provider{Children: []core.Node{
		core.Func(func(cx *core.Scope) core.Node {
			o := drawer.OutletOf(cx)
			return drawer.Indent{View: core.View{
				TestID: "sheets-page",
				StyleFunc: func() core.Style {
					p := float32(o.Progress())
					return core.Style{Gap: 12, Opacity: core.Alpha(1 - 0.3*p), Transform: core.Transform{Scale: 1 - 0.04*p}}
				},
				Class: "transition-all duration-300 data-dragging:duration-0",
				Children: []core.Node{
					hstack(8,
						sheet,
						core.View{TestID: "delete-files", Role: core.RoleButton, Label: "Delete 3 files", Style: t.control(),
							OnPress: func(core.PressEvent) {
								for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
									confirmer.Confirm(alertdialog.Request{Title: "Delete " + name + "?", Description: "It moves to the trash.", ConfirmLabel: "Delete", CancelLabel: "Keep"}, answer(name))
								}
							}, Children: text("Delete 3 files (queued)")},
						core.View{TestID: "publish-release", Role: core.RoleButton, Label: "Publish", Style: t.control(),
							OnPress: func(core.PressEvent) {
								confirmer.Confirm(alertdialog.Request{Title: "Publish the release?", ConfirmLabel: "Publish",
									OnConfirm: func(_ *primitive.Details, done func(error)) {
										cx.AfterFunc(time.Second, func() { done(nil) })
									}}, answer("release"))
							}, Children: text("Publish (slow confirm)")},
						unsavedDialog(t, answers),
					),
					core.Text{TestID: "sheets-state", Style: t.caption(), ContentFunc: func() string {
						return "Sheet at " + snap.Get().String() + " · " + answers.Get()
					}},
				},
			}}
		}),
		alertdialog.Confirmations{Confirmer: confirmer, Dialog: func(cx *core.Scope, req alertdialog.Request) core.Node {
			return core.Group{
				alertdialog.Backdrop{View: core.View{Style: t.backdrop()}},
				alertdialog.Content{View: core.View{TestID: "confirm-dialog", Style: t.panel().Merge(core.Style{Width: core.Pt(320)}), Children: []core.Node{
					alertdialog.Title{View: core.View{Style: ui.TypeTitle, Children: text(req.Title)}},
					alertdialog.Description{View: core.View{Style: t.caption(), Children: text(req.Description)}},
					hstack(8,
						alertdialog.Cancel{View: core.View{TestID: "confirm-cancel", Style: t.control(), Children: text(req.CancelLabel)}},
						alertdialog.Action{View: core.View{TestID: "confirm-ok", Class: "data-pending:opacity-60", Style: t.control(), Children: text(req.ConfirmLabel)}, OnAction: req.OnConfirm},
					),
				}}},
			}
		}},
	}}
}

// unsavedDialog asks what to do with unsaved changes, with a third choice
// beside Cancel, which takes the focus as the first close part.
func unsavedDialog(t theme, answers *core.Signal[string]) core.Node {
	note := func(what string) func(core.PressEvent) {
		return func(core.PressEvent) {
			answers.Update(func(s string) string { return strings.TrimPrefix(s+" · notes "+what, " · ") })
		}
	}
	return alertdialog.Root{Label: "Unsaved changes", Children: []core.Node{
		alertdialog.Trigger{View: core.View{TestID: "close-document", Style: t.control(), Children: text("Close document…")}},
		alertdialog.Backdrop{View: core.View{Style: t.backdrop()}},
		alertdialog.Content{View: core.View{TestID: "unsaved-dialog", Style: t.panel().Merge(core.Style{Width: core.Pt(340)}), Children: []core.Node{
			alertdialog.Title{View: core.View{Style: ui.TypeTitle, Children: text("Save changes to Notes?")}},
			hstack(8,
				alertdialog.Close{View: core.View{TestID: "unsaved-discard", Style: t.control(), OnPress: note("discarded"), Children: text("Don't save")}},
				alertdialog.Cancel{View: core.View{TestID: "unsaved-cancel", Style: t.control(), Children: text("Cancel")}},
				alertdialog.Action{View: core.View{TestID: "unsaved-save", Style: t.control(), OnPress: note("saved"), Children: text("Save")}},
			),
		}}},
	}}
}
