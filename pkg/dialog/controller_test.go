package dialog_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/dialog"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// rows renders a list whose rows share one confirm dialog, each Delete
// trigger passing its row as the payload.
func rows(t *testing.T, ctl *dialog.Controller, veto *bool) *nsgotest.App {
	t.Helper()
	return nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var children []core.Node
		for _, row := range []string{"a", "b"} {
			children = append(children, dialog.Trigger{Payload: row, View: core.View{TestID: "delete-" + row, Children: text("Delete " + row)}})
		}
		children = append(children,
			dialog.Content{View: core.View{TestID: "panel", Style: core.Style{Width: core.Pt(200), Height: core.Pt(100)}, Children: []core.Node{
				core.Text{TestID: "question", ContentFunc: func() string { return fmt.Sprintf("Delete %v?", ctl.Payload()) }},
				dialog.Close{ReturnValue: "delete", View: core.View{TestID: "confirm", Children: text("Delete")}},
				dialog.Close{View: core.View{TestID: "keep", Children: text("Keep")}},
			}}},
		)
		return core.View{Style: core.Style{Width: core.Pt(400), Height: core.Pt(300)}, Children: []core.Node{
			dialog.Root{Label: "Delete row", Controller: ctl, Children: children,
				OnOpenChange: func(open bool, d *primitive.Details) {
					if open && veto != nil && *veto {
						d.Cancel()
					}
				}},
		}}
	}, contract.Desktop)
}

func TestControllerOpensWithPayloadAndReportsResult(t *testing.T) {
	ctl := dialog.NewController()
	if ctl.Mounted() || ctl.IsOpen() || ctl.Payload() != nil {
		t.Fatal("an unmounted controller reads zero values")
	}
	if err := ctl.Open("x", nil); !errors.Is(err, primitive.ErrNotMounted) {
		t.Fatalf("Open before mount = %v", err)
	}
	var results []dialog.Result
	veto := false
	app := rows(t, ctl, &veto)

	app.Post(func() {
		if err := ctl.Open("a", func(r dialog.Result) { results = append(results, r) }); err != nil {
			t.Errorf("Open: %v", err)
		}
	})
	app.Settle()
	if !ctl.IsOpen() || app.Find("id:question").Text != "Delete a?" {
		t.Fatalf("open with payload: open=%v text=%q", ctl.IsOpen(), app.Find("id:question").Text)
	}
	app.Press("id:confirm")
	if ctl.IsOpen() || len(results) != 1 || results[0].Reason != behavior.ReasonClosePress || results[0].ReturnValue != "delete" {
		t.Fatalf("results = %+v", results)
	}

	app.Post(func() { _ = ctl.Open("b", func(r dialog.Result) { results = append(results, r) }) })
	app.Settle()
	app.Key("escape")
	if len(results) != 2 || results[1].Reason != behavior.ReasonEscapeKey || results[1].ReturnValue != nil ||
		!behavior.IsDismissal(results[1].Reason) {
		t.Fatalf("results = %+v", results)
	}

	app.Post(func() {
		_ = ctl.Open("a", func(r dialog.Result) { results = append(results, r) })
		if err := ctl.Close(42); err != nil {
			t.Errorf("Close: %v", err)
		}
		if err := ctl.Close(43); err != nil {
			t.Errorf("closing a closed dialog: %v", err)
		}
	})
	app.Settle()
	if len(results) != 3 || results[2].Reason != behavior.ReasonImperative || results[2].ReturnValue != 42 {
		t.Fatalf("results = %+v", results)
	}

	veto = true
	app.Post(func() {
		if err := ctl.Open("a", func(r dialog.Result) { results = append(results, r) }); !errors.Is(err, primitive.ErrCanceled) {
			t.Errorf("canceled Open = %v", err)
		}
	})
	app.Settle()
	if ctl.IsOpen() || len(results) != 3 {
		t.Fatalf("a canceled open never reports: %+v", results)
	}
}

func TestTriggersShareOneDialogByPayload(t *testing.T) {
	ctl := dialog.NewController()
	app := rows(t, ctl, nil)
	app.Press("id:delete-b")
	if !ctl.IsOpen() || ctl.Payload() != "b" || app.Find("id:question").Text != "Delete b?" {
		t.Fatalf("trigger b: open=%v payload=%v", ctl.IsOpen(), ctl.Payload())
	}
	if !app.Find("id:delete-b").Props.Expanded || app.Find("id:delete-a").Props.Expanded {
		t.Fatal("only the trigger that opened the dialog is expanded")
	}
	app.Press("id:keep")
	if ctl.IsOpen() || !app.Find("id:delete-b").Focused {
		t.Fatal("focus returns to the trigger that opened the dialog")
	}
	app.Press("id:delete-a")
	if ctl.Payload() != "a" || app.Find("id:question").Text != "Delete a?" {
		t.Fatalf("trigger a: payload=%v", ctl.Payload())
	}
	app.Press("id:delete-a")
	if ctl.IsOpen() {
		t.Fatal("pressing the trigger that opened the dialog closes it")
	}
}
