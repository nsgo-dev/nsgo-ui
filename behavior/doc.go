// Package behavior holds NSGo's composable, scope-owned interaction primitives
// for building custom accessible controls: roving focus, moves by on-screen
// position (SpatialMove, NearestInDirection), focus kept through a rebuild
// (KeepFocus), polite and assertive announcements (Announce), focus
// recovery, typeahead, popup state, dismiss/layer stacks, disclosure, scoped keyboard
// shortcuts, 2D grid focus, input history, selection (Selection with ranges
// added to it, ToggleAll and Selectable; Lasso, a rectangle selecting what it
// touches; CellRange, rectangles of cells over a GridFocus, with CellsToText
// and TextToCells for the clipboard), numeric ranges
// (NumberRange, NumberFormat), press-and-hold repeat (Repeat), hover intent
// with one-open groups (HoverIntent, HoverGroup), the safe area toward a
// submenu (SafeArea, InSafeArea), query filtering (Filter,
// FilterItems), pagination ranges (PageRange), drag and drop (Drag,
// DragPreview, AutoScroll; Reorder for lists, rows and grids, TreeReorder
// for outlines, Transfer between lists, DragDrop for drop targets, and
// SettleDraft to show a value until the app stores it), direct
// manipulation (Move, Swipe, MoveItems on a board or canvas, Resize by
// edges and corners, SwipeActions behind rows, Hold for long presses, Area
// for a value on two axes, Spans for ranges on tracks with StackSpans and
// IsSpanFree, Preview for an option tried before it is chosen), enter and
// exit motion
// (Presence, Panel), gesture math (VelocityTracker, ProjectDistance,
// SolveSpring, RubberBand, SectorOf), and lists: options with groups,
// separators, filtering and real or virtual focus (Listbox, ListRows),
// virtualized rows on core.List (Virtualizer), a view that follows its end
// (StickToBottom), a wheel picker (ScrollPicker), text edited in place
// (InlineEdit) and tree data (TreeCollection, TreeFromPaths,
// VisibleTreeRows, TreeCheckedStates, ToggleTreeChecked); the platform
// (PointerKindOf, KeyboardInset, AvoidKeyboard) and canvases: a frame
// that pans and zooms (Viewport), ports connected by pointer or keyboard
// (Connect) and snapshots undone and redone (UndoStack).
//
// Every primitive binds its reactive effects, timers and cleanups to the
// *core.Scope passed to its constructor and imports only core and the value
// packages; NumberRange, NumberFormat, FilterItems, ListRows, PageRange,
// the tree data, StackSpans, IsSpanFree and the gesture math are plain
// functions of their inputs
// (VelocityTracker a plain value), the first four built on value/number
// and value/text.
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
