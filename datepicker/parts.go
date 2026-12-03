package datepicker

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Input is a text input holding a date, a base.DatePickerInput: the
// picker's, or with Index 1 the end of a range (Index 0 its start). Its
// View is the field; the Input owns View.Value. View.Label names it (the
// picker's, with "start date" or "end date" in a range, when empty) and
// View.Placeholder defaults to the locale's pattern, "MM/DD/YYYY".
type Input struct {
	View  core.Input
	Index int
}

// Render implements core.Node.
func (in Input) Render(cx *core.Scope) core.Node {
	r := use(cx, "Input")
	i := 0
	if r.cfg.Mode == Range && in.Index == 1 {
		i = 1
	}
	v := in.View
	if v.Ref != nil {
		r.inputs[i] = v.Ref
	}
	ref := r.inputs[i]
	if v.Placeholder == "" && v.PlaceholderFunc == nil {
		v.Placeholder = r.hint()
	}
	label := v.Label
	if label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		label = r.comp.Label()
		if r.cfg.Mode == Range {
			end := "start date"
			if i == 1 {
				end = "end date"
			}
			if label == "" {
				label = end
			} else {
				label += " " + end
			}
		}
	}
	states := primitive.Part{
		Slot: primitive.Slot("datepicker", "input"),
		PartStates: primitive.DataStates(func() []string {
			var out []string
			if r.inputInvalid(i) {
				out = append(out, primitive.DataInvalid)
			}
			if r.disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if r.readOnly() {
				out = append(out, primitive.DataReadOnly)
			}
			return out
		}),
	}.Bind(core.View{}).PartStates
	out := base.DatePickerInput{
		Ref:         ref,
		Hooks:       base.Hooks{ClassFunc: v.ClassFunc, PartStates: primitive.MergeStates(states, v.PartStates), OnFocus: v.OnFocus},
		End:         i == 1,
		Placeholder: v.Placeholder,
		Label:       label,
		Class:       v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}.Render(cx).(core.Input)
	r.bad[i] = out.Invalid
	cx.Cleanup(func() { r.bad[i] = nil })
	out.Invalid = func() bool { return r.inputInvalid(i) }
	out.LabelFunc, out.LabelledBy = v.LabelFunc, v.LabelledBy
	if v.AccessibilityDescription == "" && v.AccessibilityDescriptionFunc == nil {
		out.AccessibilityDescriptionFunc = r.hint
	} else {
		out.AccessibilityDescription, out.AccessibilityDescriptionFunc = v.AccessibilityDescription, v.AccessibilityDescriptionFunc
	}
	out.ReadonlyFunc = r.readOnly
	change, submit, blur, key := out.OnChange, out.OnSubmit, out.OnBlur, out.OnKeyDown
	text := out.Value
	// The edit reads the text, under the reason that reads it. Digits
	// alone, which base does not read, are written out first.
	read := func(reason behavior.Reason, run func()) {
		if t := strings.TrimSpace(core.Untracked(cx, text)); t != "" && strings.Trim(t, "0123456789") == "" {
			if d, ok := date.ParseDate(t, r.locale, date.FromTime(cx.WallTime())); ok {
				change(strftime(d, r.format))
			}
		}
		r.pending, r.from = reason, i
		defer func() { r.pending = 0 }()
		agent.WithSource(cx, agent.SourceKeyboard, run)
	}
	out.OnChange = func(s string) {
		if o := r.outside.GetUntracked(); o[i] {
			o[i] = false
			r.outside.Set(o)
		}
		change(s)
		if v.OnChange != nil {
			v.OnChange(s)
		}
	}
	out.OnSubmit = func(s string) {
		if r.readOnly() {
			return
		}
		read(behavior.ReasonSubmit, func() { submit(s) })
		if v.OnSubmit != nil {
			v.OnSubmit(s)
		}
	}
	out.OnBlur = func() {
		if r.readOnly() {
			blur = nil
		}
		if blur != nil {
			read(behavior.ReasonBlur, blur)
		}
		if v.OnBlur != nil {
			v.OnBlur()
		}
	}
	out.OnKeyDown = func(ev core.KeyEvent) bool {
		if v.OnKeyDown != nil && v.OnKeyDown(ev) {
			return true
		}
		if r.readOnly() {
			return false
		}
		// Alt+Down reads the text before it opens the calendar.
		if m := ev.Modifiers; ev.Key == "down" && m.Alt && !m.Control && !m.Platform && !m.Shift {
			read(behavior.ReasonSubmit, func() { submit(core.Untracked(cx, text)) })
		}
		return key(ev)
	}
	return out
}

// inputInvalid reports Input i's text unread or its date out of bounds,
// or the picker invalid.
func (r *root) inputInvalid(i int) bool {
	if r.outside.Get()[i] || r.bad[i] != nil && r.bad[i]() {
		return true
	}
	return r.comp.Invalid()
}

// strftime writes d in format's %Y, %m and %d.
func strftime(d date.ISODate, format string) string {
	return strings.NewReplacer("%Y", fmt.Sprintf("%04d", d.Year), "%m", fmt.Sprintf("%02d", int(d.Month)),
		"%d", fmt.Sprintf("%02d", d.Day), "%%", "%").Replace(format)
}

