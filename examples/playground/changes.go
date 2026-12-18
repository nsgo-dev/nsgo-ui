package main

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/segmented"
	"github.com/nsgo-dev/nsgo-ui/pkg/toggle"
	"github.com/nsgo-dev/nsgo-ui/pkg/toolbar"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// releases is the data of the Release section, which shows where each
// change came from and why.
type releases struct {
	cx        *core.Scope
	channel   *core.Signal[string]
	locked    *core.Signal[bool]
	workers   *core.Signal[float64]
	restarted *core.Signal[string]
	log       *core.Signal[[]string]
	restart   *dialog.Controller
	// drained is set once web refused its first restart.
	drained bool
}

func newReleases(cx *core.Scope) *releases {
	return &releases{
		cx:        cx,
		channel:   core.NewSignal(cx, "stable"),
		locked:    core.NewSignal(cx, false),
		workers:   core.NewSignal(cx, 4.0),
		restarted: core.NewSignal(cx, "Nothing restarted"),
		log:       core.NewSignalFunc(cx, []string(nil), slices.Equal[[]string]),
		restart:   dialog.NewController(),
	}
}

// note logs what changed with its details' reason and source, newest first.
func (r *releases) note(what string, d *primitive.Details) {
	line := fmt.Sprintf("%s · %s · %s", what, d.Reason, d.Source)
	next := append([]string{line}, r.log.GetUntracked()...)
	r.log.Set(next[:min(len(next), 6)])
}

// slowly finishes an action after a while, as a real restart or publish
// would, with fail's error.
func (r *releases) slowly(done func(error), fail func() error) {
	r.cx.Run(func() {
		r.cx.AfterFunc(1500*time.Millisecond, func() { done(fail()) })
	})
}

// restartAction restarts the dialog's service: web refuses the first time,
// so the dialog stays open in the error state until Restart is pressed again.
func (r *releases) restartAction(_ *primitive.Details, done func(error)) {
	r.slowly(done, func() error {
		if r.restart.Payload() == "web" && !r.drained {
			r.drained = true
			return errors.New("web is draining connections; try again")
		}
		return nil
	})
}

// publishAction publishes the channel; nightly builds are refused.
func (r *releases) publishAction(d *primitive.Details, done func(error)) {
	channel := r.channel.GetUntracked()
	r.slowly(func(err error) {
		if err == nil {
			r.note("published "+channel, d)
		}
		done(err)
	}, func() error {
		if channel == "nightly" {
			return errors.New("nightly builds cannot be published")
		}
		return nil
	})
}

