package primitive

import "github.com/nsgo-dev/nsgo-ui/pkg/behavior"

// Orientation is the direction a component lays out its items and moves focus
// along with arrow keys.
type Orientation uint8

const (
	// Horizontal moves on Left and Right, mirrored in RTL layouts.
	Horizontal Orientation = iota
	// Vertical moves on Up and Down.
	Vertical
)

// Axis returns the behavior.Axis a RovingFocus group uses for o.
func (o Orientation) Axis() behavior.Axis {
	if o == Vertical {
		return behavior.AxisVertical
	}
	return behavior.AxisHorizontal
}

func (o Orientation) String() string {
	if o == Vertical {
		return "vertical"
	}
	return "horizontal"
}
