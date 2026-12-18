package behavior_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type editFixture struct {
	app    *nsgotest.App
	e      *behavior.InlineEdit
	name   *core.Signal[string]
	after  *core.Ref
	events []string
}

// startEdit renders a renamable name between two buttons; names that are
// blank are refused.
func startEdit(t *testing.T, opts behavior.InlineEditOptions) *editFixture {
	t.Helper()
	f := &editFixture{after: new(core.Ref)}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		f.name = core.NewSignal(cx, "Draft")
		opts.Value = f.name.Get
		opts.OnCommit = func(text string, reason behavior.Reason) bool {
			f.events = append(f.events, "commit "+text+" "+reason.String())
			if strings.TrimSpace(text) == "" {
				return false
			}
			f.name.Set(text)
			return true
		}
		opts.OnCancel = func(reason behavior.Reason) { f.events = append(f.events, "cancel "+reason.String()) }
		opts.OnEditingChange = func(on bool, reason behavior.Reason) {
			if on {
				f.events = append(f.events, "start "+reason.String())
			}
		}
		f.e = behavior.NewInlineEdit(cx, opts)
		button := func(id string) core.Node {
			var ref *core.Ref
			if id == "after" {
				ref = f.after
			}
			return core.View{Ref: ref, Role: core.RoleButton, TestID: id, OnPress: func(core.PressEvent) {}, Children: []core.Node{core.Text{Content: id}}}
		}
		return core.View{Children: []core.Node{
			button("before"),
			f.e.Node(
				core.View{TestID: "name", Label: "Rename", Children: []core.Node{core.Text{ContentFunc: f.name.Get}}},
				core.Input{TestID: "editor", Label: "Name"},
			),
			button("after"),
		}}
	}, desktopEnv)
	return f
}

func (f *editFixture) want(t *testing.T, events ...string) {
	t.Helper()
	if !slices.Equal(f.events, events) {
		t.Fatalf("events = %q, want %q", f.events, events)
	}
	f.events = nil
}

func TestInlineEditKeys(t *testing.T) {
	f := startEdit(t, behavior.InlineEditOptions{})
	f.app.Focus("id:name")
	f.app.Key("enter")
	contract.CheckFocus(t, f.app, "id:editor")
	if f.app.Find("id:editor").Text != "Draft" {
		t.Fatalf("editor starts with %q", f.app.Find("id:editor").Text)
	}
	f.app.Clear("id:editor")
	f.app.Type("id:editor", "Plan")
	f.app.Submit("id:editor")
	f.want(t, "start keyboard", "commit Plan keyboard")
	contract.CheckFocus(t, f.app, "id:name")
	if f.app.Exists("id:editor") || f.name.GetUntracked() != "Plan" {
		t.Fatal("Enter saves and closes the editor")
	}
	// F2 starts, Escape cancels and returns the focus.
	f.app.Key("f2")
	f.app.Type("id:editor", "Nope")
	f.app.Key("escape")
	f.want(t, "start keyboard", "cancel escapeKey")
	contract.CheckFocus(t, f.app, "id:name")
	if f.name.GetUntracked() != "Plan" {
		t.Fatal("Escape kept the text")
	}
	// A refused text keeps the editor open.
	f.app.Key("f2")
	f.app.Clear("id:editor")
	f.app.Submit("id:editor")
	f.want(t, "start keyboard", "commit  keyboard")
	contract.CheckFocus(t, f.app, "id:editor")
	// Tab saves and moves on; Shift+Tab back.
	f.app.Type("id:editor", "Spec")
	f.app.Key("tab")
	f.want(t, "commit Spec keyboard")
	contract.CheckFocus(t, f.app, "id:after")
	f.app.Key("shift+tab")
	f.app.Key("enter")
	f.app.Clear("id:editor")
	f.app.Type("id:editor", "Back")
	f.app.Key("shift+tab")
	contract.CheckFocus(t, f.app, "id:before")
	f.want(t, "start keyboard", "commit Back keyboard")
}

func TestInlineEditPointerAndBlur(t *testing.T) {
	f := startEdit(t, behavior.InlineEditOptions{})
	f.app.Press("id:name")
	if f.app.Exists("id:editor") {
		t.Fatal("a single press does not start editing")
	}
	f.app.Advance(time.Second) // past the double-click interval
	f.app.DoublePress("id:name")
	f.want(t, "start itemPress")
	f.app.Clear("id:editor")
	f.app.Type("id:editor", "Clicked")
	// The focus leaving saves.
	f.app.Focus("id:after")
	f.want(t, "commit Clicked blur")
	if f.app.Exists("id:editor") || f.name.GetUntracked() != "Clicked" {
		t.Fatal("blur saves")
	}
	contract.CheckFocus(t, f.app, "id:after")

	g := startEdit(t, behavior.InlineEditOptions{StartOnPress: true, Disabled: func() bool { return false }})
	g.app.Press("id:name")
	g.want(t, "start itemPress")
	// A refused blur keeps editing and takes the focus back.
	g.app.Clear("id:editor")
	g.app.Post(g.after.Focus) // a click elsewhere
	g.app.Settle()
	g.want(t, "commit  blur")
	contract.CheckFocus(t, g.app, "id:editor")
	g.app.Post(func() { g.e.Cancel(behavior.ReasonImperative) })
	g.app.Settle()
	g.want(t, "cancel imperative")
}
