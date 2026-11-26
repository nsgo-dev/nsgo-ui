// Package behavior holds NSGo's composable, scope-owned interaction primitives
// for building custom accessible controls: roving focus, focus recovery,
// typeahead, popup state, dismiss/layer stacks, disclosure, scoped keyboard
// shortcuts, 2D grid focus, input history and selection.
//
// Every primitive binds its reactive effects and cleanups to the *core.Scope
// passed to its constructor and imports only core.
package behavior

// Axis is the direction along which a roving focus group or control moves.
type Axis uint8

const (
	// AxisBoth moves on horizontal and vertical arrow keys.
	AxisBoth Axis = iota
	// AxisHorizontal moves on Left and Right arrow keys (mirrored in RTL).
	AxisHorizontal
	// AxisVertical moves on Up and Down arrow keys.
	AxisVertical
)
