package numberinput_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/numberinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestHeldStepperCommitsOnce(t *testing.T) {
	var (
		commits, observed, live []string
		ctl                     = primitive.NewStateController[float64]()
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		b := agent.New(cx, agent.Options{})
		b.Observe(func(c agent.Change) { observed = append(observed, fmt.Sprint(c.After)) })
		b.ObserveWith(agent.ObserveOptions{Live: true}, func(c agent.Change) {
			if c.Live {
				live = append(live, fmt.Sprint(c.After))
			}
		})
		return numberinput.Root{
			View:       core.View{Label: "Quantity", Children: parts()},
			Max:        10,
			Controller: ctl,
			OnValueCommit: func(v float64, d *primitive.Details) {
				commits = append(commits, fmt.Sprintf("%v:%s:%s", v, d.Reason, d.Source))
			},
		}
	}, contract.Desktop)

	app.Press("id:inc")
	app.PressDown("id:inc")
	app.Advance(500 * time.Millisecond)
	app.PressUp("id:inc")
	held := ctl.Value()
	if held <= 2 {
		t.Fatalf("holding should repeat: %v", held)
	}
	app.Focus("id:input")
	app.Key("up")
	app.Post(func() {
		if err := ctl.SetValue(0); err != nil {
			t.Errorf("SetValue: %v", err)
		}
	})
	app.Settle()

	want := []string{
		"1:incrementPress:touch",
		fmt.Sprintf("%v:incrementPress:touch", held),
		fmt.Sprintf("%v:stepKey:keyboard", held+1),
		"0:imperative:programmatic",
	}
	if !slices.Equal(commits, want) {
		t.Fatalf("commits = %v, want %v", commits, want)
	}
	if wantObs := []string{"1", fmt.Sprint(held), fmt.Sprint(held + 1), "0"}; !slices.Equal(observed, wantObs) {
		t.Fatalf("observed = %v, want %v", observed, wantObs)
	}
	// Each press and arrow hold is an interaction, its steps live until it ends.
	var wantLive []string
	for v := 1; v <= int(held)+1; v++ {
		wantLive = append(wantLive, fmt.Sprint(v))
	}
	if !slices.Equal(live, wantLive) {
		t.Fatalf("live = %v, want %v", live, wantLive)
	}
}

func TestReadOnlyRefusesChanges(t *testing.T) {
	h := start(t, numberinput.Root{DefaultValue: 3, ReadOnly: func() bool { return true }})
	app := h.app
	if !app.Find("id:inc").Props.Disabled || !app.Find("id:dec").Props.Disabled {
		t.Fatal("steppers are disabled while read-only")
	}
	if !app.Find("id:input").Input.Readonly {
		t.Fatal("the text field is read-only")
	}
	app.Post(func() {
		res := h.bridge.Act(context.Background(), []agent.Step{{Ref: "Quantity", Action: "setValue", Args: []any{5}}})
		if res.OK || res.Error == nil || res.Error.Message != `numberinput "Quantity" is read-only` {
			t.Errorf("agent on read-only: %+v", res)
		}
		if c := h.bridge.Snapshot()[0]; c.State["readOnly"] != true {
			t.Errorf("state = %v", c.State)
		}
	})
	app.Settle()
	if h.get() != 3 || len(h.reasons) != 0 {
		t.Fatalf("value = %v reasons = %v", h.get(), h.reasons)
	}
}
