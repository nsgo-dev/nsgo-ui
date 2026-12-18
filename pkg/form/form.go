// Package form is a headless form: a Root that submits, resets and
// validates the controls inside it, with Submit and ResetButton parts.
//
//	form.Root{
//		OnSubmit: func(values form.Values, d *primitive.Details) { save(values) },
//		View: core.View{Label: "Account", Children: []core.Node{
//			field.Root{Name: "email", Label: "Email", Type: "email", Required: yes,
//				View: core.View{Children: []core.Node{
//					field.Label{}, nsgoui.Input{}, field.Error{},
//				}}},
//			field.Root{Name: "seats", Label: "Seats", Min: 1, Max: 10,
//				View: core.View{Children: []core.Node{field.Label{}, seatsInput}}},
//			form.Submit{View: core.View{Label: "Create"}},
//			form.ResetButton{View: core.View{Label: "Reset"}},
//		}},
//	}
//
// Every value control takes part: the headless components under their own
// Name or their field's, the nsgoui wrappers and field.Control under their
// field's. A submit, from Submit, Enter in a single-line text input, the
// Controller or the agent action "submit", first validates every control
// against its own checks and its field's constraints (primitive.Validity):
// when one fails, OnSubmit is not called and the first invalid control in
// tree order takes the focus. From that attempt on each field shows
// whether it is invalid and updates as its value changes, so field.Error
// appears. Otherwise OnSubmit gets the Values: one entry per value, in
// tree order, of the Go type the control holds; disabled controls submit
// nothing and read-only ones submit.
//
// A reset, from ResetButton, the Controller or the agent action "reset",
// puts every control back to its default value (its DefaultValue, or the
// value a controlled one had as it mounted) for behavior.ReasonReset,
// reporting a change only for values that differ, and hides validity until
// the next submit.
//
// The parts show their slot as data-slot: "form", "form-submit" and
// "form-reset"; Submit and ResetButton are pressable buttons on core.
//
// Root registers a "form" component agents act on with "submit", "reset"
// and "validate"; its controls report "invalid" with their "validity" keys
// once they show it.
package form

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo/core"
)

// Values are a submit's entries (primitive.FormValues).
type Values = primitive.FormValues

// Entry is one submitted value.
type Entry = primitive.FormEntry

// Validity is what a control's value fails.
type Validity = primitive.Validity

// ValidityKey names one failed constraint.
type ValidityKey = primitive.ValidityKey

// The validity keys.
const (
	ValueMissing    = primitive.ValueMissing
	TypeMismatch    = primitive.TypeMismatch
	PatternMismatch = primitive.PatternMismatch
	TooShort        = primitive.TooShort
	TooLong         = primitive.TooLong
	RangeUnderflow  = primitive.RangeUnderflow
	RangeOverflow   = primitive.RangeOverflow
	StepMismatch    = primitive.StepMismatch
	CustomError     = primitive.CustomError
	BadInput        = primitive.BadInput
)

// Root is a form. Its View is the form's element: View.Label names it for
// agents and View.Disabled disables every control inside it.
type Root struct {
	View core.View
	// OnSubmit receives the values of a submit no control blocked; its
	// Details, for behavior.ReasonSubmit, tell who submitted and cannot be
	// canceled.
	OnSubmit func(values Values, details *primitive.Details)
	// OnReset runs before a reset; Details.Cancel keeps every value.
	OnReset func(details *primitive.Details)
	// Errors returns messages by control name, as a server's: the named
	// control fails with CustomError and shows the message until its value
	// changes or Errors returns new messages.
	Errors func() map[string]string
	// Controller, when set, submits, resets and validates from outside.
	Controller *Controller
}

// Controller submits, resets and validates a mounted Root from outside it.
type Controller struct {
	primitive.Controller[*primitive.FormContext]
}

// NewController returns a controller to pass in Root.Controller.
func NewController() *Controller { return &Controller{} }

func (c *Controller) form() *primitive.FormContext {
	if c == nil {
		return nil
	}
	f, _ := c.API()
	return f
}

// run calls fn on the mounted form as application code
// (agent.SourceProgrammatic), or as the agent inside an agent action.
func (c *Controller) run(fn func(*primitive.FormContext) bool) bool {
	f := c.form()
	if f == nil {
		return false
	}
	ok := false
	src := agent.Source(f.Scope())
	if src != agent.SourceAgent {
		src = agent.SourceProgrammatic
	}
	agent.WithSource(f.Scope(), src, func() { ok = fn(f) })
	return ok
}

// Submit submits the form as Submit's press does and reports whether
// OnSubmit got the values.
func (c *Controller) Submit() bool { return c.run((*primitive.FormContext).Submit) }

