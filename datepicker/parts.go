package datepicker

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/oneo-me/nsgo-ui/agent"
	"github.com/oneo-me/nsgo-ui/behavior"
	"github.com/oneo-me/nsgo-ui/internal/overlay"
	"github.com/oneo-me/nsgo-ui/primitive"
	"github.com/oneo-me/nsgo-ui/value/date"
)

// Input is a text input holding a date: the picker's, or with Index 1 the
// end of a range (Index 0 its start). Its View is the platform field
// (base.Input); the Input owns View.Value. View.Label names it (the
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
	// shown is the text the value gives the input.
	shown := func() string {
		if val := r.state.Get(); i < len(val) {
			return r.text(val[i])
		}
		return r.text(r.ends.Get()[i])
	}
	draft := core.NewSignal(cx, core.Untracked(cx, shown))
	dirty := false
	cx.Effect(func() {
		s := shown()
		cx.Untrack(func() {
			dirty = false
			draft.Set(s)
		})
	})
	bad := func(on bool) {
		b := r.bad.GetUntracked()
		b[i] = on
		r.bad.Set(b)
	}
	commit := func(reason behavior.Reason) {
		if !dirty || !core.Untracked(cx, r.editable) {
			return
		}
		text := strings.TrimSpace(draft.GetUntracked())
		var d date.ISODate
		if text != "" {
			var ok bool
			if d, ok = date.ParseDate(text, r.locale, r.ref); !ok || !r.pickable(d) {
				// The value stays; the input shows what was typed, invalid.
				bad(true)
				return
			}
		}
		bad(false)
		dirty = false
		next := []date.ISODate{d}
		if r.cfg.Mode == Range {
			ends := r.ends.GetUntracked()
			if cur := r.state.Peek(); len(cur) == 2 {
				ends = [2]date.ISODate{cur[0], cur[1]}
			}
			ends[i] = d
			if ends[0].IsZero() != ends[1].IsZero() {
				// Half a range: held until the other end reads.
				if len(r.state.Peek()) > 0 && !r.set(nil, reason) {
					draft.Set(core.Untracked(cx, shown))
					return
				}
				r.ends.Set(ends)
				draft.Set(r.text(d))
				return
			}
			next = ends[:]
		}
		if !r.set(next, reason) {
			draft.Set(core.Untracked(cx, shown))
			return
		}
		draft.Set(core.Untracked(cx, shown))
	}
	r.flush[i] = func() { commit(behavior.ReasonSubmit) }
	cx.Cleanup(func() { r.flush[i] = nil })
	label := func() string {
		l := r.Component().Label()
		if r.cfg.Mode != Range {
			return l
		}
		end := "start date"
		if i == 1 {
			end = "end date"
		}
		if l == "" {
			return end
		}
		return l + " " + end
	}
	if v.Placeholder == "" && v.PlaceholderFunc == nil {
		v.Placeholder = r.hint()
	}
	v = primitive.Part{
		Ref:         ref,
		LabelFunc:   label,
		Description: r.hint,
		Disabled:    r.disabled,
		ReadOnly:    r.readOnly,
		Invalid:     func() bool { return r.bad.Get()[i] || r.Component().Invalid() },
		OnBlur:      func() { agent.WithSource(cx, agent.SourceKeyboard, func() { commit(behavior.ReasonBlur) }) },
	}.BindInput(v)
	v.PartStates = primitive.MergeStates(primitive.Part{
		Slot: primitive.Slot("datepicker", "input"),
		PartStates: primitive.DataStates(func() []string {
			var out []string
			if r.bad.Get()[i] || r.Component().Invalid() {
				out = append(out, primitive.DataInvalid)
			}
			if draft.Get() != "" {
				out = append(out, primitive.DataFilled)
			}
			if r.disabled() {
				out = append(out, primitive.DataDisabled)
			}
			if r.readOnly() {
				out = append(out, primitive.DataReadOnly)
			}
			return out
		}),
	}.Bind(core.View{}).PartStates, v.PartStates)
	v.Value = draft.Get
	v.OnChange = primitive.Chain(func(s string) {
		dirty = true
		draft.Set(s)
	}, v.OnChange)
	v.OnSubmit = primitive.Chain(func(string) {
		agent.WithSource(cx, agent.SourceKeyboard, func() { commit(behavior.ReasonSubmit) })
	}, v.OnSubmit)
	own := v.OnKeyDown
	v.OnKeyDown = func(ev core.KeyEvent) bool {
		if own != nil && own(ev) {
			return true
		}
		m := ev.Modifiers
		if ev.Key == "down" && m.Alt && !m.Control && !m.Platform && !m.Shift {
			if !r.editable() {
				return false
			}
			agent.WithSource(cx, agent.SourceKeyboard, func() {
				commit(behavior.ReasonSubmit)
				_ = r.SetOpen(true, behavior.ReasonKeyboard)
			})
			return true
		}
		return false
	}
	return v
}

// hint is the locale's pattern, "MM/DD/YYYY".
func (r *root) hint() string { return date.DatePattern(r.locale).Placeholder }

