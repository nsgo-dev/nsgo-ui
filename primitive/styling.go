package primitive

import (
	"reflect"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// The styling contract every component follows, so an app styles any of
// them the same way:
//
//   - every part takes Class, ClassFunc, Style and StyleFunc, through its
//     core.View as base's parts take them;
//   - every part shows its slot as the "slot" data state (data-slot):
//     Slot(component, part), the component's name for its root;
//   - a part's states are data states named by the constants below, with
//     DataValue for the ones carrying a value ("orientation=vertical");
//   - a part's numeric styling variables are named signals (Vars) the
//     views inside it read with Var.

// Data state names. Parts show them through core.PartStates.Data, which
// data-*: classes and data styles read.
const (
	DataOpen          = "open"
	DataClosed        = "closed"
	DataChecked       = "checked"
	DataUnchecked     = "unchecked"
	DataIndeterminate = "indeterminate"
	DataSelected      = "selected"
	DataHighlighted   = "highlighted"
	DataPressed       = "pressed"
	DataDisabled      = "disabled"
	DataReadOnly      = "readonly"
	DataRequired      = "required"
	DataInvalid       = "invalid"
	DataValid         = "valid"
	DataFilled        = "filled"
	DataFocused       = "focused"
	DataStartingStyle = "starting-style"
	DataEndingStyle   = "ending-style"
	DataDragging      = "dragging"
	DataPending       = "pending"
	DataPlaceholder   = "placeholder"
	DataCurrent       = "current"
	DataExpanded      = "expanded"
	DataLoading       = "loading"
	DataEmpty         = "empty"
	DataHasIcon       = "has-icon"
	DataMirror        = "mirror"
	DataNested        = "nested"
	DataNestedOpen    = "nested-open"
	DataSwiping       = "swiping"
	// DataPopupOpen is a trigger's while its popup is open.
	DataPopupOpen = "popup-open"
)

// Data state names that carry a value, shown with DataValue.
const (
	DataOrientation         = "orientation"
	DataSide                = "side"
	DataAlign               = "align"
	DataLevel               = "level"
	DataActivationDirection = "activation-direction"
	DataPresentation        = "presentation"
	DataSlot                = "slot"
)

// DataValue returns the data state name=value, as "orientation=vertical":
// data-[orientation=vertical]: classes read it.
func DataValue(name, value string) string { return name + "=" + value }

// OpenData returns DataOpen or DataClosed.
func OpenData(open bool) string {
	if open {
		return DataOpen
	}
	return DataClosed
}

// Slot returns the slot of a component's part: "<component>-<part>", or
// the component's name for its root (an empty part).
func Slot(component, part string) string {
	if part == "" {
		return component
	}
	return component + "-" + part
}

// SlotStates returns the part states showing slot as the "slot" data
// state, nil for an empty slot.
func SlotStates(slot string) func() core.PartStates {
	if slot == "" {
		return nil
	}
	data := []string{DataValue(DataSlot, slot)}
	return func() core.PartStates { return core.PartStates{Data: data} }
}

// DataStates returns part states showing the data states fn returns.
func DataStates(fn func() []string) func() core.PartStates {
	return func() core.PartStates { return core.PartStates{Data: fn()} }
}

// HasData reports whether states show the data state name, which is
// name=value for one that carries a value.
func HasData(states core.PartStates, name string) bool {
	for _, d := range states.Data {
		if d == name {
			return true
		}
	}
	return false
}

// DataOf returns the value of the data state name in states, and whether
// it is shown.
func DataOf(states core.PartStates, name string) (string, bool) {
	for _, d := range states.Data {
		if k, v, ok := strings.Cut(d, "="); ok && k == name {
			return v, true
		}
	}
	return "", false
}

// Vars are a part's numeric styling variables by name, such as a tab
// list's "active-tab-left": what the views inside the part size and place
// themselves by.
type Vars map[string]func() float64

var varsKey = core.NewKey[Vars]("nsgo-ui/primitive.vars", nil)

// ProvideVars gives what cx renders vars over those provided above it.
func ProvideVars(cx *core.Scope, vars Vars) {
	merged := Vars{}
	for k, v := range varsKey.Use(cx) {
		merged[k] = v
	}
	for k, v := range vars {
		merged[k] = v
	}
	varsKey.Provide(cx, merged)
}

// Var returns the variable name provided around cx, tracked as its
// signals are; nil when none is.
func Var(cx *core.Scope, name string) func() float64 { return varsKey.Use(cx)[name] }

// Hooks returns v's part hooks, which every base component takes beside
// its Ref: its ClassFunc, PartStates and focus and key handlers.
func Hooks(v core.View) base.Hooks {
	return base.Hooks{ClassFunc: v.ClassFunc, PartStates: v.PartStates, OnFocus: v.OnFocus, OnBlur: v.OnBlur, OnKeyDown: v.OnKeyDown}
}

// Adopt renders part, a base component's part made from v, the part's
// view from the app and nsgo-ui, and returns its view with what v sets
// that part takes no field for: every field of v whose name part's type
// has, its Hooks' (Hooks(v)) included, is part's to take, and a field of
// v outside them that the base view leaves zero is adopted, such as
// Focusable, OnMouseEnter or AccessibilityDescription. Event handlers set
// on both run the base view's first. part must render a core.View, as
// base's parts do; Adopt panics otherwise.
//
// It bridges the core.View fields base's parts take no field for; it goes
// once nsgo-ui's parts need none of them.
func Adopt(cx *core.Scope, part core.Node, v core.View) core.View {
	b, ok := part.Render(cx).(core.View)
	if !ok {
		panic("primitive.Adopt: the base part did not render a core.View")
	}
	skip := map[string]bool{}
	var names func(t reflect.Type)
	names = func(t reflect.Type) {
		for i := range t.NumField() {
			f := t.Field(i)
			if f.Anonymous && f.Type.Kind() == reflect.Struct {
				names(f.Type)
			}
			skip[f.Name] = true
		}
	}
	if t := reflect.TypeOf(part); t.Kind() == reflect.Struct {
		names(t)
	}
	if v.Ref != nil && !skip["Ref"] {
		b.Ref = v.Ref
	}
	adopt(reflect.ValueOf(&b).Elem(), reflect.ValueOf(v), skip)
	return b
}

// AdoptList returns l, the core.List a base component made, with what
// mine sets as Adopt does for a view, but for the fields named in took,
// which the base component took from mine.
func AdoptList(l, mine core.List, took ...string) core.List {
	skip := map[string]bool{}
	for _, name := range took {
		skip[name] = true
	}
	if mine.Ref != nil && !skip["Ref"] {
		l.Ref = mine.Ref
	}
	adopt(reflect.ValueOf(&l).Elem(), reflect.ValueOf(mine), skip)
	return l
}

// adopt merges mine into the struct dst as Adopt says, but for the
// fields in skip.
func adopt(dst, mine reflect.Value, skip map[string]bool) {
	t := dst.Type()
	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() || skip[f.Name] || f.Name == "Ref" || f.Name == "Children" {
			continue
		}
		m, d := mine.Field(i), dst.Field(i)
		if m.IsZero() {
			continue
		}
		if d.IsZero() {
			d.Set(m)
			continue
		}
		switch {
		case f.Name == "ClassFunc":
			d.Set(reflect.ValueOf(joinClass(d.Interface().(func() string), m.Interface().(func() string))))
		case f.Name == "PartStates":
			d.Set(reflect.ValueOf(mergeStates(d.Interface().(func() core.PartStates), m.Interface().(func() core.PartStates))))
		case f.Type.Kind() == reflect.Func && strings.HasPrefix(f.Name, "On"):
			d.Set(chainFunc(d, m))
		}
	}
}

