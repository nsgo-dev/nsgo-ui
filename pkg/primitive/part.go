package primitive

import (
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo/core"
)

// Part is what a component contributes to one of its parts (root, trigger,
// panel, item, ...). Bind merges it into the core.View a caller supplies:
//
//   - Ref, Role, Label, LabelFunc, LabelledBy and TestID are defaults the
//     caller's own values override.
//   - Selected, Checked, Pressed, Expanded and SelectionItem are owned by the
//     component and replace the caller's.
//   - Description is a default the caller's AccessibilityDescription or
//     AccessibilityDescriptionFunc overrides.
//   - Disabled, Invalid and Hidden combine with the caller's: either one
//     returning true wins. NoFocus, ShowsExpanded and MultiSelectable are set
//     when either side sets them.
//   - PartStates merge with the caller's: each flag holds when either side's
//     does and Data joins both lists.
//   - OnPress, OnFocus and OnBlur run the part's handler and then the
//     caller's. OnKeyDown runs the caller's first; when it consumes the key
//     the part's is skipped.
//   - With Scope set, the press and key handlers run under the device that
//     made the event (TrackInput), so every change they request reports it
//     in Details.Source.
//   - ReadOnly adds the "readonly" data state; FocusableWhenDisabled keeps a
//     disabled part a Tab stop.
//   - Slot adds the "slot" data state (data-slot), as Slot names it.
type Part struct {
	// Slot is the part's slot, Slot(component, part).
	Slot string
	// Scope is the scope rendering the part. When set, Bind runs the part's
	// and the caller's press and key handlers under their input source
	// (TrackInput).
	Scope       *core.Scope
	Ref         *core.Ref
	Role        core.Role
	Label       string
	LabelFunc   func() string
	LabelledBy  []*core.Ref
	TestID      string
	Description func() string
	Disabled    func() bool
	Invalid     func() bool
	Hidden      func() bool
	Selected    func() bool
	Checked     func() bool
	// Pressed reports a toggle button that is on.
	Pressed       func() bool
	Expanded      func() bool
	ShowsExpanded bool
	// SelectionItem marks the part as an item of a selectable collection.
	SelectionItem func() bool
	// MultiSelectable marks a listbox, grid or tree allowing several selected
	// items.
	MultiSelectable bool
	// NoFocus keeps the part from taking keyboard focus, as an option of a
	// combobox whose input keeps it.
	NoFocus bool
	// PartStates styles the part in states it does not report, such as a
	// highlighted option.
	PartStates func() core.PartStates
	// ReadOnly reports a part whose value can be focused and read but not
	// changed; it shows the "readonly" data state (data-readonly: styles).
	ReadOnly func() bool
	// FocusableWhenDisabled keeps the part a Tab stop while it is disabled,
	// so the keyboard can reach it: the platform, which drops a disabled
	// view from the focus order, sees it enabled, and the part shows the
	// disabled state (PartStates.Disabled) and ignores presses and keys.
	FocusableWhenDisabled bool
	OnPress               func(core.PressEvent)
	OnKeyDown             func(core.KeyEvent) bool
	OnFocus               func()
	OnBlur                func()
}

// Bind merges p into v and returns the result.
func (p Part) Bind(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = p.Ref
	}
	if v.Role == core.RoleNone {
		v.Role = p.Role
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label, v.LabelFunc, v.LabelledBy = p.Label, p.LabelFunc, p.LabelledBy
	}
	if v.TestID == "" {
		v.TestID = p.TestID
	}
	if v.AccessibilityDescription == "" && v.AccessibilityDescriptionFunc == nil {
		v.AccessibilityDescriptionFunc = p.Description
	}
	if p.Selected != nil {
		v.Selected = p.Selected
	}
	if p.Checked != nil {
		v.Checked = p.Checked
	}
	if p.Pressed != nil {
		v.Pressed = p.Pressed
	}
	if p.Expanded != nil {
		v.Expanded = p.Expanded
	}
	if p.SelectionItem != nil {
		v.SelectionItem = p.SelectionItem
	}
	v.ShowsExpanded = v.ShowsExpanded || p.ShowsExpanded
	v.MultiSelectable = v.MultiSelectable || p.MultiSelectable
	v.NoFocus = v.NoFocus || p.NoFocus
	v.PartStates = mergeStates(mergeStates(mergeStates(SlotStates(p.Slot), p.PartStates), readOnlyState(p.ReadOnly)), v.PartStates)
	v.Disabled = Any(p.Disabled, v.Disabled)
	v.Invalid = Any(p.Invalid, v.Invalid)
	v.AccessibilityElementsHidden = Any(p.Hidden, v.AccessibilityElementsHidden)
	v.OnPress = Chain(p.OnPress, v.OnPress)
	v.OnFocus = Chain0(p.OnFocus, v.OnFocus)
	v.OnBlur = Chain0(p.OnBlur, v.OnBlur)
	v.OnKeyDown = FirstKey(v.OnKeyDown, p.OnKeyDown)
	if p.FocusableWhenDisabled && v.Disabled != nil {
		// After the handlers merge, so the part's own ignore presses too.
		v = focusableWhenDisabled(v)
	}
	if p.Scope != nil {
		v = TrackInput(p.Scope, v)
	}
	return v
}

