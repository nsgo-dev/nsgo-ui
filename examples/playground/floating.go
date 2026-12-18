package main

import (
	"errors"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/hovercard"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/popover"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/tooltip"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// floatingSection shows tooltips that name icon buttons and show their
// shortcuts, one tooltip shared by a row of buttons, a tooltip a tap opens,
// a popover that opens on hover and closes through slow or plain Close
// parts, and one hover card shared by a list of people.
func floatingSection(t theme) core.Node {
	return agent.Section{
		Label: "Tooltips and cards",
		Style: t.card(),
		Children: []core.Node{
			title("Tooltips and cards"),
			core.Func(floating),
		},
	}
}

// person is one contributor the shared hover card shows.
type person struct{ handle, name, role string }

var contributors = []person{
	{"ada", "Ada Lovelace", "Maintainer"},
	{"alan", "Alan Turing", "Reviewer"},
	{"grace", "Grace Hopper", "Release manager"},
}

func floating(cx *core.Scope) core.Node {
	t := newTheme(cx)
	state := core.NewSignal(cx, "")
	say := func(s string) {
		state.Update(func(old string) string { return strings.TrimPrefix(old+" · "+s, " · ") })
	}
	tip := func(id string) core.View {
		return core.View{TestID: id, Style: t.panel().Merge(core.Style{Padding: core.Symmetric(4, 8), Direction: core.Row, Gap: 6, AlignItems: core.AlignCenter})}
	}
	arrow := func() core.Node {
		return core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), Background: t.Surface()}}
	}

	// Icon buttons named by their tooltips, which show their shortcuts.
	format := func(id, glyph, name, keys string) core.Node {
		v := tip(id + "-tip")
		v.Children = []core.Node{
			tooltip.Arrow{View: core.View{Children: []core.Node{arrow()}}},
			core.Text{Content: name},
			tooltip.Shortcut{View: core.View{Style: t.caption()}},
		}
		return tooltip.Root{Label: name, Type: tooltip.TypeLabel, Shortcut: keys, Children: []core.Node{
			tooltip.Trigger{View: core.View{TestID: id, Role: core.RoleButton, Style: t.control(), OnPress: func(core.PressEvent) { say(strings.ToLower(name)) }, Children: text(glyph)}},
			tooltip.Content{SideOffset: 8, View: v},
		}}
	}

	// One tooltip for the alignment buttons, moving between them.
	align := tooltip.NewController()
	aligns := map[any]string{"left": "Align left", "center": "Align center", "right": "Align right"}
	alignButton := func(value, glyph string) core.Node {
		return tooltip.Trigger{Payload: value, View: core.View{TestID: "text-align-" + value, Role: core.RoleButton, Label: aligns[value], Style: t.control(),
			OnPress: func(core.PressEvent) { say("aligned " + value) }, Children: text(glyph)}}
	}
	alignTip := tip("text-align-tip")
	alignTip.Children = []core.Node{core.Text{ContentFunc: func() string { return aligns[align.Payload()] }}}

	// A popover the pointer opens, closed by a slow Apply or by Cancel.
	preview := popover.Root{Label: "Release notes", Children: []core.Node{
		popover.Trigger{OpenOnHover: true, Delay: 300 * time.Millisecond, CloseDelay: 200 * time.Millisecond, Shortcut: "mod+shift+p",
			View: core.View{TestID: "notes-trigger", Style: t.control(), Children: []core.Node{
				core.Dynamic(func(cx *core.Scope) core.Node {
					return core.Text{ContentFunc: func() string { return "Release notes (hover, " + behavior.FormatShortcut(cx, "mod+shift+p") + ")" }}
				}),
			}}},
		popover.Content{Presentation: behavior.PresentAuto, SideOffset: 10, ArrowPadding: 8, View: core.View{
			TestID: "notes-panel", Style: t.panel().Merge(core.Style{Width: core.Pt(260), Gap: 8}),
			Children: []core.Node{
				popover.Arrow{View: core.View{Children: []core.Node{arrow()}}},
				popover.Title{View: core.View{Style: ui.TypeTitle, Children: text("v0.5 release notes")}},
				popover.Description{View: core.View{Style: t.caption(), Children: text("Publishing takes a second; the second try succeeds.")}},
				hstack(8,
					popover.Close{View: core.View{TestID: "notes-publish", Class: "data-pending:opacity-60", Style: t.control(), Children: text("Publish")},
						OnAction: func(_ *primitive.Details, done func(error)) {
							failed := strings.Contains(state.GetUntracked(), "publish failed")
							cx.AfterFunc(time.Second, func() {
								if !failed {
									say("publish failed")
									done(errors.New("the registry timed out"))
									return
								}
								say("published")
								done(nil)
							})
						}},
					popover.Close{View: core.View{TestID: "notes-cancel", Style: t.control(), OnPress: func(core.PressEvent) { say("notes canceled") }, Children: text("Cancel")}},
				),
			},
		}},
	}}

	// One hover card for every contributor; Tab moves into it.
	people := hovercard.NewController()
	who := func() person {
		for _, p := range contributors {
			if p.handle == people.Payload() {
				return p
			}
		}
		return person{}
	}
	var handles []core.Node
	for _, p := range contributors {
		handles = append(handles, hovercard.Trigger{Payload: p.handle, View: core.View{TestID: "person-" + p.handle, Role: core.RoleLink, Label: "@" + p.handle,
			Style: t.control(), OnPress: func(core.PressEvent) { say("opened @" + p.handle) }, Children: text("@" + p.handle)}})
	}
	card := hovercard.Root{Label: "Contributor", Controller: people, Children: []core.Node{
		hstack(8, handles...),
		hovercard.Content{SideOffset: 8, View: core.View{TestID: "person-card", Style: t.panel().Merge(core.Style{Width: core.Pt(220), Gap: 6}), Children: []core.Node{
			hovercard.Arrow{View: core.View{Children: []core.Node{arrow()}}},
			core.Text{Style: ui.TypeTitle, ContentFunc: func() string { return who().name }},
			core.Text{Style: t.caption(), ContentFunc: func() string { return who().role }},
			nsgoui.Button{Label: "Follow", Text: "Follow", TestID: "person-follow", OnPress: func() { say("followed @" + who().handle) }},
		}}},
	}}

	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		tooltip.Group{Children: []core.Node{
			hstack(8,
				format("format-bold", "B", "Bold", "mod+b"),
				format("format-italic", "I", "Italic", "mod+i"),
				tooltip.Root{Label: "Alignment", Controller: align, Type: tooltip.TypeLabel, Children: []core.Node{
					hstack(4, alignButton("left", "⇤"), alignButton("center", "↔"), alignButton("right", "⇥")),
					tooltip.Content{SideOffset: 8, View: alignTip},
				}},
				// Nothing hovers on a touch screen: a tap opens this one.
				tooltip.Root{Label: "Synced a minute ago", Toggleable: true, Children: []core.Node{
					tooltip.Trigger{View: core.View{TestID: "sync-info", Role: core.RoleButton, Label: "Sync status", Style: t.control(), Children: text("ⓘ")}},
					tooltip.Content{SideOffset: 8, View: func() core.View { v := tip("sync-tip"); v.Children = text("Synced a minute ago"); return v }()},
				}},
				// Copying keeps the tooltip up, and it lingers as the pointer leaves.
				tooltip.Root{Label: "Copy the release URL", NoCloseOnPress: true, CloseDelay: 800 * time.Millisecond, Children: []core.Node{
					tooltip.Trigger{View: core.View{TestID: "copy-release", Role: core.RoleButton, Label: "Copy URL", Style: t.control(), OnPress: func(core.PressEvent) { say("copied") }, Children: text("Copy URL")}},
					tooltip.Content{SideOffset: 8, View: func() core.View { v := tip("copy-release-tip"); v.Children = text("Copy the release URL"); return v }()},
				}},
			),
		}},
		hstack(12, preview, card),
		core.Text{TestID: "floating-state", Style: t.caption(), ContentFunc: state.Get},
	}}
}