// hint is the app's locale's pattern, "MM/DD/YYYY".
func (r *root) hint() string { return date.DatePattern(r.locale).Placeholder }

// Trigger is the button that opens and closes the calendar, a
// base.DatePickerTrigger, named "Choose date" unless View names it. It
// shows "popup-open" while the popup is open.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	v := t.View
	if v.Ref == nil {
		v.Ref = r.trigger
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Choose date"
	}
	v = primitive.Part{
		Slot:     primitive.Slot("datepicker", "trigger"),
		Disabled: func() bool { return !r.editable() },
		PartStates: primitive.DataStates(func() []string {
			if r.open.Get() {
				return []string{primitive.DataPopupOpen}
			}
			return nil
		}),
	}.Bind(v)
	out := primitive.Adopt(cx, base.DatePickerTrigger{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Label: v.Label, Children: v.Children,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}, v)
	return primitive.Part{Scope: cx}.Bind(out)
}

// Hint shows the locale's pattern, "MM/DD/YYYY", when it has no
// children; the Inputs read it as their description.
type Hint struct {
	View core.View
}

// Render implements core.Node.
func (h Hint) Render(cx *core.Scope) core.Node {
	r := use(cx, "Hint")
	v := h.View
	if len(v.Children) == 0 {
		v.Children = []core.Node{core.Text{Content: r.hint()}}
	}
	v.AccessibilityElementsHidden = primitive.Any(v.AccessibilityElementsHidden, func() bool { return true })
	return primitive.Part{Slot: primitive.Slot("datepicker", "hint")}.Bind(v)
}

// Clear is a button that empties the value, a base.DatePickerClear, for
// ReasonClearPress. It is mounted only while the picker holds a date and
// is editable, and is named "Clear" unless View names it.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	r := use(cx, "Clear")
	v := c.View
	if v.Label == "" {
		v.Label = "Clear"
	}
	v = primitive.Part{Slot: primitive.Slot("datepicker", "clear")}.Bind(v)
	return core.Show{When: r.editable, Then: func(*core.Scope) core.Node {
		return base.DatePickerClear{Ref: v.Ref, Hooks: primitive.Hooks(v), Label: v.Label, Children: v.Children,
			Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID}
	}}
}

// Content is the popup, or the sheet, holding the calendar.Root and the
// Presets: a base.DatePickerContent whose View is a RoleDialog named
// "Choose date" unless View names it, which takes the focus as the picker
// opens. Its children mount while the picker is open. It shows "open" and
// "presentation=sheet".
type Content struct {
	View core.View
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx, "Content")
	v := c.View
	if v.Ref == nil {
		v.Ref = new(core.Ref)
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Choose date"
	}
	if v.Focusable == nil {
		v.Focusable = r.open.Get
	}
	panel := v.Ref
	v = primitive.Part{
		Slot: primitive.Slot("datepicker", "content"),
		Role: core.RoleDialog,
		PartStates: primitive.DataStates(func() []string {
			out := []string{primitive.OpenData(r.open.Get())}
			if r.sheet {
				out = append(out, primitive.DataValue(primitive.DataPresentation, "sheet"))
			}
			return out
		}),
	}.Bind(v)
	return base.DatePickerContent{Children: []core.Node{core.Func(func(cx *core.Scope) core.Node {
		// The dialog takes the focus as it opens, on desktops.
		cx.Post(func() {
			if !cx.Disposed() && core.Untracked(cx, cx.Env().Desktop) {
				panel.Focus()
			}
		})
		return v
	})}}
}

// Preset is a button that picks Value, a base.DatePickerPreset, for
// behavior.ReasonSelect, and closes the popup. It shows "selected" while
// the picker holds Value.
type Preset struct {
	View  core.View
	Value []date.ISODate
}

// Render implements core.Node.
func (p Preset) Render(cx *core.Scope) core.Node {
	r := use(cx, "Preset")
	want := normalize(p.Value, r.cfg.Mode)
	v := primitive.Part{
		Slot:     primitive.Slot("datepicker", "preset"),
		Disabled: func() bool { return !r.editable() || len(want) == 0 },
		PartStates: primitive.DataStates(func() []string {
			if cur := r.state.Get(); len(cur) > 0 && len(cur) == len(want) && cur[0] == want[0] && cur[len(cur)-1] == want[len(want)-1] {
				return []string{primitive.DataSelected}
			}
			return nil
		}),
	}.Bind(p.View)
	out := primitive.Adopt(cx, base.DatePickerPreset{
		Ref: v.Ref, Hooks: primitive.Hooks(v), Value: toBase(want, r.cfg.Mode), Label: v.Label, Children: v.Children,
		Class: v.Class, Style: v.Style, StyleFunc: v.StyleFunc, TestID: v.TestID,
	}, v)
	press := out.OnPress
	out.OnPress = func(ev core.PressEvent) {
		r.pending = behavior.ReasonSelect
		defer func() { r.pending = 0 }()
		if press != nil {
			press(ev)
		}
	}
	return primitive.Part{Scope: cx}.Bind(out)
}
