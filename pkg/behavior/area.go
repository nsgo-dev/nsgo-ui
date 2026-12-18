package behavior

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-ui/pkg/value/number"
	"github.com/nsgo-dev/nsgo/core"
)

// ReasonTrackPress is a press on a control's track or surface setting its
// value to the place pressed, as on an Area.
var ReasonTrackPress = NewReason("trackPress")

// AreaValue is a value on two axes.
type AreaValue struct{ X, Y float64 }

// AreaOptions configures an Area.
type AreaOptions struct {
	// Value makes the value controlled; OnChange must store it.
	Value func() AreaValue
	// Default is the initial value when Value is nil.
	Default AreaValue
	// OnChange runs for each change, through a gesture too, for
	// ReasonTrackPress, ReasonDrag, ReasonStepKey, ReasonIncrementPress,
	// ReasonDecrementPress or ReasonImperative.
	OnChange func(v AreaValue, reason Reason)
	// OnCommit runs once a press or a drag ends and after each key, with
	// the value it left; not for Set.
	OnCommit func(v AreaValue, reason Reason)
	// X and Y are the axes' ranges, steps and snap points; 0 to 1 by 0.01
	// when nil.
	X, Y func() number.Range
	// XLabel and YLabel name the axes in the value text; "X" and "Y" when
	// empty.
	XLabel, YLabel string
	// ValueText is what screen readers read for the value; each axis's
	// label and percent when nil.
	ValueText func(AreaValue) string
	// Disabled refuses input and takes the thumb out of the Tab order.
	Disabled func() bool
}

var defaultAreaAxis = number.Range{Min: 0, Max: 1, Step: 0.01}

// Area is a value on two axes picked on a surface, as a color's
// saturation and brightness or a pan's position: x grows along the text
// direction (right to left in RTL) and y from bottom to top. A press on
// the surface sets the value there and a drag follows it, committed as
// it ends; on the focused thumb the arrow keys step it (Shift a large
// step, Alt a small one), Page Up and Page Down step y by a large step,
// and Home and End take x to its ends, each committed. Bind the surface
// with BindSurface and the thumb, placed at ThumbAt, with BindThumb.
type Area struct {
	cx      *core.Scope
	opts    AreaOptions
	own     *core.Signal[AreaValue]
	surface *core.Ref
	thumb   *core.Ref
	start   AreaValue
	active  *core.Signal[bool]
}

// NewArea creates an Area owned by cx.
func NewArea(cx *core.Scope, opts AreaOptions) *Area {
	if opts.XLabel == "" {
		opts.XLabel = "X"
	}
	if opts.YLabel == "" {
		opts.YLabel = "Y"
	}
	a := &Area{cx: cx, opts: opts, surface: new(core.Ref), active: core.NewSignal(cx, false)}
	if opts.Value == nil {
		a.own = core.NewSignal(cx, opts.Default)
	}
	return a
}

func (a *Area) axes() (x, y number.Range) {
	x, y = defaultAreaAxis, defaultAreaAxis
	if a.opts.X != nil {
		x = a.opts.X()
	}
	if a.opts.Y != nil {
		y = a.opts.Y()
	}
	return x, y
}

// Value returns the value. Tracked.
func (a *Area) Value() AreaValue {
	if a.own != nil {
		return a.own.Get()
	}
	return a.opts.Value()
}

// Dragging reports whether a pointer is dragging on the surface. Tracked.
func (a *Area) Dragging() bool { return a.active.Get() }

// Fractions returns where the value lies on each axis, from 0 at the
// minimum to 1 at the maximum. Tracked.
func (a *Area) Fractions() (x, y float64) {
	v := a.Value()
	rx, ry := a.axes()
	return fraction(v.X, rx), fraction(v.Y, ry)
}

// ThumbAt returns where to place the thumb's middle, as fractions of the
// surface's width from its left and of its height from its top: x
// mirrored in RTL, y from the bottom. Tracked.
func (a *Area) ThumbAt() (left, top float64) {
	x, y := a.Fractions()
	if a.cx.Env().RTL() {
		x = 1 - x
	}
	return x, 1 - y
}

// ValueText returns the text screen readers read for the value. Tracked.
func (a *Area) ValueText() string {
	v := a.Value()
	if a.opts.ValueText != nil {
		return a.opts.ValueText(v)
	}
	x, y := a.Fractions()
	return fmt.Sprintf("%s %d%%, %s %d%%", a.opts.XLabel, int(math.Round(x*100)), a.opts.YLabel, int(math.Round(y*100)))
}

// Set changes the value to v, snapped and clamped, for reason
// (ReasonImperative when zero), even while Disabled, without OnCommit. It
// reports whether the value changed.
func (a *Area) Set(v AreaValue, reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	return a.change(v, reason)
}

func fraction(v float64, r number.Range) float64 {
	lo, hi := r.Bounds()
	return number.FractionOf(number.Clamp(v, lo, hi), lo, hi, number.Scale{})
}

// snap puts v on its range's grid, within its bounds.
func snapAxis(v float64, r number.Range) float64 {
	lo, hi := r.Bounds()
	return number.ScrubTo(number.Clamp(v, lo, hi), r, number.ScrubOptions{}).Committed()
}

func (a *Area) change(v AreaValue, reason Reason) bool {
	rx, ry := a.axes()
	v = AreaValue{X: snapAxis(v.X, rx), Y: snapAxis(v.Y, ry)}
	if v == core.Untracked(a.cx, a.Value) {
		return false
	}
	if a.own != nil {
		a.own.Set(v)
	}
	if a.opts.OnChange != nil {
		a.opts.OnChange(v, reason)
	}
	return true
}

