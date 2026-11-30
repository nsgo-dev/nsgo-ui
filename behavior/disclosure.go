package behavior

import "github.com/nsgo-dev/nsgo/core"

// DisclosureOptions configures a Disclosure controller for collapsible
// containers, accordion items, and tabs-like trigger/panel pairs.
type DisclosureOptions struct {
	// Open makes the disclosure controlled when non-nil.
	Open func() bool
	// DefaultOpen sets the initial expanded state when Open is nil.
	DefaultOpen bool
	// Disabled blocks user-initiated state changes when returning true.
	Disabled func() bool
	// OnOpenChange reports each request to expand or collapse with its Reason.
	OnOpenChange func(open bool, reason Reason)
	// Shown, when set, keeps the bound panel in layout while it returns
	// true, as a Panel's Mounted does through its exit transition; the
	// open state when nil.
	Shown func() bool
	// KeepMounted keeps the panel mounted while collapsed (hidden via
	// DisplayNone and AccessibilityElementsHidden) instead of unmounting it.
	KeepMounted bool
	// TriggerRef optionally provides the trigger's core.Ref.
	TriggerRef *core.Ref
	// PanelRef optionally provides the panel's core.Ref.
	PanelRef *core.Ref
}

// Disclosure owns controlled or uncontrolled expanded state with change reason
// reporting, trigger/panel Ref association, and accessibility state helpers.
type Disclosure struct {
	cx          *core.Scope
	open        func() bool
	own         *core.Signal[bool]
	disabled    func() bool
	shown       func() bool
	onChange    func(bool, Reason)
	keepMounted bool
	triggerRef  *core.Ref
	panelRef    *core.Ref
	lastReason  *core.Signal[Reason]
}

// NewDisclosure creates a Disclosure controller owned by cx.
func NewDisclosure(cx *core.Scope, opts DisclosureOptions) *Disclosure {
	triggerRef := opts.TriggerRef
	if triggerRef == nil {
		triggerRef = new(core.Ref)
	}
	panelRef := opts.PanelRef
	if panelRef == nil {
		panelRef = new(core.Ref)
	}
	disabled := opts.Disabled
	if disabled == nil {
		disabled = func() bool { return false }
	}
	d := &Disclosure{
		cx:          cx,
		open:        opts.Open,
		disabled:    disabled,
		shown:       opts.Shown,
		onChange:    opts.OnOpenChange,
		keepMounted: opts.KeepMounted,
		triggerRef:  triggerRef,
		panelRef:    panelRef,
		lastReason:  core.NewSignal(cx, Reason(0)),
	}
	if d.open == nil {
		d.own = core.NewSignal(cx, opts.DefaultOpen)
		d.open = d.own.Get
	}
	return d
}

// Open reports whether the disclosure is currently expanded. Tracked inside
// reactive computations.
func (d *Disclosure) Open() bool { return d.open() }

// Disabled reports whether user-initiated changes are disabled. Tracked inside
// reactive computations.
func (d *Disclosure) Disabled() bool { return d.disabled() }

// LastReason returns the Reason of the most recent open/close transition
// request. Tracked inside reactive computations.
func (d *Disclosure) LastReason() Reason { return d.lastReason.Get() }

// TriggerRef returns the core.Ref associated with the disclosure trigger.
func (d *Disclosure) TriggerRef() *core.Ref { return d.triggerRef }

// PanelRef returns the core.Ref associated with the disclosure panel.
func (d *Disclosure) PanelRef() *core.Ref { return d.panelRef }

// PanelLabelledBy returns a LabelledBy slice pointing to TriggerRef so
// assistive technology associates the panel with its trigger.
func (d *Disclosure) PanelLabelledBy() []*core.Ref { return []*core.Ref{d.triggerRef} }

