// Package field is a headless form field: a Root that gives the controls
// inside it a visible Label, a Description and an Error message, and the
// field's invalid, required and disabled states.
//
//	field.Root{
//		Label:       "Email",
//		Description: "We never share it.",
//		Error:       "Enter a valid address.",
//		Invalid:     invalid.Get,
//		Required:    func() bool { return true },
//		View: core.View{Children: []core.Node{
//			field.Label{},
//			nsgoui.Input{Value: email.Get, OnChange: email.Set},
//			field.Description{},
//			field.Error{},
//		}},
//	}
//
// The label string is written once on Root: Label, Description and Error
// render Root's text when they have no Children, and every nested control
// without a label of its own, whether an nsgoui wrapper, a headless
// component or a control assembled on primitive, is named by the Label for
// assistive technology and by Root's label for agents. Nested controls also
// become disabled and invalid with the field and report "required" and
// "invalid" in their agent state. Root itself registers no agent component:
// the control it labels is what agents address. For the same reason Root's
// name and states are its own fields rather than View.Label and
// View.Disabled: its element is not the control they name.
//
// Inside a form.Root a field also validates its control: Name is what the
// control submits under when it has no Name of its own, and Required,
// Type, Pattern, MinLength, MaxLength, Min, Max, Step and Validate are its
// constraints. With Invalid nil the field shows invalid once the form had
// a submit attempt the control fails, and updates as the value changes;
// Error with Match shows for one primitive.ValidityKey. The field's parts
// carry its part states: Disabled, Invalid and Focused, and the data
// states "disabled", "invalid", "valid", "focused", "filled", "required"
// and "readonly".
//
// The parts show their slot as data-slot: "field" for Root, then
// "field-label", "field-description", "field-error", "field-group" and
// "field-control"; "fieldset" for FieldSet and "fieldset-legend", which
// show "disabled" while the set is.
//
// FieldSet groups fields under a Legend, disabling or making read-only
// every control inside it; Group holds several controls of one field
// under its label; Control wires a custom control as the field's control.
package field

import (
	"reflect"
	"regexp"
	"slices"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Root provides a primitive.FieldContext to the controls in View. A Root
// nested in another field inherits its disabled state.
type Root struct {
	// Label and LabelFunc are the field's name.
	Label     string
	LabelFunc func() string
	// Description and DescriptionFunc are the field's help text.
	Description     string
	DescriptionFunc func() string
	// Error and ErrorFunc are the message shown while the field is
	// invalid; empty shows the control's validation message, Validate's
	// or the form's error.
	Error     string
	ErrorFunc func() string
	// Invalid is tri-state: nil follows validation, showing the field
	// invalid once its form had a submit attempt its control fails, and a
	// func forces the field invalid while it returns true and valid while
	// it returns false.
	Invalid func() bool
	// Required makes an empty control fail with ValueMissing; Disabled
	// disables the field's controls, which then submit nothing.
	Required func() bool
	Disabled func() bool
	// Name is what the field's control submits its value under when the
	// control has no Name of its own.
	Name string
	// Type checks the control's text: "email", "url" or "number".
	Type string
	// Pattern must match the control's whole text.
	Pattern *regexp.Regexp
	// MinLength and MaxLength bound the text's length in runes, or the
	// number of values of a control holding several; 0 checks nothing.
	MinLength, MaxLength int
	// Min and Max bound a number; leaving both 0 checks no range, and
	// math.Inf or NaN opens one side. Step is the grid it must be on,
	// starting at a finite Min; 0 checks nothing.
	Min, Max, Step float64
	// Validate returns an error message for the control's value, given
	// every value of the form, or "" when it is valid (CustomError).
	Validate func(value any, values primitive.FormValues) string
	// ReadOnly makes the field's controls read-only: focusable and
	// submitted but not changeable. A nested field inherits it.
	ReadOnly func() bool
	// ControlRef is the Ref the Label activates. The first nested control
	// without its own Ref adopts it; pass the control's Ref here when it
	// has one. A new Ref is created when nil.
	ControlRef *core.Ref
	// View is the field's element; its Children hold the parts and controls.
	View core.View
}

func textOf(s string, fn func() string) func() string {
	return func() string {
		if fn != nil {
			if v := fn(); v != "" {
				return v
			}
		}
		return s
	}
}

// Render implements core.Node.
func (r Root) Render(cx *core.Scope) core.Node {
	f := &primitive.FieldContext{
		LabelRef:    new(core.Ref),
		ControlRef:  primitive.RefOr(r.ControlRef),
		Label:       textOf(r.Label, r.LabelFunc),
		Description: textOf(r.Description, r.DescriptionFunc),
		Error:       textOf(r.Error, r.ErrorFunc),
		Invalid:     r.Invalid,
		Required:    r.Required,
		Disabled:    primitive.FieldOf(cx).AnyDisabled(r.Disabled),
		ReadOnly:    primitive.Any(r.ReadOnly, parentReadOnly(cx)),
		Name:        r.Name,
		Constraints: primitive.Constraints{
			Type: r.Type, Pattern: r.Pattern, MinLength: r.MinLength, MaxLength: r.MaxLength,
			Min: r.Min, Max: r.Max, Step: r.Step, Validate: r.Validate,
		},
	}
	primitive.ProvideField(cx, f)
	return bindStates(f, r.View, "", true)
}

// bindStates gives v, the field's part, its slot and the field's part
// states and, for the field's element (within), tracks the keyboard focus
// inside it.
func bindStates(f *primitive.FieldContext, v core.View, part string, within bool) core.View {
	v.PartStates = merge(primitive.MergeStates(primitive.SlotStates(primitive.Slot("field", part)), f.PartStates), v.PartStates)
	if within {
		v.OnFocusIn = primitive.Chain0(func() { f.SetFocused(true) }, v.OnFocusIn)
		v.OnFocusOut = primitive.Chain0(func() { f.SetFocused(false) }, v.OnFocusOut)
	}
	return v
}

func merge(a, b func() core.PartStates) func() core.PartStates {
	if b == nil {
		return a
	}
	return func() core.PartStates {
		x, y := a(), b()
		x.Checked = x.Checked || y.Checked
		x.Indeterminate = x.Indeterminate || y.Indeterminate
		x.Selected = x.Selected || y.Selected
		x.Disabled = x.Disabled || y.Disabled
		x.Invalid = x.Invalid || y.Invalid
		x.Focused = x.Focused || y.Focused
		x.Data = append(slices.Clip(x.Data), y.Data...)
		return x
	}
}

func use(cx *core.Scope, part string) *primitive.FieldContext {
	f := primitive.FieldOf(cx)
	if f == nil || f.Set {
		panic("field." + part + " must be rendered inside field.Root")
	}
	return f
}

func withText(v core.View, fn func() string) core.View {
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{ContentFunc: fn}}
	}
	return v
}

