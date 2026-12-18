package primitive

import (
	"fmt"
	"math"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo/core"
)

// ValidityKey names one constraint a control's value fails.
type ValidityKey string

// The validity keys a FormControl reports.
const (
	// ValueMissing is a required field without a value: empty text, an
	// empty number, no selection, no tokens, no one-time code, an
	// unchecked switch or checkbox.
	ValueMissing ValidityKey = "valueMissing"
	// TypeMismatch is text that is not of the field's Type ("email", "url",
	// "number").
	TypeMismatch ValidityKey = "typeMismatch"
	// PatternMismatch is text the field's Pattern does not match whole.
	PatternMismatch ValidityKey = "patternMismatch"
	// TooShort and TooLong are text shorter than MinLength or longer than
	// MaxLength runes, or fewer or more values than those of a control
	// holding several, and a one-time code with empty slots.
	TooShort ValidityKey = "tooShort"
	TooLong  ValidityKey = "tooLong"
	// RangeUnderflow and RangeOverflow are a number below Min or above Max.
	RangeUnderflow ValidityKey = "rangeUnderflow"
	RangeOverflow  ValidityKey = "rangeOverflow"
	// StepMismatch is a number off the Step grid starting at Min.
	StepMismatch ValidityKey = "stepMismatch"
	// CustomError is a message from the field's Validate or the form's
	// Errors.
	CustomError ValidityKey = "customError"
	// BadInput is a value the control cannot read, as a date with some of
	// its segments empty, or one it cannot take, as an unavailable date.
	BadInput ValidityKey = "badInput"
)

// Validity is what a control's value fails: no keys when it is valid.
type Validity struct {
	// Keys are the failed constraints, in the order of the constants.
	Keys []ValidityKey
	// Message is the field's Validate message or the form's error for the
	// control, empty for the other keys.
	Message string
}

// Valid reports whether no constraint fails.
func (v Validity) Valid() bool { return len(v.Keys) == 0 }

// Has reports whether k fails.
func (v Validity) Has(k ValidityKey) bool { return slices.Contains(v.Keys, k) }

// FormEntry is one submitted value: a control's name and a value of the Go
// type the control holds (string, float64, bool, a listbox's key, ...).
type FormEntry struct {
	Name  string
	Value any
}

// FormValues are a form's submitted entries in tree order, one per value of
// a control holding several.
type FormValues []FormEntry

// Get returns the first value submitted under name, or nil.
func (v FormValues) Get(name string) any {
	for _, e := range v {
		if e.Name == name {
			return e.Value
		}
	}
	return nil
}

// All returns every value submitted under name.
func (v FormValues) All(name string) []any {
	var out []any
	for _, e := range v {
		if e.Name == name {
			out = append(out, e.Value)
		}
	}
	return out
}

