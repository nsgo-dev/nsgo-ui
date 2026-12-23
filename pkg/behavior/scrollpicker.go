package behavior

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
)

// ScrollPickerOptions configures a ScrollPicker.
type ScrollPickerOptions struct {
	// Count returns the number of options. Tracked.
	Count func() int
	// Label returns option i's text, what screen readers read as the
	// picker's value.
	Label func(i int) string
	// Disabled reports an option the picker passes over; nil enables all.
	Disabled func(i int) bool
	// Value makes the selected index controlled; OnValueChange must store
	// what it reports.
	Value func() int
	// DefaultValue is the index selected first when Value is nil.
	DefaultValue int
	// OnValueChange runs as another option is selected, with why:
	// ReasonDrag or ReasonWheel as a scroll comes to rest, ReasonStepKey
	// for the keys, ReasonItemPress for a press on an option,
	// ReasonIncrementPress and ReasonDecrementPress for a screen reader's
	// swipes, ReasonImperative for Select.
	OnValueChange func(index int, reason Reason)
	// ItemSize is each option's height; 32 when 0.
	ItemSize core.Points
	// Rows is how many options show, an odd number with the selected one
	// in the middle; 5 when 0.
	Rows int
	// PageSize is how many options Page Up and Page Down move; Rows when 0.
	PageSize int
}

// ScrollPicker is a wheel of options scrolled past a middle line, as a
// time or date picker's columns: the enabled option nearest the middle is
// selected as the scroll comes to rest, snapping to it. The arrows, Page
// Up, Page Down, Home and End step through enabled options, the mouse
// wheel turns it a notch at a time, a press on an option selects it, and
// screen readers read the selected label and step it with swipes. Each
// option's Offset says how far it is from the middle, to tilt, fade or
// scale it. Bind the picker's element with Root, its scroll view with
// Scroll and each option with Option.
type ScrollPicker struct {
	cx          *core.Scope
	opts        ScrollPickerOptions
	ref         *core.Ref
	own         *core.Signal[int]
	offset      *core.Signal[core.Points]
	drag        bool
	wheel       core.Points
	wheelActive bool
}

// NewScrollPicker creates a ScrollPicker owned by cx.
func NewScrollPicker(cx *core.Scope, opts ScrollPickerOptions) *ScrollPicker {
	if opts.ItemSize <= 0 {
		opts.ItemSize = 32
	}
	if opts.Rows <= 0 {
		opts.Rows = 5
	}
	if opts.Rows%2 == 0 {
		opts.Rows++
	}
	if opts.PageSize <= 0 {
		opts.PageSize = opts.Rows
	}
	if opts.Count == nil {
		opts.Count = func() int { return 0 }
	}
	p := &ScrollPicker{
		cx:     cx,
		opts:   opts,
		ref:    new(core.Ref),
		own:    core.NewSignal(cx, opts.DefaultValue),
		offset: core.NewSignal(cx, core.Points(opts.DefaultValue)*opts.ItemSize),
	}
	if opts.Value != nil {
		p.offset.Set(core.Points(core.Untracked(cx, opts.Value)) * opts.ItemSize)
	}
	// The wheel turns to a value set from outside, or as it changes.
	cx.Effect(func() {
		v := p.Value()
		cx.Untrack(func() {
			if at := core.Points(v) * opts.ItemSize; p.offset.Get() != at && !p.drag {
				p.scrollTo(v, true)
			}
		})
	})
	return p
}

func (p *ScrollPicker) disabled(i int) bool {
	return p.opts.Disabled != nil && p.opts.Disabled(i)
}

// Value returns the selected index. Tracked.
func (p *ScrollPicker) Value() int {
	if p.opts.Value != nil {
		return p.opts.Value()
	}
	return p.own.Get()
}

// Offset returns how far option i is from the middle line, in options:
// 0 at it, -1 a row above, 1.5 a row and a half below. It follows the
// scroll as it moves. Tracked.
func (p *ScrollPicker) Offset(i int) float64 {
	return float64(core.Points(i)*p.opts.ItemSize-p.offset.Get()) / float64(p.opts.ItemSize)
}

// Centered returns the enabled option nearest the middle line now, which
// becomes the value as the scroll comes to rest; -1 with none. Tracked.
func (p *ScrollPicker) Centered() int {
	return p.nearest(float64(p.offset.Get()) / float64(p.opts.ItemSize))
}