// Label is the field's visible label. It names the field's controls and,
// pressed, focuses and activates the control holding Root.ControlRef. It
// renders Root's label when its View has no Children. Render it before the
// controls when it has its own Ref.
type Label struct {
	View core.View
}

// Render implements core.Node.
func (l Label) Render(cx *core.Scope) core.Node {
	f := use(cx, "Label")
	v := l.View
	if v.Ref == nil {
		v.Ref = f.LabelRef
	} else {
		f.LabelRef = v.Ref
	}
	if v.LabelFor == nil {
		v.LabelFor = f.ControlRef
	}
	return withText(bindStates(f, v, "label", false), f.LabelText)
}

// Description is the field's help text, read after nested controls' names.
// It renders Root's description when its View has no Children.
type Description struct {
	View core.View
}

// Render implements core.Node.
func (d Description) Render(cx *core.Scope) core.Node {
	f := use(cx, "Description")
	return withText(bindStates(f, d.View, "description", false), f.Description)
}

// Error is the field's error message, mounted only while the field is
// invalid and read after nested controls' names then. It renders Root's
// error, or else the control's validation message, when its View has no
// Children. With Match it is mounted only while the field is invalid and
// its control fails that key, so a field can hold one Error per key.
type Error struct {
	Match primitive.ValidityKey
	View  core.View
}

// Render implements core.Node.
func (e Error) Render(cx *core.Scope) core.Node {
	f := use(cx, "Error")
	when := f.IsInvalid
	if e.Match != "" {
		when = func() bool { return f.IsInvalid() && f.Validity().Has(e.Match) }
	}
	return core.Show{When: when, Then: func(*core.Scope) core.Node {
		return withText(bindStates(f, e.View, "error", false), f.ErrorText)
	}}
}

// Group holds several controls of one field, as a radio group's options
// with a hint, under the field's label: a RoleGroup named by the Label
// with the field's part states.
type Group struct {
	View core.View
}

// Render implements core.Node.
func (g Group) Render(cx *core.Scope) core.Node {
	f := use(cx, "Group")
	v := g.View
	if v.Role == core.RoleNone {
		v.Role = core.RoleGroup
	}
	v.LabelledBy = f.LabelledBy(v.LabelledBy, v.Label != "" || v.LabelFunc != nil)
	v.Disabled = f.AnyDisabled(v.Disabled)
	return bindStates(f, v, "group", false)
}

