package primitive

import "github.com/nsgo-dev/nsgo-ui/pkg/behavior"

// PopupState is what an overlay component's parts read of it to style
// themselves, each method tracked inside reactive computations: a
// component's StateOf returns it from inside its Root.
type PopupState interface {
	// Open reports whether the overlay is open.
	Open() bool
	// Phase is where its enter or exit animation is.
	Phase() behavior.MotionPhase
	// Position is where its anchored content went; the zero Position for
	// content that is not anchored, or not laid out yet.
	Position() behavior.Position
	// StackIndex is its place among the open overlays of its window, 0 for
	// the lowest, -1 while it is closed.
	StackIndex() int
	// Nested reports whether it is open inside another open overlay.
	Nested() bool
	// NestedOpen is how many overlays nested in it are open, tooltips and
	// hover cards aside.
	NestedOpen() int
	// Sheet reports whether its content is presented as a sheet.
	Sheet() bool
}
