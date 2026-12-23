package nsgoui_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	nsgoui "github.com/nsgo-dev/nsgo-ui/pkg/nsgoui"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestButtonAsyncAction(t *testing.T) {
	var (
		bridge  *agent.Bridge
		done    []func(error)
		starts  []string
		presses int
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		bridge = agent.New(cx, agent.Options{})
		return core.View{Children: []core.Node{
			nsgoui.Button{TestID: "save", Text: "Save", PendingAnnouncement: "Saving",
				OnPress: func() { presses++ },
				OnAction: func(d *primitive.Details, fn func(error)) {
					starts = append(starts, d.Reason.String()+":"+d.Source.String())
					done = append(done, fn)
				}},
		}}
	}, contract.Desktop)
	finish := func(err error) {
		app.Post(func() { done[len(done)-1](err) })
		app.Settle()
	}
	state := func() map[string]any {
		var st map[string]any
		app.Post(func() {
			for _, c := range bridge.Snapshot() {
				if c.Component == "button" {
					st = c.State
				}
			}
		})
		app.Settle()
		return st
	}

	app.Focus("id:save")
	app.Key("enter")
	save := app.Find("id:save")
	if !save.Props.Busy || save.Props.Disabled || !save.Focused {
		t.Fatalf("pending button props = %+v focused=%v", save.Props, save.Focused)
	}
	if st := state(); st["pending"] != true || st["busy"] != true {
		t.Fatalf("pending button state = %v", st)
	}
	contract.Announced(t, app) // said only once it has been pending a second
	app.Press("id:save")       // ignored while pending
	app.Advance(time.Second)
	if presses != 1 {
		t.Fatalf("presses=%d", presses)
	}
	contract.Announced(t, app, "Saving")
	finish(errors.New("offline"))
	if st := state(); st["error"] != "offline" || st["busy"] != false {
		t.Fatalf("failed button state = %v", st)
	}

	var got *agent.ActResult
	app.Post(func() {
		bridge.ActAsync(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}, func(r agent.ActResult) { got = &r })
	})
	app.Settle()
	if got != nil || state()["error"] != nil {
		t.Fatalf("the agent's press finished early or kept the error: %+v %v", got, state())
	}
	var busy agent.ActResult
	app.Post(func() { busy = bridge.Act(context.Background(), []agent.Step{{Ref: "Save", Action: "press"}}) })
	app.Settle()
	if busy.OK || busy.Error.Code != "failed" {
		t.Fatalf("a press of a pending button = %+v", busy)
	}
	finish(nil)
	if got == nil || !got.OK {
		t.Fatalf("agent press = %+v", got)
	}
	// The press comes through button.Root, which knows the device.
	if want := []string{"triggerPress:keyboard", "triggerPress:agent"}; !slices.Equal(starts, want) {
		t.Fatalf("starts = %v, want %v", starts, want)
	}
	contract.CheckAgentReady(t, app, bridge, contract.AgentReadyOptions{
		Components: []contract.ComponentCheck{{Ref: "Save", Kind: "button", Actions: []string{"press"}, State: map[string]any{"busy": false}}},
	})
}

func TestButtonShortcut(t *testing.T) {
	var wantLabel string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		wantLabel = cx.KeyLabel("mod+enter")
		return nsgoui.Button{TestID: "send", Text: "Send", Shortcut: "mod+enter", OnPress: func() {}}
	}, contract.Desktop)

	if !app.Exists("id:send-shortcut") {
		t.Fatalf("expected shortcut hint on desktop with hardware keyboard\n%s", app.Dump())
	}
	if got := app.Find("id:send-shortcut").Text; got != wantLabel || got == "" {
		t.Fatalf("shortcut text = %q, want %q", got, wantLabel)
	}

	phone := nsgotest.Environment(core.Environment{
		Locale:           "en-US",
		OS:               core.OSIOS,
		Idiom:            core.IdiomPhone,
		Pointer:          core.PointerCoarse,
		HardwareKeyboard: false,
	})
	touchApp := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return nsgoui.Button{TestID: "send", Text: "Send", Shortcut: "mod+enter", OnPress: func() {}}
	}, phone)
	if touchApp.Exists("id:send-shortcut") {
		t.Fatal("shortcut hint should not show without a hardware keyboard")
	}
}
