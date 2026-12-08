package behavior

import "github.com/nsgo-dev/nsgo/core"

// DragPreview floats a copy of what a Drag drags under the pointer: it
// starts over the dragged view's box and moves with the pointer, above
// everything else. The copy is hidden from assistive technology, which
// hears the drag through announcements instead, and lets the pointer
// through to what is under it. Render it once, anywhere under the Drag's
// owner; it shows only while the Drag drags.
type DragPreview struct {
	// Drag is the drag it follows; Reorder, TreeReorder, Transfer and
	// DragDrop hand theirs out with Drag().
	Drag *Drag
	// Content draws the copy; it runs as each drag starts, so it can read
	// what is dragged (Drag.Tag, Reorder.Dragging).
	Content func(cx *core.Scope) core.Node
	// Style is the floating box's, which is sized as the dragged view
	// unless Style sets a Width or Height.
	Style  core.Style
	TestID string
}

// Render implements core.Node.
func (p DragPreview) Render(cx *core.Scope) core.Node {
	if p.Drag == nil || p.Content == nil {
		return nil
	}
	d := p.Drag
	return core.Show{
		When: d.Dragging,
		Then: func(cx *core.Scope) core.Node {
			box := d.Origin()
			rtl := cx.Env().RTL
			return core.Overlay{
				TestID:        p.TestID,
				PointerEvents: core.PointerEventsNone,
				StyleFunc: func() core.Style {
					off := d.Offset()
					s := core.Style{Position: core.Absolute, Top: core.Pt(box.Origin.Y + off.Y)}
					x := box.Origin.X + off.X
					if rtl() {
						// Left and Right swap right to left: Right is the
						// physical left edge there.
						s.Right = core.Pt(x)
					} else {
						s.Left = core.Pt(x)
					}
					if p.Style.Width == (core.Length{}) {
						s.Width = core.Pt(box.Size.Width)
					}
					if p.Style.Height == (core.Length{}) {
						s.Height = core.Pt(box.Size.Height)
					}
					return p.Style.Merge(s)
				},
				Children: []core.Node{core.View{
					AccessibilityElementsHidden: func() bool { return true },
					Style:                       core.Style{FlexGrow: 1},
					Children:                    []core.Node{p.Content(cx)},
				}},
			}
		},
	}
}
