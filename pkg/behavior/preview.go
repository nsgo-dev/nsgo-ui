package behavior

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo/core"
)

// PreviewOptions configures a Preview.
type PreviewOptions[K comparable] struct {
	// Value is the option chosen now, which a preview stands in for until
	// it is cleared; the zero K when nil.
	Value func() K
	// OnPreviewChange runs as the previewed option changes, ok false when
	// the preview is cleared, for ReasonHover, ReasonListNavigation (the
	// keys), ReasonDrag (press and slide), ReasonEscapeKey, ReasonFocusOut
	// or ReasonImperative.
	OnPreviewChange func(key K, ok bool, reason Reason)
	// OnChoose chooses key, for ReasonItemPress, and reports whether it
	// did; the preview is cleared then.
	OnChoose func(key K, reason Reason) bool
	// Disabled keeps an option from being previewed and chosen.
	Disabled func(key K) bool
	// Label names an option for announcements; fmt.Sprint when nil.
	Label func(K) string
	// Message is what screen readers hear as the keys preview an option;
	// "Previewing <label>." when nil, nothing when it returns "".
	Message func(label string) string
}

// Preview tries an option before it is chosen, as a theme, a font or a
// filter shows on the page while the pointer rests on it: the pointer
// over an option previews it and leaving clears it; a press chooses it.
// On a focused option the arrow keys (Left and Right mirrored in RTL),
// Home and End move the focus and preview where it lands, announced;
// Enter or Space chooses it and Escape clears the preview. A finger or a
// pointer pressed on the surface and slid over the options previews each
// it passes and chooses the one it is released on; released elsewhere it
// clears. The focus leaving the options clears the preview. Show Current,
// the preview or the chosen Value, and bind each option with Bind and the
// options' surface with BindSurface. Bound options show the "previewing"
// data state.
type Preview[K comparable] struct {
	cx      *core.Scope
	opts    PreviewOptions[K]
	key     *core.Signal[K]
	on      *core.Signal[bool]
	sliding *core.Signal[bool]
	options []*previewOption[K]
	surface *core.Ref
}

type previewOption[K comparable] struct {
	key K
	ref *core.Ref
}

// NewPreview creates a Preview owned by cx.
func NewPreview[K comparable](cx *core.Scope, opts PreviewOptions[K]) *Preview[K] {
	if opts.Label == nil {
		opts.Label = func(k K) string { return fmt.Sprint(k) }
	}
	if opts.Message == nil {
		opts.Message = func(label string) string { return "Previewing " + label + "." }
	}
	return &Preview[K]{
		cx:      cx,
		opts:    opts,
		key:     core.NewSignalFunc(cx, *new(K), func(a, b K) bool { return a == b }),
		on:      core.NewSignal(cx, false),
		sliding: core.NewSignal(cx, false),
	}
}

// Previewing returns the option previewed, and whether one is. Tracked.
func (p *Preview[K]) Previewing() (K, bool) {
	if p.on.Get() {
		return p.key.Get(), true
	}
	var zero K
	return zero, false
}

// IsPreviewing reports whether key is previewed. Tracked.
func (p *Preview[K]) IsPreviewing(key K) bool { return p.on.Get() && p.key.Get() == key }

// Current returns the option to show: the one previewed, else the chosen
// Value. Tracked.
func (p *Preview[K]) Current() K {
	if k, ok := p.Previewing(); ok {
		return k
	}
	return p.value()
}

// Sliding reports whether a press slides over the options. Tracked.
func (p *Preview[K]) Sliding() bool { return p.sliding.Get() }

func (p *Preview[K]) value() K {
	if p.opts.Value == nil {
		var zero K
		return zero
	}
	return p.opts.Value()
}

func (p *Preview[K]) disabled(key K) bool { return p.opts.Disabled != nil && p.opts.Disabled(key) }

// Show previews key, for reason (ReasonImperative when zero). It reports
// whether it did.
func (p *Preview[K]) Show(key K, reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	if p.disabled(key) {
		return false
	}
	if p.on.GetUntracked() && p.key.GetUntracked() == key {
		return true
	}
	p.key.Set(key)
	p.on.Set(true)
	if p.opts.OnPreviewChange != nil {
		p.opts.OnPreviewChange(key, true, reason)
	}
	return true
}

// Clear ends the preview, going back to the chosen Value, for reason
// (ReasonImperative when zero). It reports whether there was one.
func (p *Preview[K]) Clear(reason Reason) bool {
	if reason == 0 {
		reason = ReasonImperative
	}
	if !p.on.GetUntracked() {
		return false
	}
	key := p.key.GetUntracked()
	p.on.Set(false)
	var zero K
	p.key.Set(zero)
	if p.opts.OnPreviewChange != nil {
		p.opts.OnPreviewChange(key, false, reason)
	}
	return true
}

// Choose chooses key through OnChoose, for reason (ReasonItemPress when
// zero), and clears the preview once it did. It reports whether it did.
func (p *Preview[K]) Choose(key K, reason Reason) bool {
	if reason == 0 {
		reason = ReasonItemPress
	}
	if p.disabled(key) || p.opts.OnChoose != nil && !p.opts.OnChoose(key, reason) {
		return false
	}
	p.Clear(reason)
	return true
}

// order returns the bound options in the order they are laid out.
func (p *Preview[K]) order() []*previewOption[K] {
	out := slices.Clone(p.options)
	slices.SortStableFunc(out, func(a, b *previewOption[K]) int {
		switch {
		case a.ref.Before(b.ref):
			return -1
		case b.ref.Before(a.ref):
			return 1
		}
		return 0
	})
	return out
}

