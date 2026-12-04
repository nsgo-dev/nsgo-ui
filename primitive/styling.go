package primitive

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// The styling contract every component follows, so an app styles any of
// them the same way:
//
//   - every part takes Class, ClassFunc, Style and StyleFunc, through its
//     core.View;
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