// String returns the first value submitted under name as text: a string
// as it is, a number in its shortest form, anything else formatted as
// fmt.Sprint does, and "" when nothing is.
func (v FormValues) String(name string) string {
	switch x := v.Get(name).(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

// Has reports whether anything is submitted under name.
func (v FormValues) Has(name string) bool {
	return slices.ContainsFunc(v, func(e FormEntry) bool { return e.Name == name })
}

// Constraints are the checks a field puts on its control's value. An empty
// value that is not required skips them.
type Constraints struct {
	// Type checks text: "email" for an address, "url" for an absolute URL,
	// "number" for a number, which Min, Max and Step then check.
	Type string
	// Pattern must match the whole text.
	Pattern *regexp.Regexp
	// MinLength and MaxLength bound the text's length in runes, or the
	// number of values of a control holding several; 0 checks nothing.
	MinLength, MaxLength int
	// Min and Max bound a number. Leaving both 0 checks no range, and
	// math.Inf or NaN opens one side.
	Min, Max float64
	// Step is the grid a number must be on, starting at a finite Min, else
	// at 0; 0 checks nothing.
	Step float64
	// Validate returns an error message for value, the control's value,
	// with every value of the form, or "" when it is valid.
	Validate func(value any, values FormValues) string
}

// FormValue is what a control registers with RegisterValue: the value it
// takes part in its form and field with.
type FormValue struct {
	// Name is the control's own name; empty takes its field's Name. A
	// control without a name is validated but submits nothing.
	Name string
	// Value returns the control's value, tracked inside reactive
	// computations.
	Value func() any
	// Entries returns the values submitted; nil submits the value, each
	// element of a slice, and nothing for nil or NaN.
	Entries func() []any
	// Empty reports a value a required field misses; nil treats "", NaN,
	// nil, false and an empty slice as empty.
	Empty func() bool
	// Check returns the constraints the control itself finds failing, such
	// as a one-time code with empty slots.
	Check func() []ValidityKey
	// Reset puts the default value back for behavior.ReasonReset and
	// reports whether it changed (State.Reset).
	Reset func() bool
	// Flush commits a draft the control holds, as a number input's typed
	// text, for behavior.ReasonSubmit before a submit validates the value.
	Flush func()
	// Ref is the element Focus focuses; Focus overrides it.
	Ref   *core.Ref
	Focus func()
	// Disabled reports a control that submits nothing and is not validated.
	Disabled func() bool
}

// FormOptions configures a FormContext.
type FormOptions struct {
	// OnSubmit receives the values of a submit no control blocked, with
	// Details for behavior.ReasonSubmit that cannot be canceled.
	OnSubmit func(values FormValues, details *Details)
	// OnReset runs before a reset; Details.Cancel keeps every value.
	OnReset func(details *Details)
	// Errors returns messages by control name, as a server's: the named
	// control fails with CustomError and the message until its value
	// changes or Errors returns new messages.
	Errors func() map[string]string
}

// FormContext is a form: the controls registered with RegisterValue below
// it, their submission, reset and validation. A form.Root provides it;
// ProvideForm makes one for a custom form.
type FormContext struct {
	cx        *core.Scope
	opts      FormOptions
	controls  []*FormControl
	changed   *core.Signal[int]
	attempted *core.Signal[bool]
	cleared   *core.Signal[map[string]bool]
	// blocked is the control the last failed submit focused.
	blocked *FormControl
}

var formKey = core.NewKey[*FormContext]("nsgo-ui/primitive.form", nil)

// NewForm creates a FormContext owned by cx.
func NewForm(cx *core.Scope, opts FormOptions) *FormContext {
	f := &FormContext{
		cx:        cx,
		opts:      opts,
		changed:   core.NewSignal(cx, 0),
		attempted: core.NewSignal(cx, false),
		cleared:   core.NewSignalFunc(cx, map[string]bool{}, func(a, b map[string]bool) bool { return false }),
	}
	if opts.Errors != nil {
		cx.Effect(func() {
			opts.Errors()
			cx.Untrack(func() { f.cleared.Set(map[string]bool{}) })
		})
	}
	return f
}

// Scope returns the scope owning f.
func (f *FormContext) Scope() *core.Scope { return f.cx }

// ProvideForm makes f the form of cx and its descendants.
func ProvideForm(cx *core.Scope, f *FormContext) { formKey.Provide(cx, f) }

// FormOf returns the FormContext active at cx, or nil outside a form.
func FormOf(cx *core.Scope) *FormContext {
	if cx == nil {
		return nil
	}
	return formKey.Use(cx)
}

// Attempted reports whether a submit was attempted since the form mounted
// or was last reset: from then on its controls show their validity.
func (f *FormContext) Attempted() bool { return f != nil && f.attempted.Get() }

// Controls returns the registered controls in tree order.
func (f *FormContext) Controls() []*FormControl {
	if f == nil {
		return nil
	}
	f.changed.Get()
	out := slices.Clone(f.controls)
	slices.SortStableFunc(out, func(a, b *FormControl) int {
		switch ra, rb := a.spec.Ref, b.spec.Ref; {
		case ra == nil || rb == nil:
			return 0
		case ra.Before(rb):
			return -1
		case rb.Before(ra):
			return 1
		}
		return 0
	})
	return out
}

// Values returns what a submit would send: the entries of every enabled
// control with a name, in tree order, tracked inside reactive computations.
func (f *FormContext) Values() FormValues {
	var out FormValues
	for _, c := range f.Controls() {
		name := c.Name()
		if name == "" || c.Disabled() {
			continue
		}
		for _, v := range c.entries() {
			out = append(out, FormEntry{Name: name, Value: v})
		}
	}
	return out
}

// Invalid returns the enabled controls whose value fails a constraint, in
// tree order, whether or not they show it yet.
func (f *FormContext) Invalid() []*FormControl {
	var out []*FormControl
	for _, c := range f.Controls() {
		if !c.Validity().Valid() {
			out = append(out, c)
		}
	}
	return out
}

// Submit attempts a submit for behavior.ReasonSubmit: every control shows
// its validity from now on, and when one is invalid the first in tree
// order takes the focus and OnSubmit is not called. It reports whether
// OnSubmit got the values.
func (f *FormContext) Submit() bool {
	if f == nil {
		return false
	}
	for _, c := range core.Untracked(f.cx, f.Controls) {
		if c.spec.Flush != nil {
			c.spec.Flush()
		}
	}
	f.attempted.Set(true)
	f.blocked = nil
	if inv := core.Untracked(f.cx, f.Invalid); len(inv) > 0 {
		// After the event, as a press moves the focus first; EnterSubmit
		// focuses again once Enter blurs the input.
		f.blocked = inv[0]
		f.cx.Post(inv[0].Focus)
		return false
	}
	values := core.Untracked(f.cx, f.Values)
	if f.opts.OnSubmit != nil {
		d := NewDetails(f.cx, behavior.ReasonSubmit)
		d.commit = true
		f.opts.OnSubmit(values, d)
	}
	return true
}

// Reset puts every control back to its default value for
// behavior.ReasonReset, hides their validity until the next submit and
// clears the form's Errors. It reports false when OnReset canceled it.
func (f *FormContext) Reset() bool {
	if f == nil || !Dispatch(f.cx, behavior.ReasonReset, f.opts.OnReset) {
		return false
	}
	for _, c := range core.Untracked(f.cx, f.Controls) {
		if c.spec.Reset != nil {
			c.spec.Reset()
		}
	}
	f.attempted.Set(false)
	if f.opts.Errors != nil {
		cleared := map[string]bool{}
		for name := range core.Untracked(f.cx, f.opts.Errors) {
			cleared[name] = true
		}
		f.cleared.Set(cleared)
	}
	return true
}

func (f *FormContext) serverError(name string) string {
	if f == nil || f.opts.Errors == nil || name == "" || f.cleared.Get()[name] {
		return ""
	}
	return strings.TrimSpace(f.opts.Errors()[name])
}

func (f *FormContext) clearError(name string) {
	if f == nil || f.opts.Errors == nil || name == "" {
		return
	}
	cleared := f.cleared.GetUntracked()
	if cleared[name] {
		return
	}
	next := map[string]bool{name: true}
	for k := range cleared {
		next[k] = true
	}
	f.cleared.Set(next)
}

// FormControl is a control registered with its form and field: its name,
// submitted entries, validity, reset and focus. Every method is safe on a
// nil FormControl, a control outside any form and field.
type FormControl struct {
	cx    *core.Scope
	form  *FormContext
	field *FieldContext
	outer *FieldContext
	spec  FormValue
}

// RegisterValue registers the value v describes with the form and field
// active at cx until cx is cleaned up, so the form submits, resets and
// validates it and the field shows its validity. The first control
// registered in a field is the field's control. It returns nil outside any
// form and field.
func RegisterValue(cx *core.Scope, v FormValue) *FormControl {
	form, field := FormOf(cx), FieldOf(cx)
	outer := field
	if field != nil && field.Set {
		field = nil
	}
	if form == nil && field == nil {
		return nil
	}
	if v.Value == nil {
		v.Value = func() any { return nil }
	}
	c := &FormControl{cx: cx, form: form, field: field, outer: outer, spec: v}
	if form != nil {
		form.controls = append(form.controls, c)
		form.changed.Set(form.changed.GetUntracked() + 1)
		cx.Cleanup(func() {
			form.controls = slices.DeleteFunc(form.controls, func(x *FormControl) bool { return x == c })
			form.changed.Set(form.changed.GetUntracked() + 1)
		})
		if form.opts.Errors != nil {
			first := true
			cx.Effect(func() {
				v.Value()
				if first {
					first = false
					return
				}
				cx.Untrack(func() { form.clearError(c.Name()) })
			})
		}
	}
	if field != nil && field.control != nil && field.control.GetUntracked() == nil {
		field.control.Set(c)
		cx.Cleanup(func() {
			if field.control.GetUntracked() == c {
				field.control.Set(nil)
			}
		})
	}
	return c
}

// RegisterState registers s as c's value (RegisterValue): Value, Reset, Ref
// and Disabled default to s's value, s.Reset, c's root and c.Disabled. c
// then shows its validity and reports it to agents.
func RegisterState[T any](c *Component, s *State[T], v FormValue) *FormControl {
	if v.Value == nil {
		v.Value = func() any { return s.Get() }
	}
	if v.Reset == nil {
		v.Reset = s.Reset
	}
	if v.Ref == nil {
		v.Ref = c.Ref()
	}
	if v.Disabled == nil {
		v.Disabled = c.Disabled
	}
	fc := RegisterValue(c.cx, v)
	c.form = fc
	return fc
}

// Form returns the form c is registered with, or nil.
func (c *FormControl) Form() *FormContext {
	if c == nil {
		return nil
	}
	return c.form
}

// Name returns the control's own name, or else its field's.
func (c *FormControl) Name() string {
	switch {
	case c == nil:
		return ""
	case c.spec.Name != "":
		return c.spec.Name
	case c.field != nil:
		return c.field.Name
	}
	return ""
}

// Value returns the control's value, tracked inside reactive computations.
func (c *FormControl) Value() any {
	if c == nil {
		return nil
	}
	return c.spec.Value()
}

// Disabled reports a control that submits nothing and is not validated:
// its own Disabled or its field's.
func (c *FormControl) Disabled() bool {
	return c != nil && (call(c.spec.Disabled) || c.outer.IsDisabled())
}

// Label returns the control's field label, or else its name, for messages
// naming it.
func (c *FormControl) Label() string {
	if l := c.field.LabelText(); l != "" {
		return l
	}
	return c.Name()
}

// Empty reports whether the value is one a required field misses.
func (c *FormControl) Empty() bool {
	if c == nil {
		return true
	}
	if c.spec.Empty != nil {
		return c.spec.Empty()
	}
	return emptyValue(c.spec.Value())
}

func (c *FormControl) entries() []any {
	if c.spec.Entries != nil {
		return c.spec.Entries()
	}
	return entriesOf(c.spec.Value())
}

// Validity returns what the value fails, tracked inside reactive
// computations. A disabled control is valid.
func (c *FormControl) Validity() Validity {
	if c == nil || c.Disabled() {
		return Validity{}
	}
	var (
		keys []ValidityKey
		msg  string
	)
	if c.spec.Check != nil {
		keys = append(keys, c.spec.Check()...)
	}
	f := c.field
	if c.Empty() {
		if f.IsRequired() {
			keys = append(keys, ValueMissing)
		}
	} else if f != nil {
		value := c.spec.Value()
		keys = append(keys, f.Constraints.check(value)...)
		if f.Constraints.Validate != nil {
			if m := strings.TrimSpace(f.Constraints.Validate(value, c.form.Values())); m != "" {
				keys, msg = append(keys, CustomError), m
			}
		}
	}
	if m := c.form.serverError(c.Name()); m != "" {
		keys = append(keys, CustomError)
		if msg == "" {
			msg = m
		}
	}
	return Validity{Keys: ordered(keys), Message: msg}
}

// ShowsInvalid reports whether the control shows itself invalid: its form
// had a submit attempt and the value fails a constraint.
func (c *FormControl) ShowsInvalid() bool {
	return c != nil && c.form.Attempted() && !c.Validity().Valid()
}

// Invalid reports whether the control is invalid as people and agents see
// it: as its field shows it, or else as ShowsInvalid.
func (c *FormControl) Invalid() bool {
	switch {
	case c == nil:
		return false
	case c.field != nil:
		return c.field.IsInvalid()
	}
	return c.ShowsInvalid()
}

// Focus moves the keyboard focus to the control.
func (c *FormControl) Focus() {
	switch {
	case c == nil:
	case c.spec.Focus != nil:
		c.spec.Focus()
	case c.spec.Ref != nil:
		c.spec.Ref.Focus()
	}
}

// State adds "invalid" and the failing "validity" keys to a control's agent
// state while the control shows itself invalid.
func (c *FormControl) State(st map[string]any) map[string]any {
	if c == nil {
		return st
	}
	if st == nil {
		st = map[string]any{}
	}
	if core.Untracked(c.cx, c.Invalid) {
		st["invalid"] = true
		if v := core.Untracked(c.cx, c.Validity); !v.Valid() {
			keys := make([]string, len(v.Keys))
			for i, k := range v.Keys {
				keys[i] = string(k)
			}
			st["validity"] = keys
			if v.Message != "" {
				st["validationMessage"] = v.Message
			}
		}
	}
	return st
}

var keyOrder = []ValidityKey{ValueMissing, BadInput, TypeMismatch, PatternMismatch, TooShort, TooLong,
	RangeUnderflow, RangeOverflow, StepMismatch, CustomError}

func ordered(keys []ValidityKey) []ValidityKey {
	var out []ValidityKey
	for _, k := range keyOrder {
		if slices.Contains(keys, k) {
			out = append(out, k)
		}
	}
	return out
}

// emailRE is the address form an email input accepts.
var emailRE = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

func (k Constraints) check(value any) []ValidityKey {
	var keys []ValidityKey
	text, isText := value.(string)
	num, isNum := numberOf(value)
	if isText {
		switch k.Type {
		case "email":
			if !emailRE.MatchString(text) {
				keys = append(keys, TypeMismatch)
			}
		case "url":
			if u, err := url.Parse(text); err != nil || u.Scheme == "" || u.Host == "" && u.Opaque == "" {
				keys = append(keys, TypeMismatch)
			}
		case "number":
			if v, err := strconv.ParseFloat(strings.TrimSpace(text), 64); err == nil {
				num, isNum = v, true
			} else {
				keys = append(keys, TypeMismatch)
			}
		}
		if k.Pattern != nil {
			if loc := k.Pattern.FindStringIndex(text); loc == nil || loc[0] != 0 || loc[1] != len(text) {
				keys = append(keys, PatternMismatch)
			}
		}
	}
	n, counted := utf8.RuneCountInString(text), isText
	if !isText {
		n, counted = countOf(value)
	}
	if counted {
		if k.MinLength > 0 && n < k.MinLength {
			keys = append(keys, TooShort)
		}
		if k.MaxLength > 0 && n > k.MaxLength {
			keys = append(keys, TooLong)
		}
	}
	if isNum && !math.IsNaN(num) {
		lo, hi := k.Min, k.Max
		ranged := lo != 0 || hi != 0
		if ranged && !math.IsNaN(lo) && num < lo {
			keys = append(keys, RangeUnderflow)
		}
		if ranged && !math.IsNaN(hi) && num > hi {
			keys = append(keys, RangeOverflow)
		}
		if k.Step > 0 && !math.IsInf(k.Step, 0) {
			base := 0.0
			if ranged && !math.IsNaN(lo) && !math.IsInf(lo, 0) {
				base = lo
			}
			steps := (num - base) / k.Step
			if math.Abs(steps-math.Round(steps)) > 1e-9*math.Max(1, math.Abs(steps)) {
				keys = append(keys, StepMismatch)
			}
		}
	}
	return keys
}

func numberOf(v any) (float64, bool) {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint()), true
	}
	return 0, false
}