func (a *Area) commit(reason Reason) {
	if a.opts.OnCommit != nil {
		a.opts.OnCommit(core.Untracked(a.cx, a.Value), reason)
	}
}

func (a *Area) disabled() bool {
	return a.opts.Disabled != nil && core.Untracked(a.cx, a.opts.Disabled)
}

// at returns the value at p, a point in the surface.
func (a *Area) at(p core.Point) (AreaValue, bool) {
	b, ok := a.surface.Bounds()
	if !ok || b.Size.Width <= 0 || b.Size.Height <= 0 {
		return AreaValue{}, false
	}
	fx := math.Max(0, math.Min(1, float64(p.X/b.Size.Width)))
	fy := 1 - math.Max(0, math.Min(1, float64(p.Y/b.Size.Height)))
	if core.Untracked(a.cx, a.cx.Env().RTL) {
		fx = 1 - fx
	}
	rx, ry := a.axes()
	return AreaValue{X: valueAt(fx, rx), Y: valueAt(fy, ry)}, true
}

func valueAt(f float64, r number.Range) float64 {
	lo, hi := r.Bounds()
	if math.IsInf(lo, 0) || math.IsInf(hi, 0) {
		return lo
	}
	return number.ValueAt(f, lo, hi, number.Scale{})
}

// BindSurface makes v the surface: a press sets the value where it lands,
// and a drag follows the pointer, committing as it ends. It keeps v's Ref
// and handlers.
func (a *Area) BindSurface(v core.View) core.View {
	if v.Ref != nil {
		a.surface = v.Ref
	}
	v.Ref = a.surface
	if v.Focusable == nil {
		v.NoFocus = true
	}
	if v.PanActivation == (core.PanActivation{}) {
		v.PanActivation = core.PanActivation{ActiveOffsetX: 1, ActiveOffsetY: 1}
	}
	press := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if !ev.Keyboard && !a.disabled() {
			if p, ok := a.at(ev.Position); ok {
				a.focusThumb()
				a.change(p, ReasonTrackPress)
				a.commit(ReasonTrackPress)
			}
		}
		if press != nil {
			press(ev)
		}
	}
	pan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		a.pan(ev)
		if pan != nil {
			pan(ev)
		}
	}
	return v
}

func (a *Area) focusThumb() {
	if a.thumb != nil && !a.thumb.HoldsFocus() {
		a.thumb.Focus()
	}
}

func (a *Area) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan:
		if a.disabled() || a.active.GetUntracked() {
			return
		}
		a.start = core.Untracked(a.cx, a.Value)
		a.active.Set(true)
		a.focusThumb()
		if p, ok := a.at(ev.Position); ok {
			a.change(p, ReasonDrag)
		}
	case core.GestureChanged, core.GestureEnded:
		if !a.active.GetUntracked() {
			return
		}
		if p, ok := a.at(ev.Position); ok {
			a.change(p, ReasonDrag)
		}
		if ev.Phase == core.GestureEnded {
			a.active.Set(false)
			a.commit(ReasonDrag)
		}
	case core.GestureCancelled:
		if a.active.GetUntracked() {
			a.active.Set(false)
			a.change(a.start, ReasonDrag)
		}
	}
}

// BindThumb makes v the thumb: the focus stop the keys step, an
// adjustable element whose value is ValueText, with increment and
// decrement actions stepping x. It keeps v's handlers.
func (a *Area) BindThumb(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	a.thumb = v.Ref
	if v.Role == core.RoleNone {
		v.Role = core.RoleAdjustable
	}
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue { return core.AccessibilityValue{Text: a.ValueText()} }
	}
	if v.AccessibilityActions == nil && v.AccessibilityActionsFunc == nil {
		v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	}
	if v.Focusable == nil {
		v.Focusable = func() bool { return a.opts.Disabled == nil || !a.opts.Disabled() }
	}
	disabled := v.Disabled
	if disabled == nil && a.opts.Disabled != nil {
		v.Disabled = a.opts.Disabled
	}
	action := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		if !a.disabled() {
			rx, _ := a.axes()
			cur := core.Untracked(a.cx, a.Value)
			switch name {
			case core.ActionIncrement:
				a.change(AreaValue{X: number.StepValue(cur.X, 1, rx), Y: cur.Y}, ReasonIncrementPress)
				a.commit(ReasonIncrementPress)
			case core.ActionDecrement:
				a.change(AreaValue{X: number.StepValue(cur.X, -1, rx), Y: cur.Y}, ReasonDecrementPress)
				a.commit(ReasonDecrementPress)
			}
		}
		if action != nil {
			action(name)
		}
	}
	key := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if a.key(ev) {
			return true
		}
		return key != nil && key(ev)
	}
	return v
}

// key steps the value for an arrow, Page or Home and End key.
func (a *Area) key(ev core.KeyEvent) bool {
	if a.disabled() || a.active.GetUntracked() {
		return false
	}
	rx, ry := a.axes()
	cur := core.Untracked(a.cx, a.Value)
	next := cur
	switch ev.Key {
	case "left", "right", "home", "end":
		m, ok := number.StepFromKey(ev, number.KeyOptions{Arrows: number.ArrowsHorizontal, RTL: core.Untracked(a.cx, a.cx.Env().RTL)})
		if !ok {
			return false
		}
		next.X = number.StepBy(cur.X, m, rx, number.StepOptions{})
	case "up", "down", "pageup", "pagedown":
		m, ok := number.StepFromKey(ev, number.KeyOptions{Arrows: number.ArrowsVertical})
		if !ok {
			return false
		}
		next.Y = number.StepBy(cur.Y, m, ry, number.StepOptions{})
	default:
		return false
	}
	if a.change(next, ReasonStepKey) {
		a.commit(ReasonStepKey)
	}
	return true
}