// Set requests the disclosure to expand or collapse for reason. Returns false
// when the state is unchanged or blocked by Disabled (ReasonProgrammatic is
// always allowed).
func (d *Disclosure) Set(open bool, reason Reason) bool {
	if reason == 0 {
		reason = ReasonProgrammatic
	}
	if reason != ReasonProgrammatic && core.Untracked(d.cx, d.disabled) {
		return false
	}
	if core.Untracked(d.cx, d.open) == open {
		return false
	}
	d.lastReason.Set(reason)
	if d.own != nil {
		d.own.Set(open)
	}
	if d.onChange != nil {
		d.onChange(open, reason)
	}
	return true
}

// Toggle flips the expanded state for reason (defaulting to ReasonTriggerPress).
func (d *Disclosure) Toggle(reason Reason) bool {
	if reason == 0 {
		reason = ReasonTriggerPress
	}
	return d.Set(!core.Untracked(d.cx, d.open), reason)
}

// Expand opens the disclosure for reason (defaulting to ReasonProgrammatic).
func (d *Disclosure) Expand(reason Reason) bool {
	if reason == 0 {
		reason = ReasonProgrammatic
	}
	return d.Set(true, reason)
}

// Collapse closes the disclosure for reason (defaulting to ReasonProgrammatic).
func (d *Disclosure) Collapse(reason Reason) bool {
	if reason == 0 {
		reason = ReasonProgrammatic
	}
	return d.Set(false, reason)
}

// BindTrigger wires v as the disclosure's trigger: assigns TriggerRef, defaults
// Role to RoleButton, binds Expanded/ShowsExpanded and Disabled, and toggles on
// press with ReasonTriggerPress.
func (d *Disclosure) BindTrigger(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = d.triggerRef
	} else {
		d.triggerRef = v.Ref
	}
	if v.Role == core.RoleNone {
		v.Role = core.RoleButton
	}
	v.Expanded = d.Open
	v.ShowsExpanded = true

	prevDisabled := v.Disabled
	if prevDisabled == nil {
		v.Disabled = d.Disabled
	} else {
		v.Disabled = func() bool { return d.Disabled() || prevDisabled() }
	}

	prevPress := v.OnPress
	v.OnPress = func(ev core.PressEvent) {
		d.Toggle(ReasonTriggerPress)
		if prevPress != nil {
			prevPress(ev)
		}
	}
	return v
}

// BindPanel wires v as the disclosure's panel: assigns PanelRef, defaults Role
// to RoleRegion, links LabelledBy to TriggerRef when no explicit label is set,
// hides the panel from assistive technology while collapsed and from layout
// while collapsed and not Shown.
func (d *Disclosure) BindPanel(v core.View) core.View {
	if v.Ref == nil {
		v.Ref = d.panelRef
	} else {
		d.panelRef = v.Ref
	}
	if v.Role == core.RoleNone {
		v.Role = core.RoleRegion
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.LabelledBy = d.PanelLabelledBy()
	}

	prevHidden := v.AccessibilityElementsHidden
	if prevHidden == nil {
		v.AccessibilityElementsHidden = func() bool { return !d.Open() }
	} else {
		v.AccessibilityElementsHidden = func() bool { return !d.Open() || prevHidden() }
	}

	prevStyle := v.StyleFunc
	v.StyleFunc = func() core.Style {
		var s core.Style
		if prevStyle != nil {
			s = prevStyle()
		}
		shown := d.Open
		if d.shown != nil {
			shown = d.shown
		}
		if !shown() {
			s.Display = core.DisplayNone
		}
		return s
	}
	return v
}

// Panel renders disclosure content according to KeepMounted: when KeepMounted
// is true the panel stays mounted and hidden while collapsed; otherwise it
// mounts only while Open is true and cleans up when collapsed.
func (d *Disclosure) Panel(render func(cx *core.Scope) core.Node) core.Node {
	if d.keepMounted {
		return core.Func(func(cx *core.Scope) core.Node {
			return d.BindPanel(core.View{
				Children: []core.Node{render(cx)},
			})
		})
	}
	return core.Show{
		When: d.Open,
		Then: func(cx *core.Scope) core.Node {
			return d.BindPanel(core.View{
				Children: []core.Node{render(cx)},
			})
		},
	}
}