// Trigger is the button that opens and closes the calendar, named
// "Choose date" unless View names it. It shows "popup-open" while the
// popup is open.
type Trigger struct {
	View core.View
}

// Render implements core.Node.
func (t Trigger) Render(cx *core.Scope) core.Node {
	r := use(cx, "Trigger")
	v := t.View
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Choose date"
	}
	v = primitive.Part{
		Slot:     primitive.Slot("datepicker", "trigger"),
		Disabled: func() bool { return !r.editable() },
	}.Bind(v)
	return primitive.Button(cx, r.TriggerPart(cx, v, overlay.TriggerOptions{}))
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

// Clear is a button that empties the value, for ReasonClearPress, and
// gives the first Input the focus. It is mounted only while the picker
// holds a date and is editable, and is named "Clear" unless View names it.
type Clear struct {
	View core.View
}

// Render implements core.Node.
func (c Clear) Render(cx *core.Scope) core.Node {
	r := use(cx, "Clear")
	return core.Show{
		When: func() bool {
			e := r.ends.Get()
			return (len(r.state.Get()) > 0 || !e[0].IsZero() || !e[1].IsZero()) && r.editable()
		},
		Then: func(cx *core.Scope) core.Node {
			v := c.View
			if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
				v.Label = "Clear"
			}
			v = primitive.Part{
				Slot:  primitive.Slot("datepicker", "clear"),
				Scope: cx,
				Role:  core.RoleButton,
				OnPress: func(core.PressEvent) {
					r.ends.Set([2]date.ISODate{})
					r.bad.Set([2]bool{})
					if len(r.state.Peek()) > 0 {
						r.set(nil, ReasonClearPress)
					}
					r.inputs[0].Focus()
				},
			}.Bind(v)
			return primitive.Button(cx, v)
		},
	}
}

// Content is the popup holding the calendar.Root and the Presets, a
// RoleDialog named "Choose date" unless View names it. It goes beside the
// Root's View, or with Presentation along the window's bottom as a sheet.
// Its children mount as the picker first opens; then it stays mounted,
// hidden, while the picker is closed, and shows
// "open" or "closed", "starting-style" and "ending-style", "side",
// "align" and "presentation=sheet".
type Content struct {
	View core.View
	// Side and Align place the content against the Root's View, below and
	// at its start by default; SideOffset is the gap.
	Side       behavior.Side
	Align      core.Align
	SideOffset core.Points
	// Presentation is PresentPopover by default; PresentSheet lays the
	// content along the window's bottom over an inert page, and
	// PresentAuto does so on small touch screens.
	Presentation behavior.Presentation
}

// Render implements core.Node.
func (c Content) Render(cx *core.Scope) core.Node {
	r := use(cx, "Content")
	v := c.View
	if v.Ref == nil {
		v.Ref = r.panel
	} else {
		r.panel = v.Ref
	}
	if v.Focusable == nil {
		v.Focusable = r.Open
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Choose date"
	}
	// The calendar and the presets mount as the picker first opens, so a
	// form of many pickers holds no calendars it has not shown.
	opened := core.NewSignal(cx, false)
	cx.Effect(func() {
		if r.Open() {
			cx.Untrack(func() { opened.Set(true) })
		}
	})
	kids := v.Children
	v.Children = []core.Node{core.Show{When: opened.Get, Then: func(*core.Scope) core.Node { return core.Group(kids) }}}
	v = primitive.Part{Slot: primitive.Slot("datepicker", "content")}.Bind(v)
	align := c.Align
	if align == 0 {
		align = core.AlignStart
	}
	return r.Anchored(cx, overlay.Placement{
		Side: c.Side, Align: align, SideOffset: c.SideOffset,
		Anchor: behavior.AnchorRef(r.anchor), Presentation: c.Presentation,
	}, v, core.RoleDialog)
}

// Preset is a button that picks Value, for behavior.ReasonSelect, and
// closes the popup. It shows "selected" while the picker holds Value.
type Preset struct {
	View  core.View
	Value []date.ISODate
}

// Render implements core.Node.
func (p Preset) Render(cx *core.Scope) core.Node {
	r := use(cx, "Preset")
	want := normalize(p.Value, r.cfg.Mode)
	selected := func() bool {
		cur := r.state.Get()
		return len(cur) > 0 && len(cur) == len(want) && cur[0] == want[0] && cur[len(cur)-1] == want[len(want)-1]
	}
	v := primitive.Part{
		Slot:     primitive.Slot("datepicker", "preset"),
		Scope:    cx,
		Role:     core.RoleButton,
		Disabled: func() bool { return !r.editable() || len(want) == 0 },
		PartStates: primitive.DataStates(func() []string {
			if selected() {
				return []string{primitive.DataSelected}
			}
			return nil
		}),
		OnPress: func(core.PressEvent) {
			if r.set(want, behavior.ReasonSelect) {
				_ = r.SetOpen(false, behavior.ReasonSelect)
			}
		},
	}.Bind(p.View)
	return primitive.Button(cx, v)
}
