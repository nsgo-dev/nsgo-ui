package behavior

import "github.com/nsgo-dev/nsgo/core"

// Modality is how a popup treats the page behind it while it is open.
type Modality uint8

const (
	// ModalityDefault is the component's own default: modal for dialogs,
	// alert dialogs and drawers, none for popovers and menus.
	ModalityDefault Modality = iota
	// ModalityModal makes the page inert: an invisible layer beneath the
	// popup takes the presses, wheel turns and touches meant for it, so it
	// neither reacts nor scrolls, its shortcuts pause and the focus stays
	// in the popup.
	ModalityModal
	// ModalityTrapFocus keeps Tab and Shift+Tab inside the popup and leaves
	// the page usable: a press outside still closes the popup.
	ModalityTrapFocus
	// ModalityNone is a non-modal popup: the focus may leave it and the
	// page stays usable.
	ModalityNone
)

// String returns "default", "modal", "trapFocus" or "none".
func (m Modality) String() string {
	switch m {
	case ModalityModal:
		return "modal"
	case ModalityTrapFocus:
		return "trapFocus"
	case ModalityNone:
		return "none"
	}
	return "default"
}

// Or returns m, or def when m is ModalityDefault.
func (m Modality) Or(def Modality) Modality {
	if m == ModalityDefault {
		return def
	}
	return m
}

// Side is the side of its anchor a popup goes on. SideStart and SideEnd
// are logical: the left and the right in left-to-right layouts, mirrored in
// right-to-left ones.
type Side uint8

const (
	// SideDefault is the component's own default side.
	SideDefault Side = iota
	SideTop
	SideRight
	SideBottom
	SideLeft
	SideStart
	SideEnd
)

// String returns "top", "right", "bottom", "left", "start", "end" or
// "default".
func (s Side) String() string {
	switch s {
	case SideTop:
		return "top"
	case SideRight:
		return "right"
	case SideBottom:
		return "bottom"
	case SideLeft:
		return "left"
	case SideStart:
		return "start"
	case SideEnd:
		return "end"
	}
	return "default"
}

// Or returns s, or def when s is SideDefault.
func (s Side) Or(def Side) Side {
	if s == SideDefault {
		return def
	}
	return s
}

// Physical returns the physical side s names in a layout whose direction
// rtl gives: SideStart and SideEnd become SideLeft or SideRight.
func (s Side) Physical(rtl bool) Side {
	switch s {
	case SideStart:
		if rtl {
			return SideRight
		}
		return SideLeft
	case SideEnd:
		if rtl {
			return SideLeft
		}
		return SideRight
	}
	return s
}

// Placement returns the core.Placement of the physical side s.
func (s Side) Placement() core.Placement {
	switch s {
	case SideTop:
		return core.PlaceTop
	case SideRight:
		return core.PlaceRight
	case SideLeft:
		return core.PlaceLeft
	case SideBottom:
		return core.PlaceBottom
	}
	return core.PlaceDefault
}

// SideOf returns the Side of a core.Placement, SideDefault for
// core.PlaceDefault.
func SideOf(p core.Placement) Side {
	switch p {
	case core.PlaceTop:
		return SideTop
	case core.PlaceRight:
		return SideRight
	case core.PlaceBottom:
		return SideBottom
	case core.PlaceLeft:
		return SideLeft
	}
	return SideDefault
}

// Vertical reports whether s is SideTop or SideBottom.
func (s Side) Vertical() bool { return s == SideTop || s == SideBottom }

// Anchor is what a popup is placed against: an element, or bounds in the
// surface such as a point or a rectangle. The zero Anchor is the popup's
// trigger.
type Anchor struct {
	// Ref is the element the popup is placed against.
	Ref *core.Ref
	// Bounds, when Ref is nil, returns the surface bounds the popup is
	// placed against, again when they change; a point has a zero size.
	Bounds func() core.Bounds
}

// AnchorRef returns an Anchor at the element ref holds.
func AnchorRef(ref *core.Ref) Anchor { return Anchor{Ref: ref} }

// AnchorPoint returns an Anchor at a point in the surface, as where a
// secondary click went.
func AnchorPoint(p core.Point) Anchor {
	return Anchor{Bounds: func() core.Bounds { return core.Bounds{Origin: p} }}
}

// AnchorRect returns an Anchor at a rectangle in the surface.
func AnchorRect(b core.Bounds) Anchor {
	return Anchor{Bounds: func() core.Bounds { return b }}
}

// IsZero reports whether a is the zero Anchor, the popup's trigger.
func (a Anchor) IsZero() bool { return a.Ref == nil && a.Bounds == nil }

// Position is where an anchored popup went once laid out, what its parts
// read to style themselves: the side and alignment it took after flipping,
// the room it has, its anchor's size and the point it grows from.
type Position struct {
	// Placed is false until the popup is first laid out.
	Placed bool
	// Side is the physical side of the anchor the popup went on, the
	// opposite of the one asked for when it flipped.
	Side Side
	// Align is the alignment along that side: core.AlignStart,
	// core.AlignCenter or core.AlignEnd.
	Align core.Align
	// AvailableWidth and AvailableHeight are the room on that side inside
	// the window less the collision padding, what a list may grow to.
	AvailableWidth, AvailableHeight core.Points
	// AnchorWidth and AnchorHeight are the anchor's size, what a list
	// matches its width to.
	AnchorWidth, AnchorHeight core.Points
	// TransformOrigin is the point in the popup facing its anchor, what a
	// scale animation grows from.
	TransformOrigin core.Point
	// ArrowOffset is how far the Arrow part lies along the popup's edge
	// facing the anchor: from its left edge on the top and bottom sides,
	// from its top edge on the others.
	ArrowOffset core.Points
	// ArrowClamped reports that the arrow could not point at the anchor's
	// center without leaving the popup's edge less its arrow padding.
	ArrowClamped bool
}

// Presentation is how a popover or menu presents its content.
type Presentation uint8

const (
	// PresentPopover lays the content beside its anchor.
	PresentPopover Presentation = iota
	// PresentSheet lays the content in a sheet along the bottom of the
	// window over an inert page, which a swipe down closes.
	PresentSheet
	// PresentAuto is a sheet on small touch screens, a popover elsewhere.
	PresentAuto
)

// String returns "popover", "sheet" or "auto".
func (p Presentation) String() string {
	switch p {
	case PresentSheet:
		return "sheet"
	case PresentAuto:
		return "auto"
	}
	return "popover"
}

// SheetWidth is the window width under which PresentAuto shows a sheet on
// a touch screen.
const SheetWidth core.Points = 640

// Resolve returns PresentPopover or PresentSheet for a window width and a
// primary pointer.
func (p Presentation) Resolve(width core.Points, pointer core.Pointer) Presentation {
	if p == PresentAuto {
		if pointer == core.PointerCoarse && width > 0 && width < SheetWidth {
			return PresentSheet
		}
		return PresentPopover
	}
	return p
}

// MotionPhase is where a popup is in its enter or exit animation.
type MotionPhase uint8

const (
	// MotionIdle is a popup at rest, open or closed.
	MotionIdle MotionPhase = iota
	// MotionStarting is the first frame of an opening popup: styles for the
	// "starting-style" data state are where its enter transition starts from.
	MotionStarting
	// MotionEnding is a closing popup still shown for its exit transition,
	// styled by the "ending-style" data state.
	MotionEnding
)

// String returns "idle", "starting" or "ending".
func (m MotionPhase) String() string {
	switch m {
	case MotionStarting:
		return "starting"
	case MotionEnding:
		return "ending"
	}
	return "idle"
}