// Bind makes v the option key: the pointer over it previews it, a press
// chooses it, and the keys move between the options while it has the
// focus. v becomes a focus stop unless it sets Focusable. Other handlers
// of v still run.
func (p *Preview[K]) Bind(cx *core.Scope, v core.View, key K) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	o := &previewOption[K]{key: key, ref: v.Ref}
	p.options = append(p.options, o)
	cx.Cleanup(func() { p.options = slices.DeleteFunc(p.options, func(x *previewOption[K]) bool { return x == o }) })
	if v.Focusable == nil {
		v.Focusable = func() bool { return true }
	}
	enter := v.OnMouseEnter
	v.OnMouseEnter = func(ev core.MouseEvent) {
		if !p.sliding.GetUntracked() {
			p.Show(key, ReasonHover)
		}
		if enter != nil {
			enter(ev)
		}
	}
	leave := v.OnMouseLeave
	v.OnMouseLeave = func(ev core.MouseEvent) {
		if !p.sliding.GetUntracked() && p.previewing(key) {
			p.Clear(ReasonHover)
		}
		if leave != nil {
			leave(ev)
		}
	}
	press := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		if press != nil {
			press(ev)
		}
		p.Choose(key, ReasonItemPress)
	}
	keyDown := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if p.keyOn(key, ev) {
			return true
		}
		return keyDown != nil && keyDown(ev)
	}
	blur := v.OnBlur
	v.OnBlur = func() {
		p.blurred()
		if blur != nil {
			blur()
		}
	}
	v.PartStates = withData(v.PartStates, dataWhen("previewing", func() bool { return p.IsPreviewing(key) }))
	return v
}

// previewing is IsPreviewing outside reactive tracking.
func (p *Preview[K]) previewing(key K) bool {
	return p.on.GetUntracked() && p.key.GetUntracked() == key
}

// BindSurface makes v, around the options, the surface a press slides
// over: each option it passes is previewed, and the one it is released on
// chosen.
func (p *Preview[K]) BindSurface(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	p.surface = v.Ref
	pan := v.OnPan
	v.OnPan = func(ev core.PanEvent) {
		p.pan(ev)
		if pan != nil {
			pan(ev)
		}
	}
	return v
}

// at returns the option under page, a point in surface points.
func (p *Preview[K]) at(page core.Point) (K, bool) {
	for _, o := range p.options {
		b, ok := o.ref.Bounds()
		if ok && page.X >= b.Origin.X && page.X < b.Origin.X+b.Size.Width && page.Y >= b.Origin.Y && page.Y < b.Origin.Y+b.Size.Height {
			return o.key, true
		}
	}
	var zero K
	return zero, false
}

func (p *Preview[K]) pan(ev core.PanEvent) {
	switch ev.Phase {
	case core.GestureBegan, core.GestureChanged:
		if ev.Phase == core.GestureBegan {
			p.sliding.Set(true)
		}
		if !p.sliding.GetUntracked() {
			return
		}
		if k, ok := p.at(ev.PagePosition); ok && !p.disabled(k) {
			p.Show(k, ReasonDrag)
		} else {
			p.Clear(ReasonDrag)
		}
	case core.GestureEnded:
		if !p.sliding.GetUntracked() {
			return
		}
		p.sliding.Set(false)
		if k, ok := p.at(ev.PagePosition); ok && !p.disabled(k) {
			p.Choose(k, ReasonItemPress)
			return
		}
		p.Clear(ReasonDrag)
	case core.GestureCancelled:
		if p.sliding.GetUntracked() {
			p.sliding.Set(false)
			p.Clear(ReasonDrag)
		}
	}
}

// blurred clears the preview once the focus has left the options.
func (p *Preview[K]) blurred() {
	p.cx.Post(func() {
		if p.sliding.GetUntracked() || !p.on.GetUntracked() {
			return
		}
		for _, o := range p.options {
			if o.ref.HoldsFocus() {
				return
			}
		}
		p.Clear(ReasonFocusOut)
	})
}

// keyOn moves the preview from the focused option key for a key.
func (p *Preview[K]) keyOn(key K, ev core.KeyEvent) bool {
	m := ev.Modifiers
	if m.Shift || m.Control || m.Alt || m.Platform {
		return false
	}
	order := p.order()
	i := slices.IndexFunc(order, func(o *previewOption[K]) bool { return o.key == key })
	if i < 0 {
		return false
	}
	rtl := core.Untracked(p.cx, p.cx.Env().RTL)
	dir := 0
	switch ev.Key {
	case "escape":
		return p.Clear(ReasonEscapeKey)
	case "enter", "space":
		if ev.Repeat {
			return true
		}
		p.Choose(key, ReasonItemPress)
		return true
	case "up":
		dir = -1
	case "down":
		dir = 1
	case "left":
		dir = -1
		if rtl {
			dir = 1
		}
	case "right":
		dir = 1
		if rtl {
			dir = -1
		}
	case "home":
		return p.land(order, 0, 1)
	case "end":
		return p.land(order, len(order)-1, -1)
	default:
		return false
	}
	return p.land(order, i+dir, dir)
}

// land focuses and previews the first enabled option from i going dir.
func (p *Preview[K]) land(order []*previewOption[K], i, dir int) bool {
	for ; i >= 0 && i < len(order); i += dir {
		o := order[i]
		if p.disabled(o.key) {
			continue
		}
		o.ref.Focus()
		if p.Show(o.key, ReasonListNavigation) {
			Announce(p.cx, p.opts.Message(p.opts.Label(o.key)), Polite)
		}
		return true
	}
	return true
}
