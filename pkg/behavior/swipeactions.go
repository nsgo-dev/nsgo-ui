package behavior

import (
	"slices"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const defaultFullSwipe = 0.6

// SwipeSide is the side of a row whose actions a SwipeActions reveals:
// Start is the left in left-to-right layouts and the right in
// right-to-left ones, End the other.
type SwipeSide uint8

const (
	SwipeStart SwipeSide = iota + 1
	SwipeEnd
)

func (s SwipeSide) String() string {
	switch s {
	case SwipeStart:
		return "start"
	case SwipeEnd:
		return "end"
	}
	return ""
}

// SwipeOpen is the row of a SwipeActions showing its actions, and which.
type SwipeOpen[K comparable] struct {
	Key  K
	Side SwipeSide
}

// SwipeActionsOptions configures a SwipeActions.
type SwipeActionsOptions[K comparable] struct {
	// Value makes the open row controlled: nil when every row is closed.
	// OnChange must store it.
	Value func() *SwipeOpen[K]
	// OnChange runs as a row opens or closes (nil), for ReasonSwipe,
	// ReasonKeyboard (the arrows), ReasonEscapeKey, ReasonFocusOut,
	// ReasonItemPress (an action pressed) or ReasonImperative.
	OnChange func(open *SwipeOpen[K], reason Reason)
	// FullSwipe is the part of a row's width past which a release runs
	// OnFullSwipe; 0.6 when zero.
	FullSwipe float64
	// OnFullSwipe runs the first action of side of the row key for a
	// swipe released past FullSwipe, and reports whether it ran: the row
	// then closes, else it opens. Without it a long swipe opens the row.
	OnFullSwipe func(key K, side SwipeSide) bool
	// Disabled keeps a row from swiping and opening.
	Disabled func(key K) bool
	// Threshold is how far a finger moves sideways before a swipe starts;
	// the platform's pan slop (10 points) when zero. A vertical move first
	// is left to the scroll view.
	Threshold core.Points
}

type swipeRow struct {
	row     *core.Ref
	actions [3]*core.Ref
	buttons [3][]*core.Ref
}

type swipeDrag[K comparable] struct {
	key     K
	base    core.Points
	began   time.Time
	tracker *VelocityTracker
	last    core.Points
}

// SwipeActions reveals the actions behind the rows of a list, as mail
// apps archive or delete one: a finger swiping a row sideways moves its
// content, uncovering the actions of the side it leaves (start actions by
// a swipe toward the end, mirrored in RTL), and a release past half their
// width, or a flick, keeps them open. Past FullSwipe a release runs
// OnFullSwipe. One row is open at a time. On a focused row Left and Right
// (mirrored in RTL) open the side they uncover and focus its first action;
// Escape closes the row and gives the focus back to it, and the focus
// leaving the row closes it. Screen readers get a "show" action per side.
//
// Bind the row with BindRow, its content with BindContent (moved by
// Offset), each side's actions with BindActions (hidden while closed, its
// width read from layout) and each action button with BindAction.
type SwipeActions[K comparable] struct {
	cx     *core.Scope
	opts   SwipeActionsOptions[K]
	own    *core.Signal[*SwipeOpen[K]]
	drag   *core.Signal[*swipeDrag[K]]
	offset *core.Signal[core.Points]
	rows   map[K]*swipeRow
}

// NewSwipeActions creates a SwipeActions owned by cx.
func NewSwipeActions[K comparable](cx *core.Scope, opts SwipeActionsOptions[K]) *SwipeActions[K] {
	if opts.FullSwipe <= 0 {
		opts.FullSwipe = defaultFullSwipe
	}
	s := &SwipeActions[K]{
		cx:     cx,
		opts:   opts,
		drag:   core.NewSignal[*swipeDrag[K]](cx, nil),
		offset: core.NewSignal(cx, core.Points(0)),
		rows:   map[K]*swipeRow{},
	}
	if opts.Value == nil {
		s.own = core.NewSignalFunc[*SwipeOpen[K]](cx, nil, equalOpen[K])
	}
	return s
}

func equalOpen[K comparable](a, b *SwipeOpen[K]) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// Open returns the open row and its side, and whether one is. Tracked.
func (s *SwipeActions[K]) Open() (K, SwipeSide, bool) {
	if o := s.value(); o != nil {
		return o.Key, o.Side, true
	}
	var zero K
	return zero, 0, false
}

// IsOpen reports whether key's row shows its actions. Tracked.
func (s *SwipeActions[K]) IsOpen(key K) bool {
	o := s.value()
	return o != nil && o.Key == key
}

// Swiping reports whether a finger is swiping key's row. Tracked.
func (s *SwipeActions[K]) Swiping(key K) bool {
	d := s.drag.Get()
	return d != nil && d.key == key
}

// Offset returns how far key's content is moved, in points, positive to
// the right: by the finger while swiping, by its open actions' width
// while open, else 0. Tracked.
func (s *SwipeActions[K]) Offset(key K) core.Points {
	if d := s.drag.Get(); d != nil && d.key == key {
		return s.offset.Get()
	}
	if o := s.value(); o != nil && o.Key == key {
		return s.sign(o.Side) * s.width(key, o.Side)
	}
	return 0
}

// Full reports whether releasing the swipe of key's row now would run
// OnFullSwipe. Tracked.
func (s *SwipeActions[K]) Full(key K) bool {
	d := s.drag.Get()
	if d == nil || d.key != key || s.opts.OnFullSwipe == nil {
		return false
	}
	off := s.offset.Get()
	return s.full(key, off)
}

// Show opens key's row on side, closing any other, for ReasonImperative,
// and with focus moves the focus to its first action. It reports whether
// the row opened.
func (s *SwipeActions[K]) Show(key K, side SwipeSide, focus bool) bool {
	return s.show(key, side, focus, ReasonImperative)
}

// Close closes the open row, for ReasonImperative, and with focus gives
// the focus back to it. It reports whether a row was open.
func (s *SwipeActions[K]) Close(focus bool) bool { return s.close(focus, ReasonImperative) }

func (s *SwipeActions[K]) value() *SwipeOpen[K] {
	if s.own != nil {
		return s.own.Get()
	}
	return s.opts.Value()
}

func (s *SwipeActions[K]) set(o *SwipeOpen[K], reason Reason) {
	if equalOpen(core.Untracked(s.cx, s.value), o) {
		return
	}
	if s.own != nil {
		s.own.Set(o)
	}
	if s.opts.OnChange != nil {
		s.opts.OnChange(o, reason)
	}
}

func (s *SwipeActions[K]) show(key K, side SwipeSide, focus bool, reason Reason) bool {
	if s.disabled(key) || s.width(key, side) <= 0 && !s.hasActions(key, side) {
		return false
	}
	s.set(&SwipeOpen[K]{Key: key, Side: side}, reason)
	if focus {
		if r := s.rows[key]; r != nil {
			buttons := slices.Clone(r.buttons[side])
			s.cx.Post(func() {
				if first := firstRef(buttons); first != nil {
					first.Focus()
				}
			})
		}
	}
	return true
}

func (s *SwipeActions[K]) close(focus bool, reason Reason) bool {
	o := core.Untracked(s.cx, s.value)
	if o == nil {
		return false
	}
	s.set(nil, reason)
	if focus {
		if r := s.rows[o.Key]; r != nil && r.row != nil {
			r.row.Focus()
		}
	}
	return true
}

// firstRef returns the ref of refs that comes first in the tree.
func firstRef(refs []*core.Ref) *core.Ref {
	var first *core.Ref
	for _, r := range refs {
		if first == nil || r.Before(first) {
			first = r
		}
	}
	return first
}

func (s *SwipeActions[K]) disabled(key K) bool {
	return s.opts.Disabled != nil && s.opts.Disabled(key)
}

func (s *SwipeActions[K]) row(cx *core.Scope, key K) *swipeRow {
	r := s.rows[key]
	if r == nil {
		r = &swipeRow{}
		s.rows[key] = r
		cx.Cleanup(func() {
			if s.rows[key] == r {
				delete(s.rows, key)
			}
		})
	}
	return r
}

func (s *SwipeActions[K]) rtl() bool { return core.Untracked(s.cx, s.cx.Env().RTL) }

// sign is the direction, positive to the right, the content moves to show
// side.
func (s *SwipeActions[K]) sign(side SwipeSide) core.Points {
	right := side == SwipeStart
	if s.rtl() {
		right = !right
	}
	if right {
		return 1
	}
	return -1
}

// sideOf is the side an offset shows.
func (s *SwipeActions[K]) sideOf(off core.Points) SwipeSide {
	if off == 0 {
		return 0
	}
	if (off > 0) != s.rtl() {
		return SwipeStart
	}
	return SwipeEnd
}

func (s *SwipeActions[K]) hasActions(key K, side SwipeSide) bool {
	r := s.rows[key]
	return r != nil && side > 0 && (r.actions[side] != nil || len(r.buttons[side]) > 0)
}

// width is the laid-out width of key's actions on side.
func (s *SwipeActions[K]) width(key K, side SwipeSide) core.Points {
	r := s.rows[key]
	if r == nil || side == 0 || r.actions[side] == nil {
		return 0
	}
	b, ok := r.actions[side].Bounds()
	if !ok {
		return 0
	}
	return b.Size.Width
}

func (s *SwipeActions[K]) rowWidth(key K) core.Points {
	if r := s.rows[key]; r != nil && r.row != nil {
		if b, ok := r.row.Bounds(); ok {
			return b.Size.Width
		}
	}
	return 0
}

func (s *SwipeActions[K]) full(key K, off core.Points) bool {
	w := s.rowWidth(key)
	return s.opts.OnFullSwipe != nil && w > 0 && s.width(key, s.sideOf(off)) > 0 &&
		float64(abs(off)) >= s.opts.FullSwipe*float64(w)
}

// follow is where the content goes for a finger at raw: free up to the
// actions' width, on to a full swipe when there is one, else held back
// by a rubber band.
func (s *SwipeActions[K]) follow(key K, raw core.Points) core.Points {
	w := s.width(key, s.sideOf(raw))
	row := s.rowWidth(key)
	if w > 0 && s.opts.OnFullSwipe != nil {
		return clampPoints(raw, -row, row)
	}
	past := abs(raw) - w
	if past <= 0 {
		return raw
	}
	out := w + RubberBand(past, max(row, 1))
	if raw < 0 {
		out = -out
	}
	return out
}

// BindRow makes v the row key: a finger swiping it sideways reveals its
// actions, and the arrow keys while it has the focus. v becomes a focus
// stop unless it sets Focusable. Other handlers of v still run.
func (s *SwipeActions[K]) BindRow(cx *core.Scope, v core.View, key K) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	s.row(cx, key).row = v.Ref
	if v.Focusable == nil {
		v.Focusable = func() bool { return !s.disabled(key) }
	}
	if v.PanActivation == (core.PanActivation{}) {
		t := s.opts.Threshold
		if t <= 0 {
			t = core.DefaultPanSlop
		}
		v.PanActivation = core.PanActivation{ActiveOffsetX: t, FailOffsetY: t}
	}
	pan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		s.pan(key, ev)
		if pan != nil {
			pan(ev)
		}
	}
	keyDown := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if s.key(key, ev) {
			return true
		}
		return keyDown != nil && keyDown(ev)
	}
	blur := v.OnBlur
	v.OnBlur = func() {
		s.blurred(key)
		if blur != nil {
			blur()
		}
	}
	if v.AccessibilityActionsFunc == nil && v.AccessibilityActions == nil {
		v.AccessibilityActionsFunc = func() []core.AccessibilityAction {
			var out []core.AccessibilityAction
			if s.hasActions(key, SwipeStart) {
				out = append(out, core.AccessibilityAction{Name: "showStartActions", Label: "Show start actions"})
			}
			if s.hasActions(key, SwipeEnd) {
				out = append(out, core.AccessibilityAction{Name: "showEndActions", Label: "Show end actions"})
			}
			return out
		}
	}
	action := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		switch name {
		case "showStartActions":
			s.show(key, SwipeStart, true, ReasonImperative)
		case "showEndActions":
			s.show(key, SwipeEnd, true, ReasonImperative)
		}
		if action != nil {
			action(name)
		}
	}
	return v
}

