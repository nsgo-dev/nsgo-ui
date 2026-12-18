// Package separator is a headless, unstyled divider between groups of
// content.
//
//	separator.Root{View: core.View{Style: ...}}
//	separator.Root{Orientation: primitive.Vertical, Decorative: true, View: ...}
//
// A Root never takes focus, shows its slot as data-slot "separator" and its
// orientation as the data state "orientation=horizontal" or
// "orientation=vertical", which [&[data-orientation=vertical]]: classes
// style. A Decorative
// separator only draws a line: it and its subtree are hidden from assistive
// technology. Separators do not register an agent component, so agents never
// see them.
package separator

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Root is the separator element. Its View is the line the caller styles;
// View.Label names a semantic separator for assistive technology.
type Root struct {
	View core.View
	// Orientation is the direction the line runs: Horizontal separates
	// stacked content, Vertical content side by side.
	Orientation primitive.Orientation
	// Decorative hides the separator from assistive technology, for a line
	// that only draws.
	Decorative bool
}

// Render implements core.Node.
func (s Root) Render(*core.Scope) core.Node {
	data := []string{primitive.DataValue(primitive.DataOrientation, s.Orientation.String())}
	p := primitive.Part{
		Slot:       primitive.Slot("separator", ""),
		NoFocus:    true,
		PartStates: func() core.PartStates { return core.PartStates{Data: data} },
	}
	v := s.View
	if s.Decorative {
		v.Label, v.LabelFunc, v.LabelledBy = "", nil, nil
		v.ImportantForAccessibility = core.ImportantNoHideDescendants
		p.Hidden = func() bool { return true }
	}
	return p.Bind(v)
}