// Control wires a custom control, one that is neither a headless component
// nor an nsgoui wrapper, as the field's control: View is the control's
// element, named by the field's Label and taking its description, disabled
// and invalid states, part states and ControlRef, and Value is the value
// the form submits, resets and validates.
//
// A form reset calls OnValueChange with the value Value had when Control
// mounted, for behavior.ReasonReset, unless Value already holds it.
type Control struct {
	// Name overrides Root's Name.
	Name string
	// Value returns the control's value, tracked inside reactive
	// computations.
	Value func() any
	// OnValueChange stores a value a form reset asks for.
	OnValueChange func(value any, details *primitive.Details)
	// Empty reports a value a required field misses; nil treats "", NaN,
	// nil, false and an empty slice as empty.
	Empty func() bool
	View  core.View
}

// Render implements core.Node.
func (c Control) Render(cx *core.Scope) core.Node {
	f := use(cx, "Control")
	ref := f.ClaimRef(cx, c.View.Ref)
	value := c.Value
	if value == nil {
		value = func() any { return nil }
	}
	initial := core.Untracked(cx, value)
	primitive.RegisterValue(cx, primitive.FormValue{
		Name:     c.Name,
		Value:    value,
		Empty:    c.Empty,
		Ref:      ref,
		Disabled: f.IsDisabled,
		Reset: func() bool {
			if reflect.DeepEqual(core.Untracked(cx, value), initial) || c.OnValueChange == nil {
				return false
			}
			d := primitive.NewDetails(cx, behavior.ReasonReset)
			c.OnValueChange(initial, d)
			return !d.Canceled()
		},
	})
	p := primitive.Part{Slot: primitive.Slot("field", "control"), Scope: cx, Ref: ref, PartStates: f.PartStates}
	return f.Control(p).Bind(c.View)
}

// FieldSet groups fields under a Legend: disabling it disables every field
// and control inside it, which then submit nothing, and a read-only set
// makes them read-only. Its element is a RoleGroup named by Label, or else
// by the Legend, and Label is the agent section of the components inside.
type FieldSet struct {
	// Label and LabelFunc are the set's name, the text Legend renders.
	Label     string
	LabelFunc func() string
	Disabled  func() bool
	ReadOnly  func() bool
	View      core.View
}

type fieldSet struct {
	legend   *core.Ref
	label    func() string
	disabled func() bool
}

var setKey = core.NewKey[*fieldSet]("nsgo-ui/field.set", nil)

// Render implements core.Node.
func (s FieldSet) Render(cx *core.Scope) core.Node {
	parent := primitive.FieldOf(cx)
	f := &primitive.FieldContext{
		Set:      true,
		Disabled: parent.AnyDisabled(s.Disabled),
		ReadOnly: primitive.Any(s.ReadOnly, parentReadOnly(cx)),
	}
	primitive.ProvideField(cx, f)
	fs := &fieldSet{legend: new(core.Ref), label: textOf(s.Label, s.LabelFunc), disabled: func() bool { return f.IsDisabled() }}
	setKey.Provide(cx, fs)
	agent.ProvideSection(cx, s.Label)
	v := s.View
	if v.Role == core.RoleNone {
		v.Role = core.RoleGroup
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		if s.Label != "" || s.LabelFunc != nil {
			v.LabelFunc = fs.label
		} else {
			v.LabelledBy = []*core.Ref{fs.legend}
		}
	}
	v.PartStates = merge(fs.states(""), v.PartStates)
	return v
}

// states returns the part states of the set's part: its slot, and
// disabled while the set is.
func (fs *fieldSet) states(part string) func() core.PartStates {
	slot := primitive.DataValue(primitive.DataSlot, primitive.Slot("fieldset", part))
	return func() core.PartStates {
		st := core.PartStates{Disabled: fs.disabled(), Data: []string{slot}}
		if st.Disabled {
			st.Data = append(st.Data, primitive.DataDisabled)
		}
		return st
	}
}

// Legend is a FieldSet's visible name. It renders the set's Label when its
// View has no Children.
type Legend struct {
	View core.View
}

// Render implements core.Node.
func (l Legend) Render(cx *core.Scope) core.Node {
	fs := setKey.Use(cx)
	if fs == nil {
		panic("field.Legend must be rendered inside field.FieldSet")
	}
	v := l.View
	if v.Ref == nil {
		v.Ref = fs.legend
	}
	v.PartStates = merge(fs.states("legend"), v.PartStates)
	return withText(v, fs.label)
}

func parentReadOnly(cx *core.Scope) func() bool {
	if f := primitive.FieldOf(cx); f != nil {
		return f.ReadOnly
	}
	return nil
}