// releaseSection shows the change model: every change logs its reason and
// source, the workers commit once per held press, the channel turns
// read-only while locked, a disabled toolbar item stays reachable, and the
// services share one restart dialog through its controller, whose Restart
// and the Publish button are slow actions that can fail.
func releaseSection(t theme, s *state) core.Node {
	r := s.releases
	var services []core.Node
	for _, name := range []string{"api", "web"} {
		services = append(services, hstack(8,
			core.Text{Content: name, Style: t.mono()},
			dialog.Trigger{Payload: name, View: core.View{TestID: "restart-" + name, Label: "Restart " + name, Style: t.control(), Children: text("Restart…")}},
		))
	}
	return agent.Section{
		Label: "Release",
		Style: t.card(),
		Children: []core.Node{
			title("Release"),
			hstack(16,
				labelled(t, "Channel (read-only while locked)", hstack(8,
					segmented.Root{
						Value:         r.channel.Get,
						ReadOnly:      r.locked.Get,
						OnValueChange: func(v string, d *primitive.Details) { r.note("channel "+v, d); r.channel.Set(v) },
						View: core.View{TestID: "channel", Label: "Release channel", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
							segmented.Item{Value: "stable", View: core.View{TestID: "channel-stable", Label: "Stable", Style: t.control(), Children: text("Stable")}},
							segmented.Item{Value: "beta", View: core.View{TestID: "channel-beta", Label: "Beta", Style: t.control(), Children: text("Beta")}},
							segmented.Item{Value: "nightly", View: core.View{TestID: "channel-nightly", Label: "Nightly", Style: t.control(), Children: text("Nightly")}},
						}},
					},
					toggle.Root{
						Pressed:         r.locked.Get,
						OnPressedChange: func(v bool, d *primitive.Details) { r.note(fmt.Sprint("locked ", v), d); r.locked.Set(v) },
						View:            core.View{TestID: "channel-lock", Label: "Lock channel", Style: t.control(), Children: text("🔒")},
					},
				)),
				labelled(t, "Workers (commits once per held press)", numberinput.Root{
					Min: 1, Max: 20,
					Value:         r.workers.Get,
					OnValueChange: func(v float64, _ *primitive.Details) { r.workers.Set(v) },
					OnValueCommit: func(v float64, d *primitive.Details) { r.note(fmt.Sprint("workers ", v), d) },
					View: core.View{Label: "Workers", Style: core.Style{Direction: core.Row, Gap: 4, AlignItems: core.AlignCenter}, Children: []core.Node{
						numberinput.Decrement{View: core.View{TestID: "workers-dec", Label: "Fewer workers", Style: t.control(), Children: text("−")}},
						numberinput.Input{View: core.Input{TestID: "workers", Style: core.Style{Width: core.Pt(48), TextAlign: core.TextAlignCenter}}},
						numberinput.Increment{View: core.View{TestID: "workers-inc", Label: "More workers", Style: t.control(), Children: text("+")}},
					}},
				}),
			),
			toolbar.Root{
				FocusableWhenDisabled: true,
				View: core.View{TestID: "release-actions", Label: "Release actions", Style: core.Style{Direction: core.Row, Gap: 4}, Children: []core.Node{
					toolbar.Item{View: core.View{TestID: "promote", Label: "Promote", Style: t.control(), Children: text("Promote"),
						OnPress: func(core.PressEvent) { r.restarted.Set("Promoted " + r.channel.GetUntracked()) }}},
					toolbar.Item{View: core.View{TestID: "rollback", Label: "Roll back (focusable while disabled)", Style: t.control(), Children: text("Roll back"),
						Disabled: func() bool { return true }, OnPress: func(core.PressEvent) { r.restarted.Set("Rolled back") }}},
				}},
			},
			dialog.Root{
				Label:      "Restart service",
				Controller: r.restart,
				Children: append(services,
					dialog.Backdrop{View: core.View{Style: t.backdrop()}},
					dialog.Content{View: core.View{TestID: "restart-dialog", Style: t.panel().Merge(core.Style{Width: core.Pt(280)}), Children: []core.Node{
						core.Text{TestID: "restart-question", Style: ui.TypeTitle, ContentFunc: func() string { return fmt.Sprintf("Restart %v?", r.restart.Payload()) }},
						hstack(8,
							// Slow: pending until the restart finishes, open with an error if it fails.
							dialog.Close{ReturnValue: true, OnAction: r.restartAction, PendingAnnouncement: "Restarting",
								View: core.View{TestID: "restart-confirm", Label: "Restart", Style: t.control(), Class: slowClass, Children: text("Restart")}},
							dialog.Close{View: core.View{TestID: "restart-cancel", Label: "Cancel", Style: t.control(), Children: text("Cancel")}},
						),
					}}},
				),
			},
			nsgoui.Button{Label: "Restart everything", Text: "Restart everything", Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: func() {
				// The controller opens the shared dialog from anywhere and
				// hears how it closed.
				_ = r.restart.Open("every service", func(res dialog.Result) {
					if res.ReturnValue == true {
						r.restarted.Set("Restarted every service")
					} else {
						r.restarted.Set("Restart canceled (" + res.Reason.String() + ")")
					}
				})
			}},
			nsgoui.Button{TestID: "publish", Text: "Publish release", Size: ui.SizeSmall, PendingAnnouncement: "Publishing",
				OnAction: r.publishAction},
			core.Text{TestID: "restarted", ContentFunc: r.restarted.Get, Style: t.caption()},
			core.Text{TestID: "change-log", Style: t.mono(), ContentFunc: func() string {
				out := ""
				for i, line := range r.log.Get() {
					if i > 0 {
						out += "\n"
					}
					out += line
				}
				if out == "" {
					return "Changes show here with their reason and source."
				}
				return out
			}},
		},
	}
}

// slowClass styles a slow action's part: dimmed while pending, red after a
// failure until the next press.
const slowClass = "aria-busy:opacity-50 data-error:border-red-500 data-error:text-red-600"