func countOf(v any) (int, bool) {
	if rv := reflect.ValueOf(v); rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		return rv.Len(), true
	}
	return 0, false
}

func emptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	}
	if n, ok := numberOf(v); ok {
		return math.IsNaN(n)
	}
	if n, ok := countOf(v); ok {
		return n == 0
	}
	return false
}

func entriesOf(v any) []any {
	if v == nil {
		return nil
	}
	if n, ok := numberOf(v); ok && math.IsNaN(n) {
		return nil
	}
	if _, ok := v.(string); !ok {
		if rv := reflect.ValueOf(v); rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
			out := make([]any, rv.Len())
			for i := range out {
				out[i] = rv.Index(i).Interface()
			}
			return out
		}
	}
	return []any{v}
}

// ImplicitSubmit submits the form around cx, as Enter in one of its
// single-line text inputs does, from the keyboard unless an agent is
// acting, and reports whether OnSubmit got the values.
func ImplicitSubmit(cx *core.Scope) bool {
	f := FormOf(cx)
	if f == nil {
		return false
	}
	ok := false
	if agent.Source(cx) == agent.SourceAgent {
		return f.Submit()
	}
	agent.WithSource(cx, agent.SourceKeyboard, func() { ok = f.Submit() })
	return ok
}

// EnterSubmit is Enter in a text input submitting the form around it. On
// platforms where Enter also blurs the input after submitting (every
// SubmitBehavior but core.SubmitBehaviorSubmit, in a single line), a
// blocked submit would leave the focus off the first invalid control when
// that control is the input; EnterSubmit focuses it again as the input
// blurs.
//
//	in, enter := primitive.BindEnterSubmit(cx, in)
//	in.OnSubmit = primitive.Chain(func(string) { enter.Submit() }, in.OnSubmit)
type EnterSubmit struct {
	cx      *core.Scope
	blurs   bool
	refocus *FormControl
}