// TrackInput wraps v's press and key handlers so they run under the device
// that made the event (agent.WithSource): SourceKeyboard for keys and
// presses made with Return or Space, SourceMouse or SourceTouch for a
// pointer, as a mouse button held while it went down tells them apart, and
// SourceVirtual for an activation no pointer went down for. Every change
// those handlers request then reports that source in Details.Source, and
// SourceOf and IsFocusFromKeyboard read what the window saw last. Wrap a
// part after any behavior that installs press handlers of its own; a press
// an agent action or application code makes keeps their source.
func TrackInput(cx *core.Scope, v core.View) core.View {
	track(cx)
	press, long := v.OnPress, v.OnLongPress
	if press == nil && long == nil && v.OnKeyDown == nil {
		return v
	}
	if press != nil {
		v.OnPressDown = Chain(func(core.PressEvent) { pressDown(cx) }, v.OnPressDown)
		v.OnPress = func(ev core.PressEvent) {
			withPress(cx, pressSource(cx, ev, true), func() { press(ev) })
		}
	}
	if long != nil {
		v.OnLongPress = func(ev core.PressEvent) {
			withPress(cx, pressSource(cx, ev, true), func() { long(ev) })
		}
	}
	// Return and Space going down press the part: a press without one, or a
	// pointer going down, is assistive technology's.
	key := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) (used bool) {
		keyDown(cx, ev)
		if key != nil {
			withInput(cx, agent.SourceKeyboard, func() { used = key(ev) })
		}
		return used
	}
	v.OnKeyUp = Chain(func(core.KeyEvent) {
		if in := inputOf(cx); in != nil {
			in.key = false
		}
	}, v.OnKeyUp)
	return v
}

func readOnlyState(readOnly func() bool) func() core.PartStates {
	if readOnly == nil {
		return nil
	}
	return func() core.PartStates {
		if readOnly() {
			return core.PartStates{Data: []string{"readonly"}}
		}
		return core.PartStates{}
	}
}

// focusableWhenDisabled keeps v a Tab stop while disabled: the view stays
// enabled for the platform, which would drop a disabled view from the focus
// order, ignores presses while disabled and shows the disabled state.
func focusableWhenDisabled(v core.View) core.View {
	disabled := v.Disabled
	v.Disabled = nil
	v.PartStates = mergeStates(v.PartStates, func() core.PartStates {
		return core.PartStates{Disabled: disabled()}
	})
	if v.Focusable == nil && !v.NoFocus && (v.OnPress != nil || v.OnLongPress != nil) {
		// A pressable view is a Tab stop; a container stays none.
		v.Focusable = func() bool { return true }
	}
	if press := v.OnPress; press != nil {
		v.OnPress = func(ev core.PressEvent) {
			if !disabled() {
				press(ev)
			}
		}
	}
	if key := v.OnKeyDown; key != nil {
		v.OnKeyDown = func(ev core.KeyEvent) bool { return !disabled() && key(ev) }
	}
	return v
}