// nearest returns the enabled option nearest position at, in options.
func (p *ScrollPicker) nearest(at float64) int {
	n := p.opts.Count()
	best, dist := -1, math.Inf(1)
	for j := range n {
		if d := math.Abs(float64(j) - at); d < dist && !p.disabled(j) {
			best, dist = j, d
		}
	}
	return best
}

// Select selects option i for reason and turns the wheel to it; false for
// an index out of range or disabled.
func (p *ScrollPicker) Select(i int, reason Reason) bool {
	if i < 0 || i >= core.Untracked(p.cx, p.opts.Count) || core.Untracked(p.cx, func() bool { return p.disabled(i) }) {
		return false
	}
	p.change(i, reason)
	p.scrollTo(core.Untracked(p.cx, p.Value), true)
	return true
}

func (p *ScrollPicker) change(i int, reason Reason) {
	if core.Untracked(p.cx, p.Value) == i {
		return
	}
	if p.opts.Value == nil {
		p.own.Set(i)
	}
	if p.opts.OnValueChange != nil {
		p.opts.OnValueChange(i, reason)
	}
}

// Step selects the enabled option delta places away, stopping at the ends.
func (p *ScrollPicker) Step(delta int, reason Reason) bool {
	n := core.Untracked(p.cx, p.opts.Count)
	cur := core.Untracked(p.cx, p.Value)
	to := min(max(cur+delta, 0), n-1)
	dir := 1
	if delta < 0 {
		dir = -1
	}
	// Past a disabled option in the direction of travel, else back.
	for j := to; j >= 0 && j < n; j += dir {
		if !p.disabled(j) {
			return j != cur && p.Select(j, reason)
		}
	}
	for j := to - dir; j != cur && j >= 0 && j < n; j -= dir {
		if !p.disabled(j) {
			return p.Select(j, reason)
		}
	}
	return false
}

func (p *ScrollPicker) edge(last bool) bool {
	n := core.Untracked(p.cx, p.opts.Count)
	if last {
		return p.Step(n, ReasonStepKey)
	}
	return p.Step(-n, ReasonStepKey)
}

func (p *ScrollPicker) scrollTo(i int, animated bool) {
	at := core.Points(max(i, 0)) * p.opts.ItemSize
	p.offset.Set(at)
	p.ref.ScrollTo(core.Point{Y: at}, animated)
}

// settle selects the option nearest the middle as the scroll comes to
// rest and snaps to it.
func (p *ScrollPicker) settle() {
	reason := ReasonWheel
	if p.drag {
		reason = ReasonDrag
	}
	p.drag = false
	i := core.Untracked(p.cx, p.Centered)
	if i < 0 {
		return
	}
	p.change(i, reason)
	if p.offset.GetUntracked() != core.Points(i)*p.opts.ItemSize {
		p.scrollTo(i, true)
	}
}

// Root binds v as the picker: an adjustable element named by its label
// whose value is the selected option's, the focus stop the keys and the
// mouse wheel turn.
func (p *ScrollPicker) Root(v core.View) core.View {
	if v.Role == core.RoleNone {
		v.Role = core.RoleAdjustable
	}
	if v.AccessibilityValue == nil {
		v.AccessibilityValue = func() core.AccessibilityValue {
			i := p.Value()
			if p.opts.Label == nil || i < 0 || i >= p.opts.Count() {
				return core.AccessibilityValue{}
			}
			return core.AccessibilityValue{Text: p.opts.Label(i)}
		}
	}
	if v.AccessibilityActions == nil && v.AccessibilityActionsFunc == nil {
		v.AccessibilityActions = []core.AccessibilityAction{{Name: core.ActionIncrement}, {Name: core.ActionDecrement}}
	}
	onAction := v.OnAccessibilityAction
	v.OnAccessibilityAction = func(name string) {
		switch name {
		case core.ActionIncrement:
			p.Step(1, ReasonIncrementPress)
		case core.ActionDecrement:
			p.Step(-1, ReasonDecrementPress)
		}
		if onAction != nil {
			onAction(name)
		}
	}
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	onKey := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if onKey != nil && onKey(ev) {
			return true
		}
		if ev.Modifiers.Control || ev.Modifiers.Alt || ev.Modifiers.Platform || ev.Modifiers.Shift {
			return false
		}
		switch ev.Key {
		case "up":
			p.Step(-1, ReasonStepKey)
		case "down":
			p.Step(1, ReasonStepKey)
		case "pageup":
			p.Step(-p.opts.PageSize, ReasonStepKey)
		case "pagedown":
			p.Step(p.opts.PageSize, ReasonStepKey)
		case "home":
			p.edge(false)
		case "end":
			p.edge(true)
		default:
			return false
		}
		return true
	}
	onWheel := v.OnWheel
	v.OnWheel = func(ev core.WheelEvent) bool {
		if onWheel != nil && onWheel(ev) {
			return true
		}
		if core.Untracked(p.cx, p.opts.Count) == 0 {
			p.wheel = 0
			p.wheelActive = false
			return false
		}
		dx, dy := math.Abs(float64(ev.Delta.X)), math.Abs(float64(ev.Delta.Y))
		if ev.Touchpad {
			switch ev.Phase {
			case core.GestureBegan:
				p.wheel = 0
				p.wheelActive = false
				if dx == 0 && dy == 0 {
					p.wheelActive = true
					return true
				}
				if dx > dy {
					return false
				}
				p.wheelActive = true
			case core.GestureEnded, core.GestureCancelled:
				active := p.wheelActive
				p.wheel = 0
				p.wheelActive = false
				if dy == 0 || dx > dy {
					return active
				}
				p.stepWheel(ev.Delta.Y)
				return true
			default:
				if dx > dy {
					p.wheelActive = false
					return false
				}
				if dy == 0 {
					return false
				}
				p.wheelActive = true
			}
		} else if dy == 0 || dx > dy {
			return false
		}
		p.stepWheel(ev.Delta.Y)
		return true
	}
	return v
}

