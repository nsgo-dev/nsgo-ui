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
	// Invalid, Required and Disabled report the field's states.
	Invalid  func() bool
	Required func() bool
	Disabled func() bool
	// ReadOnly reports a field whose controls can be focused and read but
	// not changed.
	ReadOnly func() bool

	claimed bool
}

var fieldKey = core.NewKey[*FieldContext]("nsgo-ui/primitive.field", nil)

// ProvideField makes f the FieldContext of cx and its descendants.
func ProvideField(cx *core.Scope, f *FieldContext) { fieldKey.Provide(cx, f) }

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

// ErrorText returns the field's error message while it is invalid.
func (f *FieldContext) ErrorText() string {
	if !f.IsInvalid() {
		return ""
	}
	return text(f.Error)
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

// IsInvalid reports whether the field is invalid.
func (f *FieldContext) IsInvalid() bool { return f != nil && call(f.Invalid) }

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
	if f == nil {
		return fn
	}
	return Any(fn, f.Invalid)
}

// LabelledBy returns own, or the field's label when the control has neither
// own LabelledBy refs nor a label of its own (labelled).
func (f *FieldContext) LabelledBy(own []*core.Ref, labelled bool) []*core.Ref {
	if f == nil || f.LabelRef == nil || len(own) > 0 || labelled {
		return own
	}
	return []*core.Ref{f.LabelRef}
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
	p.LabelledBy = f.LabelledBy(p.LabelledBy, p.Label != "" || p.LabelFunc != nil)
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
