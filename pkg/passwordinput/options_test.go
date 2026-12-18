package passwordinput_test

import (
	"context"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/form"
	"github.com/nsgo-dev/nsgo-ui/pkg/passwordinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCapsLockWhileFocused(t *testing.T) {
	var (
		capsEvents []bool
		capsReader func() bool
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			passwordinput.Root{
				OnCapsLockChange: func(on bool) { capsEvents = append(capsEvents, on) },
				View: core.View{
					TestID: "root",
					Label:  "Password",
					Class:  "data-caps-lock:opacity-50",
					Children: []core.Node{
						core.Func(func(cx *core.Scope) core.Node {
							capsReader = passwordinput.CapsLockOf(cx)
							return nil
						}),
						passwordinput.Input{View: core.Input{TestID: "input"}},
						passwordinput.CapsLock{View: core.View{
							TestID:   "caps",
							Children: []core.Node{core.Text{Content: "Caps Lock is on"}},
						}},
					},
				},
			},
			core.Input{TestID: "other", Label: "Other"},
		}}
	}, contract.Desktop)

	if app.Exists("id:caps") {
		t.Fatal("caps lock indicator should not show initially")
	}

	app.Focus("id:input")
	// Typing an uppercase letter without Shift indicates Caps Lock is on.
	app.Type("id:input", "A")
	if !app.Exists("id:caps") || app.Find("id:caps").Props.Role != core.RoleStatus {
		t.Fatal("caps lock indicator should show when uppercase typed without Shift")
	}
	if app.Find("id:root").Style.Opacity != 0.5 {
		t.Fatal("root should carry caps-lock data state")
	}
	var on bool
	app.Post(func() { on = capsReader() })
	app.Settle()
	if !on {
		t.Fatal("CapsLockOf should report true")
	}

	// Blurring hides the focused Caps Lock state.
	app.Focus("id:other")
	if app.Exists("id:caps") {
		t.Fatal("caps lock indicator should hide when unfocused")
	}

	// Refocusing restores it; pressing CapsLock toggles it off.
	app.Focus("id:input")
	if !app.Exists("id:caps") {
		t.Fatal("caps lock indicator should show again on focus")
	}
	app.KeyPress("id:input", "CapsLock")
	if app.Exists("id:caps") {
		t.Fatal("CapsLock key should toggle caps lock off")
	}

	// Pasting uppercase text does not falsely trigger Caps Lock.
	app.Paste("id:input", core.PasteEvent{Text: "SECRET"})
	if app.Exists("id:caps") {
		t.Fatal("pasting uppercase should not trigger caps lock")
	}

	want := []bool{true, false, true, false}
	if !slices.Equal(capsEvents, want) {
		t.Fatalf("capsEvents = %v, want %v", capsEvents, want)
	}
}

func TestRehideOnSubmitResetAndWindowHide(t *testing.T) {
	var (
		reasons []string
		ctl     = form.NewController()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return form.Root{
			Controller: ctl,
			OnSubmit:   func(primitive.FormValues, *primitive.Details) {},
			View: core.View{Children: []core.Node{
				passwordinput.Root{
					Name:           "password",
					DefaultValue:   "s3cr3t",
					DefaultVisible: true,
					OnVisibleChange: func(v bool, d *primitive.Details) {
						if !v {
							reasons = append(reasons, d.Reason.String())
						}
					},
					View: core.View{Label: "Password", Children: []core.Node{
						passwordinput.Input{View: core.Input{TestID: "input"}},
						passwordinput.Toggle{View: core.View{TestID: "toggle", Label: "Show", Children: []core.Node{core.Text{Content: "show"}}}},
					}},
				},
			}},
		}
	}, contract.Desktop)

	if app.Find("id:input").Input.Masked {
		t.Fatal("DefaultVisible should start unmasked")
	}

	// 1. Form submit re-hides the password.
	app.Post(func() { ctl.Submit() })
	app.Settle()
	if !app.Find("id:input").Input.Masked {
		t.Fatal("form submit should re-hide password")
	}

	// 2. Form reset re-hides the password.
	app.Press("id:toggle")
	if app.Find("id:input").Input.Masked {
		t.Fatal("toggle should show password")
	}
	app.Post(func() { ctl.Reset() })
	app.Settle()
	if !app.Find("id:input").Input.Masked {
		t.Fatal("form reset should re-hide password")
	}

	// 3. Window hide / background re-hides the password.
	app.Press("id:toggle")
	if app.Find("id:input").Input.Masked {
		t.Fatal("toggle should show password again")
	}
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleBackground})
	if !app.Find("id:input").Input.Masked {
		t.Fatal("window hide should re-hide password")
	}

	want := []string{"submit", "reset", "windowHide"}
	if !slices.Equal(reasons, want) {
		t.Fatalf("re-hide reasons = %v, want %v", reasons, want)
	}
}

func TestCancelableOnVisibleChange(t *testing.T) {
	var bridge *agent.Bridge
	allow := false
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return passwordinput.Root{
			OnVisibleChange: func(_ bool, d *primitive.Details) {
				if !allow {
					d.Cancel()
				}
			},
			View: core.View{Label: "Password", Children: []core.Node{
				passwordinput.Input{View: core.Input{TestID: "input"}},
				passwordinput.Toggle{View: core.View{TestID: "toggle", Label: "Show", Children: []core.Node{core.Text{Content: "show"}}}},
			}},
		}
	}, contract.Desktop)

	app.Press("id:toggle")
	if !app.Find("id:input").Input.Masked {
		t.Fatal("canceled OnVisibleChange should keep password masked")
	}
	var res agent.ActResult
	app.Post(func() {
		res = bridge.Act(context.Background(), []agent.Step{{Ref: "Password", Action: "setVisible", Args: []any{true}}})
	})
	app.Settle()
	if res.OK || !app.Find("id:input").Input.Masked {
		t.Fatalf("canceled agent setVisible should fail and stay masked: %+v", res)
	}

	allow = true
	app.Press("id:toggle")
	if app.Find("id:input").Input.Masked {
		t.Fatal("allowed OnVisibleChange should reveal password")
	}
}