// BindEnterSubmit returns in with its OnBlur chained to give the focus
// back after a blocked Submit, and the EnterSubmit its OnSubmit calls.
func BindEnterSubmit(cx *core.Scope, in core.Input) (core.Input, *EnterSubmit) {
	e := &EnterSubmit{cx: cx, blurs: blursOnSubmit(in)}
	in.OnBlur = Chain0(e.blurred, in.OnBlur)
	return in, e
}

// blursOnSubmit reports whether Return blurs in after submitting, as the
// platforms resolve its SubmitBehavior.
func blursOnSubmit(in core.Input) bool {
	switch in.SubmitBehavior {
	case core.SubmitBehaviorBlurAndSubmit:
		return true
	case core.SubmitBehaviorSubmit:
		return false
	}
	return !in.Multiline
}

// Submit submits the form as ImplicitSubmit does and reports whether
// OnSubmit got the values.
func (e *EnterSubmit) Submit() bool {
	e.refocus = nil
	ok := ImplicitSubmit(e.cx)
	if f := FormOf(e.cx); !ok && e.blurs && f != nil {
		e.refocus = f.blocked
	}
	return ok
}

func (e *EnterSubmit) blurred() {
	if c := e.refocus; c != nil {
		e.refocus = nil
		e.cx.Post(c.Focus)
	}
}