// BindInput merges p into a core.Input as Bind does into a View: Ref, Role,
// labels, Description and TestID are defaults, Expanded is the part's,
// Disabled, Invalid and ReadOnly (the input's ReadonlyFunc) combine with the
// caller's, and OnFocus and OnBlur run the part's handler first. The View-only fields of p are ignored.
func (p Part) BindInput(in core.Input) core.Input {
	if in.Ref == nil {
		in.Ref = p.Ref
	}
	if in.Role == core.RoleNone {
		in.Role = p.Role
	}
	if in.Label == "" && in.LabelFunc == nil && len(in.LabelledBy) == 0 {
		in.Label, in.LabelFunc, in.LabelledBy = p.Label, p.LabelFunc, p.LabelledBy
	}
	if in.TestID == "" {
		in.TestID = p.TestID
	}
	if p.Expanded != nil {
		in.Expanded = p.Expanded
	}
	if in.AccessibilityDescription == "" && in.AccessibilityDescriptionFunc == nil {
		in.AccessibilityDescriptionFunc = p.Description
	}
	in.Disabled = Any(p.Disabled, in.Disabled)
	in.Invalid = Any(p.Invalid, in.Invalid)
	if p.ReadOnly != nil && !in.Readonly {
		in.ReadonlyFunc = Any(p.ReadOnly, in.ReadonlyFunc)
	}
	in.OnFocus = Chain0(p.OnFocus, in.OnFocus)
	in.OnBlur = Chain0(p.OnBlur, in.OnBlur)
	return in
}

// MergeStates returns part states holding a's and b's: each flag holds
// when either's does and Data joins both lists. Either may be nil.
func MergeStates(a, b func() core.PartStates) func() core.PartStates { return mergeStates(a, b) }

func mergeStates(a, b func() core.PartStates) func() core.PartStates {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}
	return func() core.PartStates {
		x, y := a(), b()
		return core.PartStates{
			Checked:       x.Checked || y.Checked,
			Indeterminate: x.Indeterminate || y.Indeterminate,
			Selected:      x.Selected || y.Selected,
			Disabled:      x.Disabled || y.Disabled,
			Invalid:       x.Invalid || y.Invalid,
			Focused:       x.Focused || y.Focused,
			Data:          append(append([]string(nil), x.Data...), y.Data...),
		}
	}
}

// RefOr returns ref, or a new core.Ref when ref is nil, so a component can
// adopt a caller-supplied Ref for one of its parts.
func RefOr(ref *core.Ref) *core.Ref {
	if ref != nil {
		return ref
	}
	return new(core.Ref)
}

// Any returns a func reporting whether any non-nil fn returns true, or nil
// when every fn is nil.
func Any(fns ...func() bool) func() bool {
	var live []func() bool
	for _, fn := range fns {
		if fn != nil {
			live = append(live, fn)
		}
	}
	switch len(live) {
	case 0:
		return nil
	case 1:
		return live[0]
	}
	return func() bool {
		for _, fn := range live {
			if fn() {
				return true
			}
		}
		return false
	}
}

// Chain returns a handler running each non-nil fn in order, or nil when every
// fn is nil.
func Chain[E any](fns ...func(E)) func(E) {
	var live []func(E)
	for _, fn := range fns {
		if fn != nil {
			live = append(live, fn)
		}
	}
	switch len(live) {
	case 0:
		return nil
	case 1:
		return live[0]
	}
	return func(ev E) {
		for _, fn := range live {
			fn(ev)
		}
	}
}

// Chain0 is Chain for handlers without an event.
func Chain0(fns ...func()) func() {
	var live []func()
	for _, fn := range fns {
		if fn != nil {
			live = append(live, fn)
		}
	}
	switch len(live) {
	case 0:
		return nil
	case 1:
		return live[0]
	}
	return func() {
		for _, fn := range live {
			fn()
		}
	}
}

// FirstKey returns a key handler running each non-nil fn in order until one
// consumes the key, or nil when every fn is nil.
func FirstKey(fns ...func(core.KeyEvent) bool) func(core.KeyEvent) bool {
	var live []func(core.KeyEvent) bool
	for _, fn := range fns {
		if fn != nil {
			live = append(live, fn)
		}
	}
	switch len(live) {
	case 0:
		return nil
	case 1:
		return live[0]
	}
	return func(ev core.KeyEvent) bool {
		for _, fn := range live {
			if fn(ev) {
				return true
			}
		}
		return false
	}
}
