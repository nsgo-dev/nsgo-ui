package main

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/menu"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// popups is the data of the Popups section, which shows the options every
// overlay shares: modality, dismissal, placement with an arrow, sheets,
// nesting and motion.
type popups struct {
	draft    *core.Signal[string]
	saved    *core.Signal[string]
	refused  *core.Signal[string]
	shared   *core.Signal[string]
	access   *core.Signal[string]
	complete *core.Signal[string]
}

func newPopups(cx *core.Scope) *popups {
	return &popups{
		draft:    core.NewSignal(cx, ""),
		saved:    core.NewSignal(cx, ""),
		refused:  core.NewSignal(cx, ""),
		shared:   core.NewSignal(cx, ""),
		access:   core.NewSignal(cx, ""),
		complete: core.NewSignal(cx, "closed"),
	}
}

// dirty reports an unsaved note, which keeps the note dialog open.
func (p *popups) dirty() bool { return p.draft.Get() != p.saved.Get() }

func popupSection(t theme, s *state) core.Node {
	p := s.popups
	fade := "transition-opacity duration-150 data-starting-style:opacity-0 data-ending-style:opacity-0"
	arrow := core.View{TestID: "share-arrow", Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), Background: t.Surface2()}, Class: "data-clamped:opacity-0"}
	return agent.Section{
		Label: "Popups",
		Style: t.card(),
		Children: []core.Node{
			title("Popups"),
			hstack(10,
				popover.Root{
					Label: "Share link",
					Modal: behavior.ModalityTrapFocus,
					Children: []core.Node{
						popover.Trigger{Shortcut: "mod+shift+l", View: core.View{TestID: "share-link", Style: t.control(), Children: []core.Node{
							// The hint reads as the platform writes it: ⇧⌘L or Ctrl+Shift+L.
							core.Dynamic(func(cx *core.Scope) core.Node {
								return core.Text{ContentFunc: func() string { return "Share link (" + behavior.FormatShortcut(cx, "mod+shift+l") + ")" }}
							}),
						}}},
						popover.Content{Side: behavior.SideEnd, Align: core.AlignStart, SideOffset: 10, CollisionPadding: 8, ArrowPadding: 8,
							View: core.View{TestID: "share-panel", Class: fade, Style: t.panel().Merge(core.Style{Width: core.Pt(220)}), Children: []core.Node{
								popover.Arrow{View: arrow},
								nsgoui.Input{TestID: "share-email", Label: "Invite by email"},
								// A menu nested in the popover: Escape closes it alone.
								menu.Root{
									Label:    "Link access",
									OnSelect: func(v string, _ *primitive.Details) { p.access.Set(v) },
									Children: []core.Node{
										menu.Trigger{View: core.View{TestID: "share-access", Style: t.control(), Children: text("Link access ▾")}},
										menu.Content{SideOffset: 4, View: core.View{TestID: "share-access-menu", Class: fade, Style: t.list().Merge(core.Style{Width: core.Pt(180)}), Children: []core.Node{
											menu.Item{Value: "anyone", View: core.View{TestID: "access-anyone", Label: "Anyone with the link", Style: t.row(), Children: text("Anyone with the link")}},
											menu.Item{Value: "members", View: core.View{TestID: "access-members", Label: "Members only", Style: t.row(), Children: text("Members only")}},
										}}},
									},
								},
								popover.Close{View: core.View{TestID: "share-done", Style: t.control(), Children: text("Done")}},
							}}},
					},
				},
				menu.Root{
					Label:    "Quick actions",
					OnSelect: func(v string, _ *primitive.Details) { p.shared.Set(v) },
					Children: []core.Node{
						menu.Trigger{View: core.View{TestID: "quick", Style: t.control(), Children: text("Quick actions (sheet)")}},
						menu.Content{Presentation: behavior.PresentSheet, View: core.View{TestID: "quick-sheet", Class: fade,
							Style: t.list().Merge(core.Style{Padding: core.All(space3), Background: t.Surface2(), CornerRadius: radiusPopup}), Children: []core.Node{
								menu.Item{Value: "pin", View: core.View{TestID: "quick-pin", Label: "Pin to sidebar", Style: t.row(), Children: text("Pin to sidebar")}},
								menu.Item{Value: "copy-id", View: core.View{TestID: "quick-copy-id", Label: "Copy project ID", Style: t.row(), Children: text("Copy project ID")}},
							}}},
					},
				},
				dialog.Root{
					Label:                "Note",
					Dismissible:          func() bool { return !p.dirty() },
					OnDismissAttempt:     func(r behavior.Reason) { p.refused.Set(r.String()) },
					OnOpenChangeComplete: func(open bool) { p.complete.Set(map[bool]string{true: "opened", false: "closed"}[open]) },
					Children: []core.Node{
						dialog.Trigger{View: core.View{TestID: "note", Style: t.control(), Children: text("Note… (non-dismissible)")}},
						dialog.Backdrop{View: core.View{Style: t.backdrop(), Class: fade}},
						dialog.Content{View: core.View{TestID: "note-dialog", Class: fade + " data-nested-open:opacity-60",
							Style: t.panel().Merge(core.Style{Width: core.Pt(320)}), Children: []core.Node{
								dialog.Title{View: core.View{Style: ui.TypeTitle, Children: text("Project note")}},
								dialog.Description{View: core.View{Style: t.caption(), Children: text("Save or discard before closing.")}},
								nsgoui.Input{TestID: "note-text", Label: "Note", Value: p.draft.Get, OnChange: p.draft.Set},
								hstack(8,
									dialog.Close{View: core.View{TestID: "note-save", Style: t.control(), OnPress: func(core.PressEvent) { p.saved.Set(p.draft.Get()) }, Children: text("Save")}},
									dialog.Root{Label: "Discard note", Children: []core.Node{
										dialog.Trigger{View: core.View{TestID: "note-discard", Style: t.control(), Children: text("Discard…")}},
										dialog.Content{View: core.View{TestID: "discard-dialog", Class: fade, Style: t.panel().Merge(core.Style{Width: core.Pt(240)}), Children: []core.Node{
											dialog.Title{View: core.View{Style: ui.TypeTitle, Children: text("Discard the note?")}},
											hstack(8,
												dialog.Close{View: core.View{TestID: "discard-keep", Style: t.control(), Children: text("Keep")}},
												dialog.Close{View: core.View{TestID: "discard-confirm", Style: t.control(), OnPress: func(core.PressEvent) { p.draft.Set(p.saved.Get()) }, Children: text("Discard")}},
											),
										}}},
									}},
								),
							}}},
					},
				},
			),
			core.Text{
				TestID: "popup-state",
				ContentFunc: func() string {
					out := "Note " + p.complete.Get()
					if r := p.refused.Get(); r != "" {
						out += " · refused " + r
					}
					if a := p.shared.Get(); a != "" {
						out += " · sheet chose " + a
					}
					if a := p.access.Get(); a != "" {
						out += " · access " + a
					}
					return out
				},
				Style: t.caption(),
			},
		},
	}
}
