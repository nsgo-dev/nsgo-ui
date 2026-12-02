package primitive

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// FieldContext is the form-field metadata a field provides to the controls
// rendered inside it: the visible label they are named by, a description and
// error message, and the invalid, required and disabled states they inherit.
// Component and the nsgoui wrappers read it with FieldOf, so a control nested
// in a field needs no label of its own. Every method is safe on a nil
// FieldContext and then leaves the control unchanged.
type FieldContext struct {
	// LabelRef is the field's visible label element controls are named by.
	LabelRef *core.Ref
	// ControlRef is the Ref the field's label activates; the first nested
	// control without its own Ref adopts it through ClaimRef.
	ControlRef *core.Ref
	// Label returns the field's name, the agent label of nested controls
	// without their own.
	Label func() string
	// Description returns the field's help text.
	Description func() string
	// Error returns the message shown while the field is invalid.
	Error func() string
	// Invalid forces the field invalid while it returns true and valid
	// while it returns false; nil follows its control's validation, shown
	// once its form had a submit attempt (FormControl.ShowsInvalid).
	Invalid func() bool
	// Required and Disabled report the field's states; a required field
	// whose control is empty fails with ValueMissing.
	Required func() bool
	Disabled func() bool
	// ReadOnly reports a field whose controls can be focused and read but
	// not changed.
	ReadOnly func() bool
	// Name is what the field's control submits its value under when it has
	// no name of its own.
	Name string
	// Constraints are the checks on the control's value.
	Constraints Constraints
	// Set marks the context of a group of fields, as field.FieldSet's: it
	// passes its disabled and read-only states down but has no label or
	// control of its own.
	Set bool

	claimed bool
	control *core.Signal[*FormControl]
	focused *core.Signal[bool]
}

var fieldKey = core.NewKey[*FieldContext]("nsgo-ui/primitive.field", nil)

// ProvideField makes f the FieldContext of cx and its descendants.
func ProvideField(cx *core.Scope, f *FieldContext) {
	if f.control == nil {
		f.control = core.NewSignal[*FormControl](cx, nil)
		f.focused = core.NewSignal(cx, false)
	}
	fieldKey.Provide(cx, f)
}

// FieldOf returns the FieldContext active at cx, or nil outside a field.
func FieldOf(cx *core.Scope) *FieldContext {
	if cx == nil {
		return nil
	}
	return fieldKey.Use(cx)
}

func call(fn func() bool) bool { return fn != nil && fn() }

func text(fn func() string) string {
	if fn == nil {
		return ""
	}
	return strings.TrimSpace(fn())
}

// LabelText returns the field's name.
func (f *FieldContext) LabelText() string {
	if f == nil {
		return ""
	}
	return text(f.Label)
}

// ErrorText returns the field's error message while it is invalid: its
// Error, or else its control's validation message.
func (f *FieldContext) ErrorText() string {
	if !f.IsInvalid() {
		return ""
	}
	if s := text(f.Error); s != "" {
		return s
	}
	return f.Validity().Message
}

// FormControl returns the field's control registered with RegisterValue,
// tracked inside reactive computations, or nil.
func (f *FieldContext) FormControl() *FormControl {
	if f == nil || f.control == nil {
		return nil
	}
	return f.control.Get()
}

// Validity returns what the field's control fails, tracked inside reactive
// computations.
func (f *FieldContext) Validity() Validity { return f.FormControl().Validity() }

// IsValid reports whether the field shows itself valid: Invalid returns
// false, or it follows validation and its form had a submit attempt its
// control passes.
func (f *FieldContext) IsValid() bool {
	switch {
	case f == nil || f.Set:
		return false
	case f.Invalid != nil:
		return !f.Invalid()
	}
	c := f.FormControl()
	return c.Form().Attempted() && c.Validity().Valid()
}

// IsFilled reports whether the field's control holds a value.
func (f *FieldContext) IsFilled() bool {
	c := f.FormControl()
	return c != nil && !c.Empty()
}

// IsFocused reports whether the keyboard focus is inside the field, as
// SetFocused records it.
func (f *FieldContext) IsFocused() bool { return f != nil && f.focused != nil && f.focused.Get() }

// SetFocused records whether the keyboard focus is inside the field.
func (f *FieldContext) SetFocused(focused bool) {
	if f != nil && f.focused != nil {
		f.focused.Set(focused)
	}
}

