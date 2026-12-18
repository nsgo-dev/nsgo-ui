package skilldocs

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/accordion"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/toast"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// ReleaseNotes is an accordion of headed notes that a button opens all at
// once; the draft refuses to close.
func ReleaseNotes(cx *core.Scope) core.Node {
	ctl := accordion.NewController()
	note := func(value, label string, keepOpen bool) core.Node {
		return accordion.Item{
			Value: value,
			OnOpenChange: func(open bool, d *primitive.Details) {
				if !open && keepOpen {
					d.Cancel() // before Root.OnValueChange
				}
			},
			View: core.View{Children: []core.Node{
				accordion.Header{View: core.View{Children: []core.Node{ // a level 3 heading
					accordion.Trigger{View: core.View{TestID: value, Label: label, Children: text(label)}},
				}}},
				accordion.Content{View: core.View{TestID: value + "-body", Children: text(label + " notes")}},
			}},
		}
	}
	return core.View{Children: []core.Node{
		nsgoui.Button{TestID: "open-all", Text: "Expand all", OnPress: func() { _ = ctl.OpenAll() }},
		accordion.Root{Multiple: true, Controller: ctl, View: core.View{Label: "Release notes", Children: []core.Node{
			note("v1", "Version 1", false),
			note("draft", "Draft", true),
		}}},
	}}
}

// Save shows a toast that loads while the save runs, then says it is saved
// or why it failed.
func Save(toasts *toast.Manager, save func() error) {
	toasts.Promise(toast.PromiseMessages{
		Loading: toast.Message{Title: "Saving"},
		Success: toast.Message{Title: "Saved"},
		Error: func(err error) toast.Message {
			return toast.Message{Title: "Not saved", Description: err.Error()} // read out at once
		},
	}, func(done func(error)) {
		go func() { done(save()) }()
	})
}

// Notices lays toasts at the top center, each showing its type, with a
// Cancel part, and fading behind the newest until the stack expands.
func Notices(toasts *toast.Manager) core.Node {
	return toast.Toaster{
		Manager: toasts,
		Side:    behavior.SideTop,
		Align:   core.AlignCenter,
		View:    core.View{TestID: "notices", Style: core.Style{Gap: 8}},
		Toast: func(cx *core.Scope, msg func() toast.Message) core.Node {
			st := toast.StateOf(cx)
			return toast.Toast{View: core.View{
				TestID: msg().ID,
				Class:  "data-type-error:border-red-600 data-type-success:border-green-600",
				StyleFunc: func() core.Style {
					if st.Expanded() || st.Front() {
						return core.Style{}
					}
					return core.Style{Opacity: core.Alpha(1 - 0.2*float32(st.Index()))}
				},
				Children: []core.Node{
					toast.Title{}, toast.Description{}, toast.Action{}, toast.Cancel{},
					toast.Close{View: core.View{Children: text("×")}}, // not for a toast that is not Dismissible
				},
			}}
		},
	}
}

func TestReleaseNotes(t *testing.T) {
	app := nsgotest.Start(t, ReleaseNotes, contract.Desktop)
	app.Press("id:open-all")
	if !app.Exists("id:v1-body") || !app.Exists("id:draft-body") {
		t.Fatal("Expand all")
	}
	app.Press("id:draft")
	app.Press("id:v1")
	if !app.Exists("id:draft-body") || app.Exists("id:v1-body") {
		t.Fatal("the draft closed, or version 1 stayed open")
	}
}

func TestNotices(t *testing.T) {
	var toasts *toast.Manager
	release := make(chan error)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		toasts = toast.NewManager(cx)
		return Notices(toasts)
	}, contract.Desktop)
	app.Post(func() { Save(toasts, func() error { return <-release }) })
	app.Settle()
	if !app.Find("id:t1").Props.Busy {
		t.Fatal("the save toast is not loading")
	}
	release <- errors.New("disk full")
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:t1").Props.Busy })
	contract.Announced(t, app, "Not saved, disk full")
	app.Post(func() {
		toasts.Add(toast.Message{Title: "Update ready", Cancel: &toast.MessageCancel{Label: "Later"}})
	})
	app.Settle()
	app.Press("label:Later")
	if got := app.Query("role:status"); len(got) != 1 || !slices.ContainsFunc(got, func(v *nsgotest.View) bool { return v.Props.TestID == "t1" }) {
		t.Fatal("Later did not close the update")
	}
}