func joinClass(a, b func() string) func() string {
	return func() string { return strings.TrimSpace(a() + " " + b()) }
}

// chainFunc runs base and then mine, or, for a handler returning a bool,
// mine and then base unless mine returned true.
func chainFunc(base, mine reflect.Value) reflect.Value {
	// Copies, as base is the field the chain replaces.
	base, mine = reflect.ValueOf(base.Interface()), reflect.ValueOf(mine.Interface())
	t := base.Type()
	return reflect.MakeFunc(t, func(args []reflect.Value) []reflect.Value {
		if t.NumOut() == 1 && t.Out(0).Kind() == reflect.Bool {
			if out := mine.Call(args); out[0].Bool() {
				return out
			}
			return base.Call(args)
		}
		base.Call(args)
		return mine.Call(args)
	})
}

// Button renders v as a base.Button: the button's role, presses, focus and
// states are base's, v's Ref and Hooks go to it, and what base.Button
// takes no field for is adopted from v.
func Button(cx *core.Scope, v core.View) core.View {
	return Adopt(cx, base.Button{
		Hooks:   Hooks(v),
		Invalid: v.Invalid, Ref: v.Ref, LabelledBy: v.LabelledBy,
		OnPress: v.OnPress, OnLongPress: v.OnLongPress, OnPressDown: v.OnPressDown, OnPressUp: v.OnPressUp,
		Disabled: v.Disabled, Busy: v.Busy, Selected: v.Selected, Expanded: v.Expanded, Role: v.Role,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, Label: v.Label, LabelFunc: v.LabelFunc,
		Hint: v.Hint, HintFunc: v.HintFunc, Tooltip: v.Tooltip, TestID: v.TestID, HitSlop: v.HitSlop,
		NoFocus: v.NoFocus, AccessibilityElementsHidden: v.AccessibilityElementsHidden,
		OnLayout: v.OnLayout, Desktop: v.Desktop, Children: v.Children,
	}, v)
}