// BindContent makes v the content of key's row, which moves by Offset
// and shows the "swiping", "open" and "full" data states.
func (s *SwipeActions[K]) BindContent(v core.View, key K) core.View {
	style := v.StyleFunc
	v.StyleFunc = func() core.Style {
		var st core.Style
		if style != nil {
			st = style()
		}
		st.Transform.TranslateX = s.Offset(key)
		return st
	}
	v.PartStates = withData(v.PartStates, dataWhen(
		"swiping", func() bool { return s.Swiping(key) },
		"open", func() bool { return s.IsOpen(key) },
		"full", func() bool { return s.Full(key) },
	))
	return v
}

// BindActions makes v the actions of side of key's row: its width is how
// far the row opens, and it is hidden, to the pointer and screen readers
// too, while that side is not showing.
func (s *SwipeActions[K]) BindActions(cx *core.Scope, v core.View, key K, side SwipeSide) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	s.row(cx, key).actions[side] = v.Ref
	style := v.StyleFunc
	v.StyleFunc = func() core.Style {
		var st core.Style
		if style != nil {
			st = style()
		}
		if s.sideOf(s.Offset(key)) != side {
			st.Visibility = core.VisibilityHidden
		}
		return st
	}
	return v
}

// BindAction makes v an action button of side of key's row: the first
// one takes the focus as the keys open the row, Escape closes the row and
// gives the focus back to it, and a press closes the row after v's own
// OnPress.
func (s *SwipeActions[K]) BindAction(cx *core.Scope, v core.View, key K, side SwipeSide) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	r := s.row(cx, key)
	ref := v.Ref
	r.buttons[side] = append(r.buttons[side], ref)
	cx.Cleanup(func() {
		r.buttons[side] = slices.DeleteFunc(r.buttons[side], func(x *core.Ref) bool { return x == ref })
	})
	press := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if press != nil {
			press(ev)
		}
		if s.IsOpen(key) {
			s.close(ev.Keyboard, ReasonItemPress)
		}
	}
	keyDown := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if ev.Key == "escape" && s.close(true, ReasonEscapeKey) {
			return true
		}
		return keyDown != nil && keyDown(ev)
	}
	blur := v.OnBlur
	v.OnBlur = func() {
		s.blurred(key)
		if blur != nil {
			blur()
		}
	}
	return v
}

