package main

import (
	"errors"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/accordion"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// noticeDelay is how long the slow saves and syncs take.
const noticeDelay = 800 * time.Millisecond

// noticesSection shows release notes in an accordion with headings, opened
// and closed all at once, whose draft note refuses to close while it is
// pinned, and toasts: a save shown loading then saved, a sync that fails,
// an update offering Restart or Later and a notice people cannot dismiss,
// gathered at the bottom or the top in a stack that expands under the
// pointer or always.
func noticesSection(t theme, s *state) core.Node {
	return agent.Section{
		Label: "Notices",
		Style: t.card(),
		Children: []core.Node{
			title("Notices"),
			core.Func(func(cx *core.Scope) core.Node { return releaseNotes(cx, t) }),
			toastButtons(t, s),
		},
	}
}

func releaseNotes(cx *core.Scope, t theme) core.Node {
	ctl := accordion.NewController()
	pinned := core.NewSignal(cx, true)
	settled := core.NewSignal(cx, "")
	item := func(value, label string, body core.Node, refuse func() bool) core.Node {
		return accordion.Item{
			Value: value,
			OnOpenChange: func(open bool, d *primitive.Details) {
				if !open && refuse != nil && refuse() {
					d.Cancel()
				}
			},
			OnOpenChangeComplete: func(open bool) {
				state := "closed"
				if open {
					state = "opened"
				}
				settled.Set(label + " " + state)
			},
			View: core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
				accordion.Header{View: core.View{TestID: "relnote-" + value + "-header", Children: []core.Node{
					accordion.Trigger{View: core.View{TestID: "relnote-" + value, Label: label, Style: t.control(), Children: text(label)}},
				}}},
				accordion.Content{View: core.View{TestID: "relnote-" + value + "-content", Style: core.Style{Padding: core.Symmetric(4, 2), Transition: grow}, Children: []core.Node{body}}},
			}},
		}
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		hstack(8,
			nsgoui.Button{TestID: "notes-open-all", Label: "Expand all", Size: ui.SizeSmall, OnPress: func() { _ = ctl.OpenAll() }},
			nsgoui.Button{TestID: "notes-close-all", Label: "Collapse all", Size: ui.SizeSmall, OnPress: func() { _ = ctl.CloseAll() }},
		),
		accordion.Root{
			Multiple:   true,
			Controller: ctl,
			View: core.View{Label: "Release notes", Style: core.Style{Gap: 6}, Children: []core.Node{
				item("v1", "Version 1.0", core.Text{Content: "First stable release.", Style: ui.TypeBody}, nil),
				item("v2", "Version 2.0", core.Text{Content: "Faster builds and a new dashboard.", Style: ui.TypeBody}, nil),
				item("draft", "Draft", hstack(8,
					core.Text{Content: "Pinned open", Style: ui.TypeBody},
					nsgoui.Switch{TestID: "draft-pinned", Label: "Pinned open", Checked: pinned.Get, OnChange: pinned.Set},
				), func() bool { return core.Untracked(cx, pinned.Get) }),
			}},
		},
		core.Text{TestID: "notes-state", ContentFunc: settled.Get, Style: t.caption()},
	}}
}

func toastButtons(t theme, s *state) core.Node {
	slow := func(fail bool) func(done func(error)) {
		return func(done func(error)) {
			t.cx.AfterFunc(noticeDelay, func() {
				if fail {
					done(errors.New("the server did not answer"))
					return
				}
				done(nil)
			})
		}
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		hstack(8,
			nsgoui.Button{TestID: "notice-save", Label: "Save draft", Size: ui.SizeSmall, OnPress: func() {
				s.toasts.Promise(toast.PromiseMessages{
					Loading: toast.Message{Title: "Saving draft"},
					Success: toast.Message{Title: "Draft saved"},
				}, slow(false))
			}},
			nsgoui.Button{TestID: "notice-sync", Label: "Sync", Size: ui.SizeSmall, OnPress: func() {
				s.toasts.Promise(toast.PromiseMessages{
					Loading: toast.Message{Title: "Syncing"},
					Success: toast.Message{Title: "Synced"},
					Error: func(err error) toast.Message {
						return toast.Message{Title: "Sync failed", Description: err.Error()}
					},
				}, slow(true))
			}},
			nsgoui.Button{TestID: "notice-update", Label: "Update", Size: ui.SizeSmall, OnPress: func() {
				s.toasts.Add(toast.Message{
					ID: "update", Title: "Update ready", Description: "Restart to finish installing.", Type: toast.TypeInfo,
					Action: &toast.MessageAction{Label: "Restart"},
					Cancel: &toast.MessageCancel{Label: "Later"},
				})
			}},
			nsgoui.Button{TestID: "notice-quota", Label: "Quota", Size: ui.SizeSmall, OnPress: func() {
				s.toasts.Add(toast.Message{
					ID: "quota", Title: "Storage almost full", Type: toast.TypeWarning, Duration: -1,
					Dismissible: func() bool { return false },
					Cancel:      &toast.MessageCancel{Label: "Got it"},
				})
			}},
		),
		hstack(8,
			core.Text{Content: "Toasts on top", Style: ui.TypeBody},
			nsgoui.Switch{TestID: "toasts-top", Label: "Toasts on top", Checked: s.toastsTop.Get, OnChange: s.toastsTop.Set},
			core.Text{Content: "Always expanded", Style: ui.TypeBody},
			nsgoui.Switch{TestID: "toasts-expanded", Label: "Always expanded", Checked: s.toastsExpanded.Get, OnChange: s.toastsExpanded.Set},
		),
	}}
}

// toaster renders the toasts s.toasts holds, at the bottom or the top end
// corner; collapsed, the toasts behind the newest show their title only and
// fade by their place in the stack.
func toaster(t theme, s *state) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		side := behavior.SideBottom
		if s.toastsTop.Get() {
			side = behavior.SideTop
		}
		return toast.Toaster{
			Manager:    s.toasts,
			Side:       side,
			Expanded:   s.toastsExpanded.Get(),
			Gap:        8,
			View:       core.View{TestID: "toasts", Style: core.Style{Gap: 8}},
			LayerStyle: core.Style{Padding: core.All(16)},
			Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
				st := toast.StateOf(cx)
				collapsed := func() bool { return !st.Expanded() && !st.Front() }
				return toast.Toast{View: core.View{
					TestID: "toast-" + msg().ID,
					Class:  "data-type-success:border-green-600 data-type-info:border-blue-600 data-type-warning:border-amber-500 data-type-error:border-red-600 data-type-loading:opacity-80",
					StyleFunc: func() core.Style {
						style := t.panel().Merge(core.Style{Width: core.Pt(280)})
						if collapsed() {
							style.Opacity = core.Alpha(max(0.4, 1-0.2*float32(st.Index())))
						}
						return style
					},
					Children: []core.Node{
						toast.Title{View: core.View{Style: ui.TypeTitle}},
						core.Show{When: func() bool { return !collapsed() }, Then: func(*core.Scope) core.Node {
							return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
								toast.Description{View: core.View{Style: t.caption()}},
								hstack(8,
									toast.Action{View: core.View{Style: t.control()}},
									toast.Cancel{View: core.View{Style: t.control()}},
									toast.Close{View: core.View{Style: t.control(), Children: text("Dismiss")}},
								),
							}}
						}},
					},
				}}
			},
		}
	})
}