func (p *ScrollPicker) stepWheel(delta core.Points) {
	// A notch, or an item's length of touchpad scrolling, is a step.
	p.wheel += delta
	for p.wheel >= p.opts.ItemSize/2 || p.wheel <= -p.opts.ItemSize/2 {
		step := 1
		if p.wheel < 0 {
			step = -1
		}
		p.wheel -= core.Points(step) * p.opts.ItemSize
		p.Step(step, ReasonWheel)
	}
}

// Scroll binds sc as the picker's scroll view: Rows options tall, its
// content padded so the first and last options reach the middle, snapping
// to options, its scrolls followed and its Ref kept or made. Put the
// options in its Children.
func (p *ScrollPicker) Scroll(sc core.Scroll) core.Scroll {
	if sc.Ref != nil {
		p.ref = sc.Ref
	}
	sc.Ref = p.ref
	size := p.opts.ItemSize
	sc.Style.Height = core.Pt(size * core.Points(p.opts.Rows))
	sc.HideIndicator = true
	sc.Behavior.SnapToInterval = size
	if sc.ContentOffset == (core.Point{}) {
		sc.ContentOffset = core.Point{Y: p.offset.GetUntracked()}
	}
	pad := size * core.Points(p.opts.Rows/2)
	sc.Children = []core.Node{core.View{
		Style:    core.Style{Padding: core.Edges{Top: pad, Bottom: pad}, FlexShrink: core.NoShrink},
		Children: sc.Children,
	}}
	onScroll, onDrag, onEnd := sc.OnScroll, sc.OnScrollDragStart, sc.OnScrollEnd
	sc.OnScroll = func(ev core.ScrollEvent) {
		if !ev.Stale {
			p.offset.Set(ev.Offset.Y)
		}
		if onScroll != nil {
			onScroll(ev)
		}
	}
	sc.OnScrollDragStart = func(ev core.ScrollEvent) {
		p.drag = true
		if onDrag != nil {
			onDrag(ev)
		}
	}
	sc.OnScrollEnd = func(ev core.ScrollEvent) {
		if !ev.Stale {
			p.offset.Set(ev.Offset.Y)
			p.settle()
		}
		if onEnd != nil {
			onEnd(ev)
		}
	}
	return sc
}

// Option binds v as option i: ItemSize tall, selected while it is the
// value, disabled as Disabled says, and selected by a press.
func (p *ScrollPicker) Option(v core.View, i int) core.View {
	v.Style.Height = core.Pt(p.opts.ItemSize)
	if v.Role == core.RoleNone {
		v.Role = core.RoleOption
	}
	if v.Selected == nil {
		v.Selected = func() bool { return p.Value() == i }
	}
	if v.Disabled == nil && p.opts.Disabled != nil {
		v.Disabled = func() bool { return p.disabled(i) }
	}
	v.NoFocus = true
	onPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if onPress != nil {
			onPress(ev)
		}
		p.Select(i, ReasonItemPress)
	}
	return v
}