// blurred closes key's row once the focus is outside it and its actions.
func (s *SwipeActions[K]) blurred(key K) {
	s.cx.Post(func() {
		if !core.Untracked(s.cx, func() bool { return s.IsOpen(key) }) || core.FocusedRef(s.cx) == nil {
			return
		}
		r := s.rows[key]
		if r == nil {
			return
		}
		if r.row != nil && r.row.HoldsFocus() {
			return
		}
		for _, side := range []SwipeSide{SwipeStart, SwipeEnd} {
			if a := r.actions[side]; a != nil && a.HoldsFocus() {
				return
			}
			for _, b := range r.buttons[side] {
				if b.HoldsFocus() {
					return
				}
			}
		}
		s.close(false, ReasonFocusOut)
	})
}

func (s *SwipeActions[K]) key(key K, ev core.KeyEvent) bool {
	m := ev.Modifiers
	if m.Shift || m.Control || m.Alt || m.Platform {
		return false
	}
	switch ev.Key {
	case "escape":
		return s.IsOpen(key) && s.close(true, ReasonEscapeKey)
	case "left", "right":
		// Left moves the content left, uncovering the actions on the right.
		side := s.sideOf(-1)
		if ev.Key == "right" {
			side = s.sideOf(1)
		}
		if !s.hasActions(key, side) {
			return false
		}
		return s.show(key, side, true, ReasonKeyboard)
	}
	return false
}

