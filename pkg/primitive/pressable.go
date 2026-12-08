package primitive

import "github.com/nsgo-dev/nsgo/core"

// Pressable returns v as a pressable part on core, what a button, a
// checkbox or a switch is: RoleButton unless v has a role, and a press
// target and Tab stop, which a pointer, Return and Space press, even
// without an OnPress of its own. Bind the part's handlers and states into
// v first.
func Pressable(v core.View) core.View {
	if v.Role == core.RoleNone {
		v.Role = core.RoleButton
	}
	if v.OnPress == nil {
		// A button stays a press target and keyboard stop without an
		// action; its look must not decide its behavior.
		v.OnPress = func(core.PressEvent) {}
	}
	return v
}

// CheckStates are what a two- or three-state control shows, a checkbox or
// a switch and its parts: its state and the field's. Every func may be nil.
type CheckStates struct {
	Checked, Indeterminate                func() bool
	Disabled, ReadOnly, Required, Invalid func() bool
}

// States returns the part states of the control's part: "indeterminate",
// "checked" or "unchecked" with the matching flag, "disabled" with its
// flag, "readonly", "required" and "invalid", and the slot when set.
func (c CheckStates) States(slot string) func() core.PartStates {
	on := func(fn func() bool) bool { return fn != nil && fn() }
	return func() core.PartStates {
		var s core.PartStates
		switch {
		case on(c.Indeterminate):
			s.Indeterminate = true
			s.Data = append(s.Data, DataIndeterminate)
		case on(c.Checked):
			s.Checked = true
			s.Data = append(s.Data, DataChecked)
		default:
			s.Data = append(s.Data, DataUnchecked)
		}
		if slot != "" {
			s.Data = append(s.Data, DataValue(DataSlot, slot))
		}
		for _, st := range []struct {
			on   func() bool
			name string
		}{{c.Disabled, DataDisabled}, {c.ReadOnly, DataReadOnly}, {c.Required, DataRequired}, {c.Invalid, DataInvalid}} {
			if on(st.on) {
				s.Data = append(s.Data, st.name)
			}
		}
		s.Disabled = on(c.Disabled)
		return s
	}
}