// PartStates returns the styling states of the field's parts: Disabled,
// Invalid and Focused, both as those flags and as the data states
// "disabled", "invalid" and "focused", and the data states "valid",
// "filled", "required" and "readonly".
func (f *FieldContext) PartStates() core.PartStates {
	if f == nil {
		return core.PartStates{}
	}
	ps := core.PartStates{Disabled: f.IsDisabled(), Invalid: f.IsInvalid(), Focused: f.IsFocused()}
	for _, s := range []struct {
		on   bool
		name string
	}{
		{ps.Disabled, DataDisabled}, {ps.Invalid, DataInvalid}, {f.IsValid(), DataValid}, {ps.Focused, DataFocused},
		{f.IsFilled(), DataFilled}, {f.IsRequired(), DataRequired}, {f.IsReadOnly(), DataReadOnly},
	} {
		if s.on {
			ps.Data = append(ps.Data, s.name)
		}
	}
	return ps
}

// DescriptionText returns what assistive technology reads after a nested
// control's name: the field's description, then its error message while it
// is invalid.
func (f *FieldContext) DescriptionText() string {
	if f == nil {
		return ""
	}
	var parts []string
	for _, s := range []string{text(f.Description), f.ErrorText()} {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

// IsInvalid reports whether the field is invalid: as Invalid forces it, or
// else as its control shows its validation.
func (f *FieldContext) IsInvalid() bool {
	switch {
	case f == nil || f.Set:
		return false
	case f.Invalid != nil:
		return f.Invalid()
	}
	return f.FormControl().ShowsInvalid()
}

// IsRequired reports whether the field is required.
func (f *FieldContext) IsRequired() bool { return f != nil && call(f.Required) }

// IsDisabled reports whether the field is disabled.
func (f *FieldContext) IsDisabled() bool { return f != nil && call(f.Disabled) }

// IsReadOnly reports whether the field is read-only.
func (f *FieldContext) IsReadOnly() bool { return f != nil && call(f.ReadOnly) }

// AnyDisabled returns fn combined with the field's Disabled: either one
// returning true wins.
func (f *FieldContext) AnyDisabled(fn func() bool) func() bool {
	if f == nil {
		return fn
	}
	return Any(fn, f.Disabled)
}

// AnyInvalid returns fn combined with the field's Invalid.
func (f *FieldContext) AnyInvalid(fn func() bool) func() bool {
	if f == nil || f.Set {
		return fn
	}
	return Any(fn, f.IsInvalid)
}

// LabelledBy returns own, or the field's label when the control has neither
// own LabelledBy refs nor a label of its own (labelled).
func (f *FieldContext) LabelledBy(own []*core.Ref, labelled bool) []*core.Ref {
	if f == nil || f.LabelRef == nil || len(own) > 0 || labelled {
		return own
	}
	return []*core.Ref{f.LabelRef}
}

// LabelFallback returns the field's name for a control that has neither own
// LabelledBy refs nor a label of its own (labelled), or nil. It names the
// control in a field with no visible label part; LabelledBy's label element
// names it ahead of this once it shows.
func (f *FieldContext) LabelFallback(own []*core.Ref, labelled bool) func() string {
	if f == nil || f.Set || f.Label == nil || len(own) > 0 || labelled {
		return nil
	}
	return f.LabelText
}

// ClaimRef returns ref when it is non-nil. Otherwise the first control to
// claim the field gets ControlRef, so pressing the field's label focuses it,
// until cx is cleaned up; later claims get a new Ref.
func (f *FieldContext) ClaimRef(cx *core.Scope, ref *core.Ref) *core.Ref {
	if ref != nil {
		return ref
	}
	if f == nil || f.ControlRef == nil || f.claimed {
		return new(core.Ref)
	}
	f.claimed = true
	cx.Cleanup(func() { f.claimed = false })
	return f.ControlRef
}

// State adds the field's "required" and "invalid" states to a control's
// agent state while they hold.
func (f *FieldContext) State(st map[string]any) map[string]any {
	if f == nil {
		return st
	}
	if st == nil {
		st = map[string]any{}
	}
	if f.IsRequired() {
		st["required"] = true
	}
	if f.IsInvalid() {
		st["invalid"] = true
	}
	return st
}

// Control merges the field into a control's Part: it names the part by the
// field's label when the part has no label, and adds the field's disabled
// and invalid states and description.
func (f *FieldContext) Control(p Part) Part {
	if f == nil {
		return p
	}
	labelled := p.Label != "" || p.LabelFunc != nil
	if fn := f.LabelFallback(p.LabelledBy, labelled); fn != nil {
		p.LabelFunc = fn
	}
	p.LabelledBy = f.LabelledBy(p.LabelledBy, labelled)
	p.Disabled = f.AnyDisabled(p.Disabled)
	p.Invalid = f.AnyInvalid(p.Invalid)
	if f.ReadOnly != nil {
		p.ReadOnly = Any(p.ReadOnly, f.ReadOnly)
	}
	if p.Description == nil {
		p.Description = f.DescriptionText
	}
	return p
}
