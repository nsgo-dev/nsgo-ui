package skilldocs

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/alertdialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// ReasonMute is Volume's own reason, beside the shared ones.
var ReasonMute = behavior.NewReason("mute")

// Volume is a level from 0 to 10 with a Louder button that repeats while
// held, and a Mute action the app can veto.
type Volume struct {
	View          core.View
	Value         func() int
	DefaultValue  int
	OnValueChange func(value int, details *primitive.Details)
	// OnValueCommit runs once a held press ends, not for every repeat.
	OnValueCommit func(value int, details *primitive.Details)
	// OnMute runs before muting; Details.Cancel keeps the level.
	OnMute     func(details *primitive.Details)
	Controller *primitive.StateController[int]
}

// Render implements core.Node.
func (vol Volume) Render(cx *core.Scope) core.Node {
	comp := primitive.New(cx, primitive.Spec{Kind: "volume", Label: vol.View.Label, Ref: vol.View.Ref})
	level := primitive.NewState(cx, primitive.StateOptions[int]{
		Value:    vol.Value,
		Default:  vol.DefaultValue,
		Disabled: comp.Disabled,
		OnChange: vol.OnValueChange,
		OnCommit: vol.OnValueCommit,
	})
	vol.Controller.Attach(cx, level)
	primitive.Expose(comp, "value", level)
	louder := func() bool { return level.Get() < 10 }
	step := func() bool { return level.Set(level.Peek()+1, behavior.ReasonIncrementPress) }
	mute := func(reason behavior.Reason) {
		// An action, not a state: OnMute may cancel it.
		if primitive.Dispatch(cx, reason, vol.OnMute) {
			level.Set(0, reason)
		}
	}
	comp.Action("mute", func([]any) (any, error) { mute(behavior.ReasonImperative); return nil, nil })

	repeat := behavior.NewRepeat(cx, behavior.RepeatOptions{
		OnStep:   step,
		Disabled: func() bool { return !louder() },
		OnStart:  level.Begin,                                            // the held press is one interaction
		OnStop:   func() { level.Commit(behavior.ReasonIncrementPress) }, // committed once as it ends
	})
	v := vol.View
	v.Children = []core.Node{
		// TrackInput after Repeat binds its handlers, so each step reports its device.
		primitive.TrackInput(cx, repeat.Bind(primitive.Part{Role: core.RoleButton, Label: "Louder"}.Bind(
			core.View{TestID: "louder", Children: text("+")}))),
		primitive.Part{Scope: cx, Role: core.RoleButton, Label: "Mute", OnPress: func(core.PressEvent) { mute(ReasonMute) }}.Bind(
			core.View{TestID: "mute", Children: text("Mute")}),
	}
	return comp.Root(v)
}

func TestVolumeCommitsOncePerHold(t *testing.T) {
	var (
		commits []string
		muted   bool
		ctl     = primitive.NewStateController[int]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		agent.New(cx, agent.Options{})
		return Volume{
			View:       core.View{Label: "Volume"},
			Controller: ctl,
			OnValueCommit: func(v int, d *primitive.Details) {
				commits = append(commits, fmt.Sprintf("%d %s %s", v, d.Reason, d.Source))
			},
			OnMute: func(d *primitive.Details) {
				if !muted {
					d.Cancel() // the first mute is refused
				}
				muted = true
			},
		}
	}, contract.Desktop)

	app.PressDown("id:louder")
	app.Advance(500 * time.Millisecond)
	app.PressUp("id:louder")
	held := ctl.Value()
	app.Press("id:mute")
	app.Press("id:mute")
	want := []string{fmt.Sprintf("%d incrementPress touch", held), "0 mute touch"}
	if held < 2 || !slices.Equal(commits, want) {
		t.Fatalf("commits = %v, want %v", commits, want)
	}
}

// Files lists files whose Delete buttons share one confirm dialog: each
// Trigger passes its file as the payload, and the content reads it back.
func Files(cx *core.Scope, deleted *[]string) core.Node {
	confirm := alertdialog.NewController()
	var rows []core.Node
	for _, name := range []string{"notes.txt", "plan.md"} {
		rows = append(rows, alertdialog.Trigger{Payload: name, View: core.View{TestID: "delete-" + name, Children: text("Delete " + name)}})
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		alertdialog.Root{Label: "Delete file", Controller: confirm, Children: append(rows,
			alertdialog.Backdrop{},
			alertdialog.Content{View: core.View{TestID: "confirm-delete", Children: []core.Node{
				alertdialog.Title{View: core.View{Children: []core.Node{core.Text{ContentFunc: func() string {
					return fmt.Sprintf("Delete %v?", confirm.Payload())
				}}}}},
				alertdialog.Cancel{View: core.View{Children: text("Keep")}},
				alertdialog.Action{ReturnValue: true, View: core.View{TestID: "confirm", Children: text("Delete")}},
			}}},
		)},
		nsgoui.Button{Label: "Delete all", Text: "Delete all", OnPress: func() {
			// Open from anywhere and hear how it closed.
			_ = confirm.Open("every file", func(r alertdialog.Result) {
				if r.ReturnValue == true {
					*deleted = append(*deleted, "every file")
				}
			})
		}},
	}}
}

func TestFilesShareOneConfirmDialog(t *testing.T) {
	var deleted []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return Files(cx, &deleted) }, contract.Desktop)
	app.Press("id:delete-plan.md")
	if !app.Exists("text:Delete plan.md?") {
		t.Fatal("the dialog reads the trigger's payload")
	}
	app.Press("text:Keep")
	app.Press("label:Delete all")
	app.Press("id:confirm")
	if !slices.Equal(deleted, []string{"every file"}) {
		t.Fatalf("deleted = %v", deleted)
	}
}
