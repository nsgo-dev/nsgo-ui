package datepicker

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-ui/internal/overlay"
	"github.com/nsgo-dev/nsgo-ui/pkg/agent"
	"github.com/nsgo-dev/nsgo-ui/pkg/behavior"
	"github.com/nsgo-dev/nsgo-ui/pkg/primitive"
	"github.com/nsgo-dev/nsgo-ui/pkg/value/date"
	"github.com/nsgo-dev/nsgo/core"
)

// Input is a text input holding a date: the picker's, or with Index 1 the
// end of a range (Index 0 its start). Its View is the field; the Input
// owns View.Value. View.Label names it (the picker's, with "start date" or
// "end date" in a range, when empty), View.Placeholder defaults to the
// locale's pattern, "MM/DD/YYYY", and the pattern describes it.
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
			if d, ok = date.ParseDate(text, r.locale, r.today); !ok || !r.pickable(d) {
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
		r.set(next, reason)
		// The value as it shows, though the date read is the same.
		draft.Set(core.Untracked(cx, shown))
	}
	r.flush[i] = func() { commit(behavior.ReasonSubmit) }
	cx.Cleanup(func() { r.flush[i] = nil })
	label := func() string {
		l := r.comp.Label()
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
	focused := core.NewSignal(cx, false)
	v = primitive.Part{
		Ref:         ref,
		LabelFunc:   label,
		Description: r.hint,
		Disabled:    r.disabled,
		ReadOnly:    r.readOnly,
		Invalid:     func() bool { return r.bad.Get()[i] || r.comp.Invalid() },
		OnFocus:     func() { focused.Set(true) },
		OnBlur: func() {
			focused.Set(false)
			agent.WithSource(cx, agent.SourceKeyboard, func() { commit(behavior.ReasonBlur) })
		},
	}.BindInput(v)
	v.Value = draft.Get
	v.OnChange = primitive.Chain(func(s string) {
		dirty = true
		draft.Set(s)
	}, v.OnChange)
	v.OnSubmit = primitive.Chain(func(string) {
		agent.WithSource(cx, agent.SourceKeyboard, func() { commit(behavior.ReasonSubmit) })
	}, v.OnSubmit)
	// Alt+Down reads the text, then opens the calendar.
	keys := core.Show{When: func() bool { return focused.Get() && r.editable() }, Then: func(cx *core.Scope) core.Node {
		cx.OnKeyWith("alt+down", core.KeyOptions{When: core.KeyAlways}, primitive.KeyHandler(cx, func() {
			commit(behavior.ReasonSubmit)
			_ = r.setOpen(true, behavior.ReasonTriggerPress)
		}))
		return nil
	}}
	return core.Group{v, keys}
}

// text writes d as an Input shows it.
func (r *root) text(d date.ISODate) string {
	if d.IsZero() {
		return ""
	}
	return strftime(d, r.format)
}

// strftime writes d in format's %Y, %y, %m, %d, %e, %j, %b, %B, %a, %A
// and %%.
func strftime(d date.ISODate, format string) string {
	t := d.Time(time.UTC)
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 == len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		switch format[i] {
		case 'Y':
			fmt.Fprintf(&b, "%04d", d.Year)
		case 'y':
			fmt.Fprintf(&b, "%02d", d.Year%100)
		case 'm':
			fmt.Fprintf(&b, "%02d", int(d.Month))
		case 'd':
			fmt.Fprintf(&b, "%02d", d.Day)
		case 'e':
			fmt.Fprintf(&b, "%2d", d.Day)
		case 'j':
			fmt.Fprintf(&b, "%03d", t.YearDay())
		case 'a':
			b.WriteString(t.Format("Mon"))
		case 'A':
			b.WriteString(t.Format("Monday"))
		case 'b':
			b.WriteString(t.Format("Jan"))
		case 'B':
			b.WriteString(t.Format("January"))
		case '%':
			b.WriteByte('%')
		default:
			b.WriteByte('%')
			b.WriteByte(format[i])
		}
	}
	return b.String()
}

// hint is the app's locale's pattern, "MM/DD/YYYY".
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
	return primitive.Pressable(r.ov.TriggerPart(cx, v, overlay.TriggerOptions{}))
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
			return primitive.Pressable(primitive.Part{
				Slot:  primitive.Slot("datepicker", "clear"),
				Scope: cx,
				OnPress: func(core.PressEvent) {
					r.ends.Set([2]date.ISODate{})
					r.bad.Set([2]bool{})
					if len(r.state.Peek()) > 0 {
						r.set(nil, ReasonClearPress)
					}
					r.inputs[0].Focus()
				},
			}.Bind(v))
		},
	}
}

// Content is the popup, or the sheet, holding the calendar.Root and the
// Presets: a RoleDialog named "Choose date" unless View names it, which
// takes the focus as the picker opens. It goes below the Root's View, as
// Root's Placement, Align and Offset say, or along the window's bottom as
// a sheet. Its children mount as the picker first opens; then it stays
// mounted, hidden, while the picker is closed. It shows "open" or
// "closed", "starting-style" and "ending-style", "side", "align" and
// "presentation=sheet".
type Content struct {
	View core.View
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
		v.Focusable = r.ov.Open
	}
	if v.Label == "" && v.LabelFunc == nil && len(v.LabelledBy) == 0 {
		v.Label = "Choose date"
	}
	// The calendar and the presets mount as the picker first opens, so a
	// form of many pickers holds no calendars it has not shown.
	opened := core.NewSignal(cx, false)
	cx.Effect(func() {
		if r.ov.Open() {
			cx.Untrack(func() { opened.Set(true) })
		}
	})
	kids := v.Children
	v.Children = []core.Node{core.Show{When: opened.Get, Then: func(*core.Scope) core.Node { return core.Group(kids) }}}
	v = primitive.Part{Slot: primitive.Slot("datepicker", "content")}.Bind(v)
	align := r.cfg.Align
	if align == 0 {
		align = core.AlignStart
	}
	placement := r.cfg.Placement
	if placement == 0 {
		placement = core.PlaceBottom
	}
	return r.ov.Anchored(cx, overlay.Placement{
		Align: align, Anchor: behavior.AnchorRef(r.anchor), Presentation: r.cfg.Presentation,
	}.Or(placement, r.cfg.Offset, 0), v, core.RoleDialog)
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
	return primitive.Pressable(primitive.Part{
		Slot:     primitive.Slot("datepicker", "preset"),
		Scope:    cx,
		Disabled: func() bool { return !r.editable() || len(want) == 0 },
		PartStates: primitive.DataStates(func() []string {
			if selected() {
				return []string{primitive.DataSelected}
			}
			return nil
		}),
		OnPress: func(core.PressEvent) {
			if r.set(want, behavior.ReasonSelect) {
				_ = r.ov.SetOpen(false, behavior.ReasonSelect)
			}
		},
	}.Bind(p.View))
}
