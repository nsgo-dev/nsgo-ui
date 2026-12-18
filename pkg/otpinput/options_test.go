package otpinput_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/contract"
	"github.com/nsgo-dev/nsgo-ui/pkg/otpinput"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestGroupSeparatorAndFakeCaret(t *testing.T) {
	var slot0State func() otpinput.SlotState
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return otpinput.Root{
			Length: 4,
			View: core.View{Label: "Code", Children: []core.Node{
				core.Func(func(cx *core.Scope) core.Node {
					slot0State = otpinput.SlotStateOf(cx, 0)
					return nil
				}),
				otpinput.Group{View: core.View{TestID: "g1", Children: []core.Node{
					core.View{Children: []core.Node{
						otpinput.Slot{Index: 0, View: core.Input{TestID: "s0"}},
						otpinput.Caret{Index: 0, View: core.View{TestID: "c0", Class: "data-caret:opacity-50", Style: core.Style{Width: core.Pt(2), Height: core.Pt(16)}}},
					}},
					core.View{Children: []core.Node{
						otpinput.Slot{Index: 1, View: core.Input{TestID: "s1"}},
						otpinput.Caret{Index: 1, View: core.View{TestID: "c1", Style: core.Style{Width: core.Pt(2), Height: core.Pt(16)}}},
					}},
				}}},
				otpinput.Separator{View: core.View{TestID: "sep", Children: []core.Node{core.Text{Content: "-"}}}},
				otpinput.Group{View: core.View{TestID: "g2", Children: []core.Node{
					otpinput.Slot{Index: 2, View: core.Input{TestID: "s2"}},
					otpinput.Slot{Index: 3, View: core.Input{TestID: "s3"}},
				}}},
			}},
		}
	}, contract.Desktop)

	if app.Find("id:g1").Props.Role != core.RoleGroup || app.Find("id:g2").Props.Role != core.RoleGroup {
		t.Fatal("groups should have RoleGroup")
	}
	if !app.Find("id:sep").Props.ElementsHidden {
		t.Fatal("separator should be hidden from assistive technology")
	}
	if app.Exists("id:c0") || app.Exists("id:c1") {
		t.Fatal("fake carets should not show before focus")
	}

	app.Focus("id:s0")
	if !app.Exists("id:c0") {
		t.Fatal("focused empty slot 0 should show fake caret")
	}
	if op := app.Find("id:c0").Style.Opacity; op != 0.5 {
		t.Fatalf("fake caret opacity = %v, want 0.5", op)
	}
	var st otpinput.SlotState
	app.Post(func() { st = slot0State() })
	app.Settle()
	if !st.Focused || st.Filled || !st.HasFakeCaret {
		t.Fatalf("slot0State = %+v", st)
	}

	app.Type("id:s0", "1")
	if app.Exists("id:c0") {
		t.Fatal("filled slot 0 should hide fake caret")
	}
	if !app.Exists("id:c1") {
		t.Fatal("focused empty slot 1 should show fake caret")
	}
}

func TestOnValueCommitOnlyWhenComplete(t *testing.T) {
	var (
		changes []string
		commits []string
	)
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return otpinput.Root{
			Length: 4,
			OnValueChange: func(v string, _ *primitive.Details) {
				changes = append(changes, v)
			},
			OnValueCommit: func(v string, d *primitive.Details) {
				commits = append(commits, fmt.Sprintf("%s:%s", v, d.Reason))
			},
			View: core.View{Label: "PIN", Children: slots(4)},
		}
	}, contract.Desktop)

	app.Focus("id:s0")
	app.Type("id:s0", "1")
	app.Type("id:s1", "2")
	app.Type("id:s2", "3")
	if len(changes) != 3 || len(commits) != 0 {
		t.Fatalf("partial: changes=%v commits=%v", changes, commits)
	}
	app.Type("id:s3", "4")
	if want := []string{"1234:inputChange"}; !slices.Equal(commits, want) {
		t.Fatalf("complete commits=%v want=%v", commits, want)
	}
	// Backspace makes it incomplete -> no commit.
	app.KeyPress("id:s3", "Backspace")
	if len(commits) != 1 {
		t.Fatalf("incomplete after backspace should not commit: %v", commits)
	}
	// Paste fills all slots -> commits with paste reason.
	app.Paste("id:s0", core.PasteEvent{Text: "5678"})
	if want := []string{"1234:inputChange", "5678:paste"}; !slices.Equal(commits, want) {
		t.Fatalf("paste commits=%v want=%v", commits, want)
	}
}

func TestUndoAndRedo(t *testing.T) {
	ctl := primitive.NewStateController[string]()
	var reasons []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return otpinput.Root{
			Length:     4,
			Controller: ctl,
			OnValueChange: func(_ string, d *primitive.Details) {
				reasons = append(reasons, d.Reason.String())
			},
			View: core.View{Label: "Code", Children: slots(4)},
		}
	}, contract.Desktop)

	app.Focus("id:s0")
	app.Type("id:s0", "1")
	app.Type("id:s1", "2")
	app.Type("id:s2", "3")
	if ctl.Value() != "123" {
		t.Fatalf("value = %q", ctl.Value())
	}

	app.Key("mod+z")
	if ctl.Value() != "12" {
		t.Fatalf("after first undo = %q, want 12", ctl.Value())
	}
	app.Key("mod+z")
	if ctl.Value() != "1" {
		t.Fatalf("after second undo = %q, want 1", ctl.Value())
	}
	app.Key("mod+shift+z")
	if ctl.Value() != "12" {
		t.Fatalf("after redo = %q, want 12", ctl.Value())
	}
	if !slices.Contains(reasons, "undo") || !slices.Contains(reasons, "redo") {
		t.Fatalf("expected undo and redo reasons, got %v", reasons)
	}
}

func TestPatternPresets(t *testing.T) {
	// PatternLetters accepts letters only and does not force KeyboardNumber.
	letters := start(t, otpinput.Root{Length: 4, Pattern: otpinput.PatternLetters})
	if letters.app.Find("id:s0").Input.KeyboardType == core.KeyboardNumber {
		t.Fatal("letters pattern should not force numeric keyboard")
	}
	letters.app.Focus("id:s0")
	letters.app.Type("id:s0", "1")
	letters.app.Type("id:s0", "a")
	letters.app.Type("id:s1", "Z")
	if letters.code() != "aZ" {
		t.Fatalf("letters code = %q, want aZ", letters.code())
	}

	// PatternAlphanumeric accepts both letters and digits.
	alnum := start(t, otpinput.Root{Length: 4, Pattern: otpinput.PatternAlphanumeric})
	alnum.app.Focus("id:s0")
	alnum.app.Type("id:s0", "A")
	alnum.app.Type("id:s1", "9")
	alnum.app.Type("id:s2", "!")
	alnum.app.Type("id:s2", "b")
	if alnum.code() != "A9b" {
		t.Fatalf("alphanumeric code = %q, want A9b", alnum.code())
	}
}