func (s *SwipeActions[K]) pan(key K, ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if s.disabled(key) || s.drag.GetUntracked() != nil {
			return
		}
		base := core.Untracked(s.cx, func() core.Points { return s.Offset(key) })
		if o := core.Untracked(s.cx, s.value); o != nil && o.Key != key {
			s.set(nil, ReasonSwipe)
		}
		d := &swipeDrag[K]{key: key, base: base, began: s.cx.Now(), tracker: NewVelocityTracker(VelocityTrackerOptions{})}
		d.tracker.Add(0, core.Point{X: ev.Translation.X})
		d.last = ev.Translation.X
		s.offset.Set(s.follow(key, base+ev.Translation.X))
		s.drag.Set(d)
	case core.GestureChanged:
		d := s.drag.GetUntracked()
		if d == nil || d.key != key {
			return
		}
		if ev.Translation.X != d.last {
			d.tracker.Add(s.cx.Now().Sub(d.began), core.Point{X: ev.Translation.X})
			d.last = ev.Translation.X
		}
		s.offset.Set(s.follow(key, d.base+ev.Translation.X))
	case core.GestureEnded:
		d := s.drag.GetUntracked()
		if d == nil || d.key != key {
			return
		}
		if ev.Translation.X != d.last {
			d.tracker.Add(s.cx.Now().Sub(d.began), core.Point{X: ev.Translation.X})
		}
		off := s.follow(key, d.base+ev.Translation.X)
		v := d.tracker.Velocity(s.cx.Now().Sub(d.began))
		s.offset.Set(0)
		s.drag.Set(nil)
		s.release(key, off, v.X)
	case core.GestureCancelled:
		if d := s.drag.GetUntracked(); d != nil && d.key == key {
			s.offset.Set(0)
			s.drag.Set(nil)
		}
	}
}

// release settles a swipe let go at off moving at velocity.
func (s *SwipeActions[K]) release(key K, off, velocity core.Points) {
	if s.full(key, off) {
		side := s.sideOf(off)
		if s.opts.OnFullSwipe(key, side) {
			s.set(nil, ReasonSwipe)
		} else {
			s.set(&SwipeOpen[K]{Key: key, Side: side}, ReasonSwipe)
		}
		return
	}
	projected := off + ProjectDistance(velocity, DecelerationNormal)
	side := s.sideOf(off)
	if w := s.width(key, side); w > 0 && s.sideOf(projected) == side && abs(projected) >= w/2 {
		s.set(&SwipeOpen[K]{Key: key, Side: side}, ReasonSwipe)
		return
	}
	s.set(nil, ReasonSwipe)
}