// Reset resets the form and reports false when OnReset canceled it or no
// form is mounted.
func (c *Controller) Reset() bool { return c.run((*primitive.FormContext).Reset) }

// Values returns what a submit would send.
func (c *Controller) Values() Values { return c.form().Values() }

// Validate returns the validity of every invalid control by name, without
// showing it.
func (c *Controller) Validate() map[string]Validity {
	out := map[string]Validity{}
	for _, fc := range c.form().Invalid() {
		out[fc.Name()] = fc.Validity()
	}
	return out
}

var rootKey = core.NewKey[*primitive.FormContext]("nsgo-ui/form.root", nil)

// Render implements core.Node.
func (r Root) Render(cx *core.Scope) core.Node {
	v := r.View
	v.Ref = primitive.RefOr(v.Ref)
	comp := primitive.New(cx, primitive.Spec{
		Kind:      "form",
		Slot:      primitive.Slot("form", ""),
		Label:     v.Label,
		LabelFunc: v.LabelFunc,
		Ref:       v.Ref,
		Disabled:  v.Disabled,
	})
	f := primitive.NewForm(cx, primitive.FormOptions{OnSubmit: r.OnSubmit, OnReset: r.OnReset, Errors: r.Errors})
	primitive.ProvideForm(cx, f)
	rootKey.Provide(cx, f)
	if r.Controller != nil {
		r.Controller.Attach(cx, f)
	}
	if v.Disabled != nil {
		primitive.ProvideField(cx, &primitive.FieldContext{Set: true,
			Disabled: primitive.FieldOf(cx).AnyDisabled(v.Disabled), ReadOnly: parentReadOnly(cx)})
	}
	comp.SetState(func() map[string]any { return map[string]any{"attempted": f.Attempted()} })
	comp.Action("submit", func([]any) (any, error) {
		if !f.Submit() {
			return nil, invalidError(f)
		}
		return valuesView(core.Untracked(cx, f.Values)), nil
	})
	comp.Action("reset", func([]any) (any, error) {
		if !f.Reset() {
			return nil, primitive.ErrCanceled
		}
		return nil, nil
	})
	comp.Action("validate", func([]any) (any, error) {
		var out []map[string]any
		for _, fc := range core.Untracked(cx, f.Invalid) {
			out = append(out, invalidView(fc))
		}
		return out, nil
	})
	return comp.Root(v)
}

func parentReadOnly(cx *core.Scope) func() bool {
	if f := primitive.FieldOf(cx); f != nil {
		return f.ReadOnly
	}
	return nil
}

func keysOf(v Validity) []string {
	out := make([]string, len(v.Keys))
	for i, k := range v.Keys {
		out[i] = string(k)
	}
	return out
}

func invalidView(fc *primitive.FormControl) map[string]any {
	v := fc.Validity()
	m := map[string]any{"name": fc.Name(), "label": fc.Label(), "validity": keysOf(v)}
	if v.Message != "" {
		m["message"] = v.Message
	}
	return m
}

func invalidError(f *primitive.FormContext) error {
	var parts []string
	for _, fc := range f.Invalid() {
		parts = append(parts, fmt.Sprintf("%s (%s)", fc.Label(), strings.Join(keysOf(fc.Validity()), ", ")))
	}
	return fmt.Errorf("the form has invalid fields: %s", strings.Join(parts, "; "))
}

func valuesView(values Values) []map[string]any {
	out := make([]map[string]any, len(values))
	for i, e := range values {
		out[i] = map[string]any{"name": e.Name, "value": e.Value}
	}
	return out
}

func use(cx *core.Scope, part string) *primitive.FormContext {
	f := rootKey.Use(cx)
	if f == nil {
		panic("form." + part + " must be rendered inside form.Root")
	}
	return f
}

// Submit is a button submitting the form for behavior.ReasonSubmit. Name it
// with View.Label or Children.
type Submit struct {
	View core.View
}

// Render implements core.Node.
func (s Submit) Render(cx *core.Scope) core.Node {
	f := use(cx, "Submit")
	return button(cx, s.View, "submit", func() { f.Submit() })
}

// ResetButton is a button resetting the form for behavior.ReasonReset.
// Name it with View.Label or Children.
type ResetButton struct {
	View core.View
}

// Render implements core.Node.
func (b ResetButton) Render(cx *core.Scope) core.Node {
	f := use(cx, "ResetButton")
	return button(cx, b.View, "reset", func() { f.Reset() })
}

// button renders v, the form's part, as a pressable button running run
// when pressed.
func button(cx *core.Scope, v core.View, part string, run func()) core.Node {
	return primitive.Part{
		Slot:    primitive.Slot("form", part),
		Scope:   cx,
		OnPress: func(core.PressEvent) { run() },
	}.Bind(primitive.Pressable(v))
}
