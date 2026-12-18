package behavior_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
)

func TestReasonVocabulary(t *testing.T) {
	names := map[behavior.Reason]string{
		behavior.ReasonTriggerPress:   "triggerPress",
		behavior.ReasonItemPress:      "itemPress",
		behavior.ReasonClosePress:     "closePress",
		behavior.ReasonOutsidePress:   "outsidePress",
		behavior.ReasonBackdropPress:  "backdropPress",
		behavior.ReasonEscapeKey:      "escapeKey",
		behavior.ReasonFocus:          "focus",
		behavior.ReasonFocusOut:       "focusOut",
		behavior.ReasonListNavigation: "listNavigation",
		behavior.ReasonStepKey:        "stepKey",
		behavior.ReasonDrag:           "drag",
		behavior.ReasonSwipe:          "swipe",
		behavior.ReasonBack:           "back",
		behavior.ReasonReset:          "reset",
		behavior.ReasonRestore:        "restore",
		behavior.ReasonImperative:     "imperative",
		behavior.ReasonProgrammatic:   "programmatic",
		behavior.ReasonTimeout:        "timeout",
		behavior.ReasonAnchorHidden:   "anchorHidden",
		behavior.ReasonSubmit:         "submit",
		behavior.ReasonMoveKey:        "moveKey",
		behavior.ReasonItemRemoved:    "itemRemoved",
	}
	seen := map[string]bool{}
	for r, want := range names {
		if got := r.String(); got != want {
			t.Errorf("%d.String() = %q, want %q", r, got, want)
		}
		if seen[want] {
			t.Errorf("two reasons named %q", want)
		}
		seen[want] = true
	}
	if behavior.ReasonPressOutside != behavior.ReasonOutsidePress || behavior.ReasonCancel != behavior.ReasonEscapeKey {
		t.Error("former names must stay the same reasons")
	}
	if behavior.Reason(0).String() != "" || behavior.Reason(250).String() != "" {
		t.Error("unknown reasons have no name")
	}
}

func TestNewReasonRegistersOnce(t *testing.T) {
	a := behavior.NewReason("testRowSwipe")
	b := behavior.NewReason("testRowSwipe")
	if a != b || a.String() != "testRowSwipe" {
		t.Fatalf("NewReason = %d %d %q", a, b, a.String())
	}
	if behavior.NewReason("escapeKey") != behavior.ReasonEscapeKey {
		t.Fatal("a shared name returns the shared reason")
	}
	if behavior.IsDismissal(a) {
		t.Fatal("a component's own reason is not a dismissal")
	}
}

func TestIsDismissal(t *testing.T) {
	for _, r := range []behavior.Reason{behavior.ReasonEscapeKey, behavior.ReasonOutsidePress, behavior.ReasonBackdropPress,
		behavior.ReasonFocusOut, behavior.ReasonClosePress, behavior.ReasonBack, behavior.ReasonSwipe, behavior.ReasonTimeout} {
		if !behavior.IsDismissal(r) {
			t.Errorf("%v should be a dismissal", r)
		}
	}
	for _, r := range []behavior.Reason{behavior.ReasonTriggerPress, behavior.ReasonItemPress, behavior.ReasonSelect,
		behavior.ReasonImperative, behavior.ReasonProgrammatic, behavior.ReasonListNavigation, 0} {
		if behavior.IsDismissal(r) {
			t.Errorf("%v should not be a dismissal", r)
		}
	}
}
