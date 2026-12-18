package behavior_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

func TestSidePhysicalAndPlacement(t *testing.T) {
	cases := []struct {
		side behavior.Side
		rtl  bool
		want behavior.Side
	}{
		{behavior.SideStart, false, behavior.SideLeft},
		{behavior.SideStart, true, behavior.SideRight},
		{behavior.SideEnd, false, behavior.SideRight},
		{behavior.SideEnd, true, behavior.SideLeft},
		{behavior.SideTop, true, behavior.SideTop},
	}
	for _, c := range cases {
		if got := c.side.Physical(c.rtl); got != c.want {
			t.Errorf("%v.Physical(%v) = %v, want %v", c.side, c.rtl, got, c.want)
		}
	}
	for _, s := range []behavior.Side{behavior.SideTop, behavior.SideRight, behavior.SideBottom, behavior.SideLeft} {
		if got := behavior.SideOf(s.Placement()); got != s {
			t.Errorf("SideOf(%v.Placement()) = %v", s, got)
		}
	}
	if behavior.SideDefault.Or(behavior.SideTop) != behavior.SideTop || behavior.SideLeft.Or(behavior.SideTop) != behavior.SideLeft {
		t.Error("Side.Or")
	}
}

func TestPresentationResolve(t *testing.T) {
	if behavior.PresentAuto.Resolve(390, core.PointerCoarse) != behavior.PresentSheet {
		t.Error("Auto on a phone is not a sheet")
	}
	if behavior.PresentAuto.Resolve(390, core.PointerFine) != behavior.PresentPopover || behavior.PresentAuto.Resolve(1024, core.PointerCoarse) != behavior.PresentPopover {
		t.Error("Auto is a sheet on a desktop or a large touch screen")
	}
	if behavior.PresentSheet.Resolve(1024, core.PointerFine) != behavior.PresentSheet {
		t.Error("Sheet resolved to a popover")
	}
}

func TestModalityAndAnchor(t *testing.T) {
	if behavior.ModalityDefault.Or(behavior.ModalityModal) != behavior.ModalityModal || behavior.ModalityTrapFocus.Or(behavior.ModalityModal) != behavior.ModalityTrapFocus {
		t.Error("Modality.Or")
	}
	if !(behavior.Anchor{}).IsZero() || behavior.AnchorPoint(core.Point{X: 1}).IsZero() {
		t.Error("Anchor.IsZero")
	}
	if b := behavior.AnchorRect(core.Bounds{Size: core.Size{Width: 4}}).Bounds(); b.Size.Width != 4 {
		t.Errorf("AnchorRect bounds = %+v", b)
	}
	if !behavior.IsDismissal(behavior.ReasonAnchorHidden) {
		t.Error("anchorHidden is not a dismissal")
	}
}
